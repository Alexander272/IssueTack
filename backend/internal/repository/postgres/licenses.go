package postgres

import (
	"context"
	"errors"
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
	// GetStats — фасетные счётчики по фильтру без самого фасета (search/site/vendor).
	GetStats(ctx context.Context, filter *models.LicenseFilter) (*models.LicenseStats, error)
	// GetHolders — distinct держатели с открытыми выдачами лицензий: сотрудники и устройства (фильтр реестра).
	GetHolders(ctx context.Context, filter *models.LicenseFilter) (*models.LicenseHolders, error)

	// Категории лицензий (справочник реалма; мутации гейтит сервис по supervisor).
	GetCategories(ctx context.Context, realmID uuid.UUID) ([]*models.LicenseCategory, error)
	GetCategoryByID(ctx context.Context, realmID, id uuid.UUID) (*models.LicenseCategory, error)
	CreateCategory(ctx context.Context, dto *models.LicenseCategoryDTO) (*models.LicenseCategory, error)
	UpdateCategory(ctx context.Context, dto *models.LicenseCategoryDTO) (*models.LicenseCategory, error)
	DeleteCategory(ctx context.Context, realmID, id uuid.UUID) error

	// Доступ по категориям лицензий: скоуп категорий актора (публичные +
	// категории с can_read), проверка доступа к категории, гранты
	// (список/upsert/delete; мутации гейтит сервис по supervisor).
	GetCategoryAccessScope(ctx context.Context, realmID, userID uuid.UUID) ([]uuid.UUID, error)
	CanAccessLicenseCategory(ctx context.Context, realmID, userID, categoryID uuid.UUID, canWrite bool) (bool, error)
	ListCategoryAccess(ctx context.Context, realmID uuid.UUID) ([]*models.LicenseCategoryAccess, error)
	UpsertCategoryAccess(ctx context.Context, dto *models.LicenseCategoryAccessDTO) (*models.LicenseCategoryAccess, error)
	DeleteCategoryAccess(ctx context.Context, id uuid.UUID) error
	// DeleteCategoryAccessBySubject удаляет грант доступа к категории по
	//subject_type + subject_id + category_id + realm_id. При передаче
	// can_read=false и can_write=false в SetCategoryAccess эта операция
	// выполняется автоматически, делая категорию публичной.
	DeleteCategoryAccessBySubject(ctx context.Context, realmID, categoryID, subjectID uuid.UUID, subjectType string) error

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
	// LinkHolder привязывает свободную выдачу к сотруднику/оборудованию:
	// заданное поле ставится, свободное имя очищается.
	LinkHolder(ctx context.Context, tx Tx, realmID, assignmentID uuid.UUID, holderUserID, equipmentID *uuid.UUID) error
	// SplitAssignment заменяет одну открытую выдачу несколькими по частям
	// (каждая по 1 месту) под блокировкой строки лицензии с проверкой лимита.
	SplitAssignment(ctx context.Context, tx Tx, realmID, licenseID, assignmentID uuid.UUID, actorID *uuid.UUID, parts []models.LicenseHolderInput) ([]*models.LicenseAssignment, error)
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
	// GetKeys — все непустые ключи лицензий реалма (дедуп при импорте: повторный
	// импорт того же файла не должен плодить дубликаты с тем же ключом).
	GetKeys(ctx context.Context, realmID uuid.UUID) ([]string, error)
	// GetVendors/GetVersions — distinct значения для freeSolo-подсказок формы.
	GetVendors(ctx context.Context, realmID uuid.UUID) ([]string, error)
	GetVersions(ctx context.Context, realmID uuid.UUID) ([]string, error)
	GetShops(ctx context.Context, realmID uuid.UUID) ([]string, error)
}

