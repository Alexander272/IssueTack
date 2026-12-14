package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type LicenseRepo struct {
	db *pgxpool.Pool
	Transaction
}

func NewLicenseRepo(db *pgxpool.Pool, tr Transaction) *LicenseRepo {
	return &LicenseRepo{db: db, Transaction: tr}
}

// Licenses — репозиторий лицензий: CRUD, статистика, выдачи, настройки
// авто-задачи на продление и журнал задач на продление.
type Licenses interface {
	Get(ctx context.Context, filter *models.LicenseFilter) ([]*models.License, int, error)
	GetByID(ctx context.Context, req *models.GetLicenseByIdDTO) (*models.License, error)
	Create(ctx context.Context, tx Tx, dto *models.LicenseDTO) (*models.License, error)
	Update(ctx context.Context, tx Tx, dto *models.LicenseDTO) (*models.License, error)
	Delete(ctx context.Context, dto *models.DelLicenseDTO) error
	GetStats(ctx context.Context, realmID uuid.UUID) (*models.LicenseStats, error)

	Assign(ctx context.Context, tx Tx, dto *models.AssignLicenseDTO) (*models.LicenseAssignment, error)
	ReturnAssignment(ctx context.Context, tx Tx, dto *models.ReturnLicenseDTO) error
	GetAssignments(ctx context.Context, realmID, licenseID uuid.UUID) ([]*models.LicenseAssignment, error)
	// GetAssignmentByID возвращает одну выдачу (для переноса).
	GetAssignmentByID(ctx context.Context, realmID, assignmentID uuid.UUID) (*models.LicenseAssignment, error)
	// TransferAssignment закрывает прежнюю выдачу и открывает новую со
	// ссылкой transferred_from_id в той же транзакции под блокировкой
	// строки лицензии (места прежней выдачи освобождаются под эту же операцию).
	TransferAssignment(ctx context.Context, tx Tx, dto *models.TransferLicenseDTO) (*models.LicenseAssignment, error)
	// GetAssignmentLicenseID возвращает лицензию выдачи (для журнала возврата).
	GetAssignmentLicenseID(ctx context.Context, realmID, assignmentID uuid.UUID) (uuid.UUID, error)
	CreateKeyHistory(ctx context.Context, tx Tx, h *models.LicenseKeyHistory) error
	GetKeyHistory(ctx context.Context, realmID, licenseID uuid.UUID) ([]*models.LicenseKeyHistory, error)

	GetTaskSettings(ctx context.Context, realmID uuid.UUID) (*models.LicenseTaskSettings, error)
	UpsertTaskSettings(ctx context.Context, tx Tx, settings *models.LicenseTaskSettings) error

	// GetExpiringLicenses — кандидаты авто-задачи на продление: включённые
	// настройки реалма задают окно [expires_at - days_before; expires_at + grace],
	// авто-цикл ещё не потреблён и открытой задачи продления по лицензии нет.
	GetExpiringLicenses(ctx context.Context) ([]*models.LicenseExpiring, error)
	// HasAutoRenewalTask — была ли авто-задача на этот expires_at (цикл потреблён).
	HasAutoRenewalTask(ctx context.Context, licenseID uuid.UUID, expiresAt string) (bool, error)
	// HasOpenRenewalTask — есть ли задача на продление, чья заявка ещё не
	// закрыта/отменена (resolved считается открытой: работа принята, но
	// заявка ещё живёт в UI).
	HasOpenRenewalTask(ctx context.Context, licenseID uuid.UUID) (bool, error)
	// CreateRenewalTask регистрирует строку журнала цикла. Для source=auto
	// частичный уникальный индекс гарантирует одну авто-задачу на цикл:
	// проигравший параллельный прогон получает inserted=false.
	CreateRenewalTask(ctx context.Context, tx Tx, task *models.LicenseRenewalTask) (bool, error)
	SetRenewalTaskTicket(ctx context.Context, tx Tx, id, ticketID uuid.UUID) error
	DeleteRenewalTask(ctx context.Context, tx Tx, id uuid.UUID) error
	GetRenewalTasks(ctx context.Context, realmID, licenseID uuid.UUID) ([]*models.LicenseRenewalTask, error)
}

// licenseSelectBase — выборка лицензии с площадкой, занятыми местами и
// COUNT(*) OVER() для тотала страницы. Ключ в выборке есть: маскирует его
// сервис по праву вызывающего, а не репозиторий.
func licenseSelectBase() string {
	return fmt.Sprintf(`SELECT
			l.id, l.realm_id, l.name, l.vendor, l.external_id, l.version, l.edition,
			l.login, l.password, l.license_key,
			l.total_seats,
			COALESCE((SELECT SUM(a.seats) FROM %s a
				WHERE a.license_id = l.id AND a.returned_at IS NULL), 0) AS used_seats,
			l.purchase_date::text, l.expires_at::text, l.auto_renew, l.supplier,
			l.purchase_price::text, l.site_id, COALESCE(s.name, '') AS site_name,
			l.renewal_task_enabled, l.notes, l.created_by, l.created_at, l.updated_at,
			COUNT(*) OVER() AS total_count
		FROM %s l
		LEFT JOIN %s s ON s.id = l.site_id`,
		Tables.LicenseAssignments, Tables.Licenses, Tables.Sites)
}