// licenseSelectBase — выборка лицензии с площадкой, занятыми местами и
// COUNT(*) OVER() для тотала страницы. Ключ в выборке есть: маскирует его
// сервис по праву вызывающего, а не репозиторий.
func licenseSelectBase() string {
	// Открытые держатели для реестра: параллельные массивы подписей и типов
	// (сервис склеит в Holders). Порядок в обоих одинаковый: дата выдачи, id —
	// иначе подписи и типы разъедутся между массивами.
	holdersSubquery := fmt.Sprintf(`
			SELECT COALESCE(NULLIF(TRIM(hu.last_name || ' ' || hu.first_name), ''), hu.username, a.holder_name, eq.name, '') AS label,
				CASE WHEN a.holder_user_id IS NOT NULL THEN 'employee'
					WHEN a.holder_name IS NOT NULL AND a.holder_name <> '' THEN 'free'
					ELSE 'device' END AS kind,
				a.assigned_at, a.id, a.seats
			FROM %s a
			LEFT JOIN %s hu ON hu.id = a.holder_user_id
			LEFT JOIN %s eq ON eq.id = a.equipment_id
			WHERE a.license_id = l.id AND a.returned_at IS NULL`,
		Tables.LicenseAssignments, Tables.Users, Tables.Equipment)
	holdersCols := fmt.Sprintf(
		`COALESCE((SELECT ARRAY_AGG(label ORDER BY assigned_at, id) FROM (%s) s WHERE label <> ''), ARRAY[]::text[]) AS holders_labels,
			COALESCE((SELECT ARRAY_AGG(kind ORDER BY assigned_at, id) FROM (%s) s WHERE label <> ''), ARRAY[]::text[]) AS holders_kinds,
			COALESCE((SELECT ARRAY_AGG(id::text ORDER BY assigned_at, id) FROM (%s) s WHERE label <> ''), ARRAY[]::text[]) AS holders_ids,
			COALESCE((SELECT ARRAY_AGG(seats ORDER BY assigned_at, id) FROM (%s) s WHERE label <> ''), ARRAY[]::int[]) AS holders_seats,`,
		holdersSubquery, holdersSubquery, holdersSubquery, holdersSubquery)
	return fmt.Sprintf(`SELECT
			l.id, l.realm_id, l.name, l.vendor, l.external_id, l.version, l.edition,
			l.login, l.password, l.license_key, l.card_key,
			l.total_seats,
			COALESCE((SELECT SUM(a.seats) FROM %s a
				WHERE a.license_id = l.id AND a.returned_at IS NULL), 0) AS used_seats,
			%s
			l.purchase_date::text, l.activation_date::text, l.term_months, l.expires_at::text, l.auto_renew, l.shop, l.order_number,
			l.site_id, COALESCE(s.name, '') AS site_name,
			l.category_id, COALESCE(cat.name, '') AS category_name,
			l.renewal_task_enabled, l.is_defective, l.notes, l.created_by, l.created_at, l.updated_at,
			COUNT(*) OVER() AS total_count
		FROM %s l
		LEFT JOIN %s s ON s.id = l.site_id
		LEFT JOIN %s cat ON cat.id = l.category_id`,
		Tables.LicenseAssignments, holdersCols, Tables.Licenses, Tables.Sites, Tables.LicenseCategories)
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

// licenseWhere собирает WHERE-условия списка/статистики из фильтра (ссылки на l.*).
func licenseWhere(w *whereBuilder, filter *models.LicenseFilter) {
	eq(w, "l.realm_id", &filter.RealmID)
	eq(w, "l.site_id", filter.SiteID)

	if filter.Search != nil && *filter.Search != "" {
		pattern := "%" + *filter.Search + "%"
		w.idx++
		// Держатели: открытые назначения считаются поиском по людям (ФИО/
		// username/email пользователя, свободное имя) и оборудованию (сервер).
		// Один параметр переиспользуется во всех полях EXISTS.
		holderParam := w.idx + 8
		w.add(fmt.Sprintf(`(l.name ILIKE $%d OR l.vendor ILIKE $%d OR l.shop ILIKE $%d
			OR l.external_id ILIKE $%d OR l.version ILIKE $%d OR l.edition ILIKE $%d OR l.login ILIKE $%d OR l.order_number ILIKE $%d
			OR EXISTS (SELECT 1 FROM %s a
				LEFT JOIN %s hu ON hu.id = a.holder_user_id
				LEFT JOIN %s eq ON eq.id = a.equipment_id
				LEFT JOIN %s ad ON ad.id = a.department_id
				LEFT JOIN %s ud ON ud.id = hu.department_id
				WHERE a.license_id = l.id AND a.returned_at IS NULL
					AND (hu.last_name ILIKE $%d OR hu.first_name ILIKE $%d OR hu.username ILIKE $%d OR hu.email ILIKE $%d
						OR a.holder_name ILIKE $%d OR eq.name ILIKE $%d OR ad.name ILIKE $%d OR ud.name ILIKE $%d
						OR ad.abbreviation ILIKE $%d OR ud.abbreviation ILIKE $%d)))`,
			w.idx, w.idx+1, w.idx+2, w.idx+3, w.idx+4, w.idx+5, w.idx+6, w.idx+7,
			Tables.LicenseAssignments, Tables.Users, Tables.Equipment, Tables.Departments, Tables.Departments,
			holderParam, holderParam, holderParam, holderParam, holderParam, holderParam, holderParam, holderParam, holderParam, holderParam))
		w.args = append(w.args, pattern, pattern, pattern, pattern, pattern, pattern, pattern, pattern, pattern)
		w.idx += 8
	}
	if filter.Vendor != nil && *filter.Vendor != "" {
		w.idx++
		w.add(fmt.Sprintf("l.vendor ILIKE $%d", w.idx))
		w.args = append(w.args, "%"+*filter.Vendor+"%")
	}
	if len(filter.Vendors) > 0 {
		w.idx++
		w.add(fmt.Sprintf("EXISTS (SELECT 1 FROM unnest($%d::text[]) AS v(x) WHERE l.vendor ILIKE v.x)", w.idx))
		w.args = append(w.args, filter.Vendors)
	}
	if len(filter.SiteIDs) > 0 {
		w.idx++
		w.add(fmt.Sprintf("l.site_id = ANY($%d::uuid[])", w.idx))
		w.args = append(w.args, filter.SiteIDs)
	}
	if len(filter.HolderIDs) > 0 {
		w.idx++
		w.add(fmt.Sprintf(`EXISTS (SELECT 1 FROM %s a WHERE a.license_id = l.id AND a.returned_at IS NULL AND a.holder_user_id = ANY($%d::uuid[]))`,
			Tables.LicenseAssignments, w.idx))
		w.args = append(w.args, filter.HolderIDs)
	}
	if len(filter.EquipmentIDs) > 0 {
		w.idx++
		w.add(fmt.Sprintf(`EXISTS (SELECT 1 FROM %s a WHERE a.license_id = l.id AND a.returned_at IS NULL AND a.equipment_id = ANY($%d::uuid[]))`,
			Tables.LicenseAssignments, w.idx))
		w.args = append(w.args, filter.EquipmentIDs)
	}
	if len(filter.CategoryIDs) > 0 {
		w.idx++
		w.add(fmt.Sprintf("l.category_id = ANY($%d::uuid[])", w.idx))
		w.args = append(w.args, filter.CategoryIDs)
	}

	// Скоуп доступа по категориям (ставит сервис): лицензии без категории видны
	// всегда, с категорией — только из разрешённого набора. nil — без ограничений.
	if filter.CategoryScopeIDs != nil {
		if len(filter.CategoryScopeIDs) == 0 {
			w.add("l.category_id IS NULL")
		} else {
			w.idx++
			w.add(fmt.Sprintf("(l.category_id IS NULL OR l.category_id = ANY($%d::uuid[]))", w.idx))
			w.args = append(w.args, filter.CategoryScopeIDs)
		}
	}
	if filter.ExpiresFrom != nil && *filter.ExpiresFrom != "" {
		w.idx++
		w.add(fmt.Sprintf("l.expires_at >= $%d::date", w.idx))
		w.args = append(w.args, *filter.ExpiresFrom)
	}
	if filter.ExpiresTo != nil && *filter.ExpiresTo != "" {
		w.idx++
		w.add(fmt.Sprintf("l.expires_at <= $%d::date", w.idx))
		w.args = append(w.args, *filter.ExpiresTo)
	}

	if filter.Status != nil {
		switch *filter.Status {
		case models.LicenseStatusPerpetual:
			w.add("l.expires_at IS NULL AND l.term_months IS NULL")
		case models.LicenseStatusPending:
			w.add("l.expires_at IS NULL AND l.term_months IS NOT NULL")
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

	if filter.NoFreeSeats {
		w.add(fmt.Sprintf(`(l.total_seats > 0 AND %s >= l.total_seats)`,
			fmt.Sprintf("(SELECT COALESCE(SUM(a.seats),0) FROM %s a WHERE a.license_id = l.id AND a.returned_at IS NULL)", Tables.LicenseAssignments)))
	}
}

func (r *LicenseRepo) Get(ctx context.Context, filter *models.LicenseFilter) ([]*models.License, int, error) {
	w := &whereBuilder{}
	licenseWhere(w, filter)
	order := licenseOrder(filter)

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

// GetStats — фасетные счётчики реестра одним агрегатным запросом: множество
// фильтруется поиском/площадкой/вендором, но НЕ самим фасетом (статус/свободные
// места из фильтра принудительно сбрасываются), чтобы чип показывал результат
// клика по нему при текущем виде. Суммарные свободные места не считаем:
// места разных продуктов несуммируемы; вместо них — дефицит (NoFreeSeats)
// и его подмножество с перерасходом (OverLimit).
func (r *LicenseRepo) GetStats(ctx context.Context, filter *models.LicenseFilter) (*models.LicenseStats, error) {
	facetless := *filter
	facetless.Status = nil
	facetless.FreeSeats = false
	facetless.NoFreeSeats = false

	w := &whereBuilder{}
	licenseWhere(w, &facetless)

	query := fmt.Sprintf(`SELECT
			COUNT(*)::int,
			COUNT(*) FILTER (WHERE expires_at >= CURRENT_DATE AND expires_at <= CURRENT_DATE + %d)::int,
			COUNT(*) FILTER (WHERE expires_at < CURRENT_DATE)::int,
			COUNT(*) FILTER (WHERE expires_at IS NULL AND term_months IS NULL)::int,
			COUNT(*) FILTER (WHERE expires_at IS NULL AND term_months IS NOT NULL)::int,
			COUNT(*) FILTER (WHERE total_seats > 0 AND used >= total_seats)::int,
			COUNT(*) FILTER (WHERE total_seats > 0 AND used > total_seats)::int
		FROM (
			SELECT l.expires_at, l.term_months, l.total_seats,
				COALESCE((SELECT SUM(a.seats) FROM %s a WHERE a.license_id = l.id AND a.returned_at IS NULL), 0) AS used
			FROM %s l`,
		models.LicenseExpiringSoonDays, Tables.LicenseAssignments, Tables.Licenses)
	if len(w.clauses) > 0 {
		query += " WHERE " + strings.Join(w.clauses, " AND ")
	}
	query += "\n\t\t) sub"

	stats := &models.LicenseStats{}
	if err := r.db.QueryRow(ctx, query, w.args...).Scan(
		&stats.Total, &stats.ExpiringSoon, &stats.Expired, &stats.Perpetual, &stats.Pending,
		&stats.NoFreeSeats, &stats.OverLimit,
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
			purchase_date, activation_date, expires_at, auto_renew, shop, order_number, site_id,
			renewal_task_enabled, notes, created_by, term_months, category_id, card_key, is_defective)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, '')::date, NULLIF($13, '')::date, NULLIF($14, '')::date, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25)`,
		Tables.Licenses)

	_, err := r.getExec(tx).Exec(ctx, query,
		id, dto.RealmID, dto.Name, dto.Vendor, dto.ExternalID, dto.Version, dto.Edition, dto.Login, dto.Password, dto.LicenseKey, dto.TotalSeats,
		dto.PurchaseDate, dto.ActivationDate, dto.ExpiresAt, dto.AutoRenew, dto.Shop, dto.OrderNumber, dto.SiteID,
		enabled, dto.Notes, dto.CreatedBy, dto.TermMonths, dto.CategoryID, dto.CardKey, dto.IsDefective)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if err := r.ensureShop(ctx, tx, dto.RealmID, dto.Shop); err != nil {
		return nil, err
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
			purchase_date=NULLIF($11, '')::date, activation_date=NULLIF($12, '')::date,
			expires_at=NULLIF($13, '')::date, auto_renew=$14,
			shop=$15, order_number=$16, site_id=$17,
			renewal_task_enabled=$18, notes=$19, term_months=$21, category_id=$22, card_key=$23, is_defective=$24, updated_at=NOW()
		WHERE id=$1 AND realm_id=$20`, Tables.Licenses)

	res, err := r.getExec(tx).Exec(ctx, query,
		dto.ID, dto.Name, dto.Vendor, dto.ExternalID, dto.Version, dto.Edition, dto.Login, dto.Password, dto.LicenseKey, dto.TotalSeats,
		dto.PurchaseDate, dto.ActivationDate, dto.ExpiresAt, dto.AutoRenew, dto.Shop, dto.OrderNumber, dto.SiteID,
		enabled, dto.Notes, dto.RealmID, dto.TermMonths, dto.CategoryID, dto.CardKey, dto.IsDefective)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if res.RowsAffected() == 0 {
		return nil, models.ErrNotFound
	}
	if err := r.ensureShop(ctx, tx, dto.RealmID, dto.Shop); err != nil {
		return nil, err
	}
	return r.getByID(ctx, tx, &models.GetLicenseByIdDTO{ID: *dto.ID, RealmID: dto.RealmID})
}

// distinctTexts — distinct непустых значений колонки реалма для подсказок формы.
func (r *LicenseRepo) distinctTexts(ctx context.Context, realmID uuid.UUID, column string) ([]string, error) {
	query := fmt.Sprintf(`SELECT DISTINCT %s FROM %s WHERE realm_id = $1 AND %s <> '' ORDER BY %s`,
		column, Tables.Licenses, column, column)
	rows, err := r.db.Query(ctx, query, realmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, v)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}

// GetKeys возвращает непустые ключи всех лицензий реалма (для дедупа импорта).
func (r *LicenseRepo) GetKeys(ctx context.Context, realmID uuid.UUID) ([]string, error) {
	return r.distinctTexts(ctx, realmID, "license_key")
}

func (r *LicenseRepo) GetVendors(ctx context.Context, realmID uuid.UUID) ([]string, error) {
	return r.distinctTexts(ctx, realmID, "vendor")
}

func (r *LicenseRepo) GetVersions(ctx context.Context, realmID uuid.UUID) ([]string, error) {
	return r.distinctTexts(ctx, realmID, "version")
}

// GetShops — общий с оборудованием справочник магазинов (equipment_shops)
// плюс уже встречавшиеся в лицензиях значения, которых там ещё нет.
func (r *LicenseRepo) GetShops(ctx context.Context, realmID uuid.UUID) ([]string, error) {
	query := fmt.Sprintf(`SELECT name FROM (
			SELECT shop AS name FROM %s WHERE realm_id = $1 AND shop <> ''
			UNION
			SELECT name FROM %s WHERE realm_id = $1
		) shops ORDER BY name`, Tables.Licenses, Tables.EquipmentShops)
	rows, err := r.db.Query(ctx, query, realmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, v)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}

// ensureShop дописывает магазин лицензии в общий с оборудованием справочник
// (как EnsureShop у оборудования): новое значение сразу доступно подсказкам
// в обеих формах. Вызывается в той же транзакции сохранения лицензии.
func (r *LicenseRepo) ensureShop(ctx context.Context, tx Tx, realmID uuid.UUID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	query := fmt.Sprintf(`INSERT INTO %s (realm_id, name) VALUES ($1, $2)
		ON CONFLICT (realm_id, name) DO NOTHING`, Tables.EquipmentShops)
	if _, err := r.getExec(tx).Exec(ctx, query, realmID, name); err != nil {
		return MapError(fmt.Errorf("failed to ensure shop: %w", err))
	}
	return nil
}

// GetCategories — справочник категорий реалма по алфавиту.
func (r *LicenseRepo) GetCategories(ctx context.Context, realmID uuid.UUID) ([]*models.LicenseCategory, error) {
	query := fmt.Sprintf(`SELECT id, realm_id, name, created_at, updated_at FROM %s
		WHERE realm_id = $1 ORDER BY lower(name)`, Tables.LicenseCategories)
	rows, err := r.db.Query(ctx, query, realmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.LicenseCategory{}
	for rows.Next() {
		item := &models.LicenseCategory{}
		if err := rows.Scan(&item.ID, &item.RealmID, &item.Name, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}

func (r *LicenseRepo) GetCategoryByID(ctx context.Context, realmID, id uuid.UUID) (*models.LicenseCategory, error) {
	query := fmt.Sprintf(`SELECT id, realm_id, name, created_at, updated_at FROM %s
		WHERE id = $1 AND realm_id = $2`, Tables.LicenseCategories)
	item := &models.LicenseCategory{}
	err := r.db.QueryRow(ctx, query, id, realmID).Scan(&item.ID, &item.RealmID, &item.Name, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrNotFound
	}
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return item, nil
}

func (r *LicenseRepo) CreateCategory(ctx context.Context, dto *models.LicenseCategoryDTO) (*models.LicenseCategory, error) {
	id := uuid.New()
	query := fmt.Sprintf(`INSERT INTO %s (id, realm_id, name) VALUES ($1, $2, $3)`, Tables.LicenseCategories)
	if _, err := r.db.Exec(ctx, query, id, dto.RealmID, strings.TrimSpace(dto.Name)); err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return r.GetCategoryByID(ctx, dto.RealmID, id)
}

func (r *LicenseRepo) UpdateCategory(ctx context.Context, dto *models.LicenseCategoryDTO) (*models.LicenseCategory, error) {
	query := fmt.Sprintf(`UPDATE %s SET name = $3, updated_at = NOW() WHERE id = $1 AND realm_id = $2`, Tables.LicenseCategories)
	res, err := r.db.Exec(ctx, query, *dto.ID, dto.RealmID, strings.TrimSpace(dto.Name))
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if res.RowsAffected() == 0 {
		return nil, models.ErrNotFound
	}
	return r.GetCategoryByID(ctx, dto.RealmID, *dto.ID)
}

func (r *LicenseRepo) DeleteCategory(ctx context.Context, realmID, id uuid.UUID) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE id = $1 AND realm_id = $2`, Tables.LicenseCategories)
	res, err := r.db.Exec(ctx, query, id, realmID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if res.RowsAffected() == 0 {
		return models.ErrNotFound
	}
	return nil
}

func (r *LicenseRepo) Delete(ctx context.Context, dto *models.DelLicenseDTO) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE id = $1 AND realm_id = $2`, Tables.Licenses)
	_, err := r.db.Exec(ctx, query, dto.ID, dto.RealmID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}