type licenseRow struct {
	models.License
	TotalCount int `db:"total_count"`
}

func scanLicenseRow(row pgx.CollectableRow) (*models.License, int, error) {
	scanned, err := pgx.RowToStructByName[licenseRow](row)
	if err != nil {
		return nil, 0, err
	}
	return &scanned.License, scanned.TotalCount, nil
}

func scanLicenseRows(rows pgx.Rows) ([]*models.License, int, error) {
	data := []*models.License{}
	total := 0
	for rows.Next() {
		item, rowTotal, err := scanLicenseRow(rows)
		if err != nil {
			return nil, 0, MapError(fmt.Errorf("scan row error: %w", err))
		}
		total = rowTotal
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, total, nil
}

func (r *LicenseRepo) Get(ctx context.Context, filter *models.LicenseFilter) ([]*models.License, int, error) {
	w := &whereBuilder{}
	eq(w, "l.realm_id", &filter.RealmID)
	eq(w, "l.site_id", filter.SiteID)

	if filter.Search != nil && *filter.Search != "" {
		pattern := "%" + *filter.Search + "%"
		w.idx++
		w.add(fmt.Sprintf(`(l.name ILIKE $%d OR l.vendor ILIKE $%d OR l.supplier ILIKE $%d
			OR l.external_id ILIKE $%d OR l.version ILIKE $%d OR l.edition ILIKE $%d OR l.login ILIKE $%d)`,
			w.idx, w.idx+1, w.idx+2, w.idx+3, w.idx+4, w.idx+5, w.idx+6))
		w.args = append(w.args, pattern, pattern, pattern, pattern, pattern, pattern, pattern)
		w.idx += 6
	}
	if filter.Vendor != nil && *filter.Vendor != "" {
		w.idx++
		w.add(fmt.Sprintf("l.vendor ILIKE $%d", w.idx))
		w.args = append(w.args, "%"+*filter.Vendor+"%")
	}

	if filter.Status != nil {
		switch *filter.Status {
		case models.LicenseStatusPerpetual:
			w.add("l.expires_at IS NULL")
		case models.LicenseStatusExpired:
			w.add("l.expires_at < CURRENT_DATE")
		case models.LicenseStatusExpiring:
			w.add(fmt.Sprintf("l.expires_at >= CURRENT_DATE AND l.expires_at <= CURRENT_DATE + %d", models.LicenseExpiringSoonDays))
		case models.LicenseStatusActive:
			w.add(fmt.Sprintf("l.expires_at > CURRENT_DATE + %d", models.LicenseExpiringSoonDays))
		}
	}

	if filter.FreeSeats {
		w.add(fmt.Sprintf(`(l.total_seats = 0 OR %s < l.total_seats)`,
			fmt.Sprintf("(SELECT COALESCE(SUM(a.seats),0) FROM %s a WHERE a.license_id = l.id AND a.returned_at IS NULL)", Tables.LicenseAssignments)))
	}

	order := "l.expires_at ASC NULLS LAST, l.name ASC"
	if filter.Sort != nil {
		switch *filter.Sort {
		case "expiresAt_desc":
			order = "l.expires_at DESC NULLS LAST, l.name ASC"
		case "name":
			order = "l.name ASC"
		case "purchase_desc":
			order = "l.purchase_date DESC NULLS LAST, l.name ASC"
		}
	}

	query := licenseSelectBase()
	if len(w.clauses) > 0 {
		query += " WHERE " + strings.Join(w.clauses, " AND ")
	}
	query += " ORDER BY " + order

	if filter.Limit > 0 {
		w.idx++
		query += fmt.Sprintf(" LIMIT $%d", w.idx)
		w.args = append(w.args, filter.Limit)
	}
	if filter.Offset > 0 {
		w.idx++
		query += fmt.Sprintf(" OFFSET $%d", w.idx)
		w.args = append(w.args, filter.Offset)
	}

	rows, err := r.db.Query(ctx, query, w.args...)
	if err != nil {
		return nil, 0, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()
	return scanLicenseRows(rows)
}

func (r *LicenseRepo) GetByID(ctx context.Context, req *models.GetLicenseByIdDTO) (*models.License, error) {
	return r.getByID(ctx, nil, req)
}

func (r *LicenseRepo) getByID(ctx context.Context, tx Tx, req *models.GetLicenseByIdDTO) (*models.License, error) {
	query := licenseSelectBase() + ` WHERE l.id = $1 AND l.realm_id = $2`
	rows, err := r.getExec(tx).Query(ctx, query, req.ID, req.RealmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data, _, err := scanLicenseRows(rows)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, models.ErrNotFound
	}
	return data[0], nil
}

// GetStats — счётчики для шапки: всего, истекают скоро, истекли, бессрочные,
// суммарно свободных мест (лицензии без лимита total_seats=0 не считаются).
func (r *LicenseRepo) GetStats(ctx context.Context, realmID uuid.UUID) (*models.LicenseStats, error) {
	query := fmt.Sprintf(`SELECT
			COUNT(*)::int,
			COUNT(*) FILTER (WHERE expires_at >= CURRENT_DATE AND expires_at <= CURRENT_DATE + %d)::int,
			COUNT(*) FILTER (WHERE expires_at < CURRENT_DATE)::int,
			COUNT(*) FILTER (WHERE expires_at IS NULL)::int,
			COALESCE(SUM(GREATEST(total_seats - used, 0)) FILTER (WHERE total_seats > 0), 0)::int
		FROM (
			SELECT l.expires_at, l.total_seats,
				COALESCE((SELECT SUM(a.seats) FROM %s a WHERE a.license_id = l.id AND a.returned_at IS NULL), 0) AS used
			FROM %s l WHERE l.realm_id = $1
		) sub`, models.LicenseExpiringSoonDays, Tables.LicenseAssignments, Tables.Licenses)

	stats := &models.LicenseStats{}
	if err := r.db.QueryRow(ctx, query, realmID).Scan(
		&stats.Total, &stats.ExpiringSoon, &stats.Expired, &stats.Perpetual, &stats.FreeSeats,
	); err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return stats, nil
}

func (r *LicenseRepo) Create(ctx context.Context, tx Tx, dto *models.LicenseDTO) (*models.License, error) {
	id := uuid.New()
	dto.ID = &id

	enabled := true
	if dto.RenewalTaskEnabled != nil {
		enabled = *dto.RenewalTaskEnabled
	}

	query := fmt.Sprintf(`INSERT INTO %s (id, realm_id, name, vendor, external_id, version, edition, login, password, license_key, total_seats,
			purchase_date, expires_at, auto_renew, supplier, purchase_price, site_id,
			renewal_task_enabled, notes, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, '')::date, NULLIF($13, '')::date, $14, $15, NULLIF($16, '')::numeric, $17, $18, $19, $20)`,
		Tables.Licenses)

	_, err := r.getExec(tx).Exec(ctx, query,
		id, dto.RealmID, dto.Name, dto.Vendor, dto.ExternalID, dto.Version, dto.Edition, dto.Login, dto.Password, dto.LicenseKey, dto.TotalSeats,
		dto.PurchaseDate, dto.ExpiresAt, dto.AutoRenew, dto.Supplier, dto.PurchasePrice, dto.SiteID,
		enabled, dto.Notes, dto.CreatedBy)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return r.getByID(ctx, tx, &models.GetLicenseByIdDTO{ID: id, RealmID: dto.RealmID})
}

func (r *LicenseRepo) Update(ctx context.Context, tx Tx, dto *models.LicenseDTO) (*models.License, error) {
	enabled := true
	if dto.RenewalTaskEnabled != nil {
		enabled = *dto.RenewalTaskEnabled
	}

	query := fmt.Sprintf(`UPDATE %s SET name=$2, vendor=$3, external_id=$4, version=$5, edition=$6,
			login=$7, password=$8, license_key=$9, total_seats=$10,
			purchase_date=NULLIF($11, '')::date, expires_at=NULLIF($12, '')::date, auto_renew=$13,
			supplier=$14, purchase_price=NULLIF($15, '')::numeric, site_id=$16,
			renewal_task_enabled=$17, notes=$18, updated_at=NOW()
		WHERE id=$1 AND realm_id=$19`, Tables.Licenses)

	res, err := r.getExec(tx).Exec(ctx, query,
		dto.ID, dto.Name, dto.Vendor, dto.ExternalID, dto.Version, dto.Edition, dto.Login, dto.Password, dto.LicenseKey, dto.TotalSeats,
		dto.PurchaseDate, dto.ExpiresAt, dto.AutoRenew, dto.Supplier, dto.PurchasePrice, dto.SiteID,
		enabled, dto.Notes, dto.RealmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if res.RowsAffected() == 0 {
		return nil, models.ErrNotFound
	}
	return r.getByID(ctx, tx, &models.GetLicenseByIdDTO{ID: *dto.ID, RealmID: dto.RealmID})
}

func (r *LicenseRepo) Delete(ctx context.Context, dto *models.DelLicenseDTO) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE id = $1 AND realm_id = $2`, Tables.Licenses)
	_, err := r.db.Exec(ctx, query, dto.ID, dto.RealmID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}
