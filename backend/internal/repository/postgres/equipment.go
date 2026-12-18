package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EquipmentRepo struct {
	db *pgxpool.Pool
	Transaction
}

func NewEquipmentRepo(db *pgxpool.Pool, tr Transaction) *EquipmentRepo {
	return &EquipmentRepo{db: db, Transaction: tr}
}

// EquipmentUnits — единицы оборудования: CRUD, дерево, статы, держатель/статус.
type EquipmentUnits interface {
	Get(ctx context.Context, filter *models.EquipmentFilter) ([]*models.Equipment, int, error)
	GetByID(ctx context.Context, req *models.GetEquipmentByIdDTO) (*models.Equipment, error)
	// GetChildren возвращает непосредственных потомков узла (состав комплекта).
	GetChildren(ctx context.Context, realmID, parentID uuid.UUID) ([]*models.Equipment, error)
	// GetTree возвращает один уровень дерева оборудования: корни реалма
	// (ParentID == nil) либо непосредственных детей узла (физсостав + члены
	// комплекта). Узлы несут HasChildren/ChildCount, чтобы клиент рисовал шеврон
	// и счётчик без загрузки поддерева. Возвращает (узлы, всего на уровне).
	GetTree(ctx context.Context, dto *models.GetEquipmentTreeDTO) ([]*models.EquipmentTreeNode, int, error)
	// GetStats возвращает счётчики оборудования реалма для шапки страницы.
	GetStats(ctx context.Context, realmID uuid.UUID) (*models.EquipmentStats, error)
	// GetAncestors возвращает цепочку предков узла (без самого узла) — для проверки циклов.
	GetAncestors(ctx context.Context, realmID, id uuid.UUID) ([]uuid.UUID, error)
	// Create вставляет единицу и возвращает её. Событие журнала пишется в той же
	// транзакции (см. сервис), поэтому tx приходит снаружи: nil — работа через пул.
	Create(ctx context.Context, tx Tx, dto *models.EquipmentDTO) (*models.Equipment, error)
	// Update перезаписывает единицу и возвращает её новое состояние.
	Update(ctx context.Context, tx Tx, dto *models.EquipmentDTO) (*models.Equipment, error)
	Delete(ctx context.Context, dto *models.DelEquipmentDTO) error
	// SetHolderAndStatus обновляет держателя, место и статус единицы.
	SetHolderAndStatus(ctx context.Context, tx Tx, dto *models.EquipmentHolderDTO) error
	// SetStatus меняет только статус единицы.
	SetStatus(ctx context.Context, tx Tx, realmID, id uuid.UUID, status models.EquipmentStatus) error
	// SetParent меняет только физического родителя единицы (установку/снятие).
	SetParent(ctx context.Context, tx Tx, realmID, id uuid.UUID, parentID *uuid.UUID) error
	// GetUserFullName и GetSiteName резолвят подписи ссылок для снимка события
	// (журнал иммутабелен, а FK объявлены ON DELETE SET NULL).
	GetUserFullName(ctx context.Context, userID uuid.UUID) (string, error)
	// GetUserDepartmentName — название отдела пользователя (снимок для акта).
	GetUserDepartmentName(ctx context.Context, userID uuid.UUID) (string, error)
	GetSiteName(ctx context.Context, siteID uuid.UUID) (string, error)
}

// Equipment — полный репозиторий оборудования.
type Equipment interface {
	EquipmentTypes
	EquipmentShops
	EquipmentUnits
	EquipmentAssignments
	EquipmentEvents
	EquipmentStock
	EquipmentCompositions
	EquipmentKitTemplates
	EquipmentActs
	EquipmentInventoryNumbers
	EquipmentPeriodicTasks
	EquipmentOperationTasks
	EquipmentInstallations
}

// equipmentSelectBase — выборка единицы со справочными полями (тип, площадка,
// ФИО держателя), именем контейнера (физический родитель или логический комплект)
// и COUNT(*) OVER() для тотала страницы.
//
// Вычисляемые колонки получают явные алиасы: чтение идёт по именам (db-теги
// models.Equipment), и без алиаса COALESCE(...) отдался бы колонкой «coalesce»,
// а полю модели соответствует «type_name».
func equipmentSelectBase() string {
	return fmt.Sprintf(`SELECT 
			e.id, e.realm_id, e.type_id,
			COALESCE(et.name, '') AS type_name,
			COALESCE(et.kind::text, '') AS type_kind,
			COALESCE(et.icon, '') AS type_icon,
			COALESCE(e.quantity_tracked, false) AS quantity_tracked,
			COALESCE(e.quantity_milli, 0) AS quantity_milli,
			COALESCE(et.unit::text, 'piece') AS unit,
			e.name, e.vendor, e.model,
			e.serial_number, e.inventory_number, e.specs, e.shop, e.order_number, e.status,
			e.parent_id, e.site_id, COALESCE(s.name, '') AS site_name,
			e.holder_user_id, e.holder_name,
			COALESCE(%s, '') AS holder_user_full_name,
			COALESCE(hd.name, (SELECT d.name FROM %s a LEFT JOIN %s d ON d.id = a.department_id
				WHERE a.equipment_id = e.id AND a.unassigned_at IS NULL
				ORDER BY a.assigned_at DESC LIMIT 1), '') AS holder_department_name,
			(SELECT a.return_due_at FROM %s a
				WHERE a.equipment_id = e.id AND a.unassigned_at IS NULL
				ORDER BY a.assigned_at DESC LIMIT 1) AS return_due_at,
			e.location_id, COALESCE(sl.name, '') AS location_name,
			e.purchase_date::text, e.commissioned_at::text,
			e.warranty_duration_value, e.warranty_duration_unit, e.warranty_until::text,
			e.service_life_duration_value, e.service_life_duration_unit, e.service_life_until::text,
			e.notes,
			e.is_kit, e.kit_id, e.created_by, e.created_at, e.updated_at,
			COALESCE(
				(SELECT p.name FROM %s p WHERE p.id = e.parent_id),
				(SELECT k.name FROM %s k WHERE k.id = e.kit_id)
			) AS container_name,
			COUNT(*) OVER() AS total_count
		FROM %s e
		LEFT JOIN %s et ON et.id = e.type_id
		LEFT JOIN %s s ON s.id = e.site_id
		LEFT JOIN %s sl ON sl.id = e.location_id
		LEFT JOIN %s u ON u.id = e.holder_user_id
		LEFT JOIN %s hd ON hd.id = u.department_id`,
		fullNameSQL("u"),
		Tables.EquipmentAssignments, Tables.Departments,
		Tables.EquipmentAssignments,
		Tables.Equipment, Tables.Equipment, Tables.Equipment, Tables.EquipmentTypes, Tables.Sites, Tables.SiteLocations, Tables.Users, Tables.Departments)
}

// equipmentRow — строка выборки единицы: сама единица и тотал страницы
// (COUNT(*) OVER()), который в модель не входит.
type equipmentRow struct {
	models.Equipment
	TotalCount int `db:"total_count"`
}

// scanEquipmentRow читает одну строку equipmentSelectBase по именам колонок
// (db-теги models.Equipment). Порядок колонок в запросе не важен, а несовпадение
// «колонка ↔ поле» даёт ошибку, а не тихую подмену значений: при позиционном
// сканировании вставка колонки в середину SELECT сдвигала бы значения в чужие
// поля (две uuid-колонки — без единого признака).
func scanEquipmentRow(row pgx.CollectableRow) (*models.Equipment, int, error) {
	scanned, err := pgx.RowToStructByName[equipmentRow](row)
	if err != nil {
		return nil, 0, err
	}
	item := scanned.Equipment
	if len(item.Specs) == 0 {
		item.Specs = []byte("{}")
	}
	item.Quantity = models.FormatQuantity(item.QuantityMilli)
	if item.Unit == "" {
		item.Unit = models.EquipmentUnitPiece
	}
	return &item, scanned.TotalCount, nil
}

// scanEquipmentRows читает все строки выборки единиц. Второе значение — тотал
// страницы из COUNT(*) OVER() (0, если строк нет).
func scanEquipmentRows(rows pgx.Rows) ([]*models.Equipment, int, error) {
	data := []*models.Equipment{}
	total := 0
	for rows.Next() {
		item, rowTotal, err := scanEquipmentRow(rows)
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

// addEquipmentSearch добавляет подстрочный поиск по реквизитам единицы и
// держателю. Одна формула на плоский список (Get) и дерево (GetTree): иначе
// «найти по номеру заказа» работало бы в одном режиме и не работало в другом.
// Держатель: ФИО одной строкой (поиск «Иванов Иван» целиком), отдельно
// фамилия/имя/username/email и свободное имя (e.holder_name); алиас u —
// джойн держателя в equipmentSelectBase, он есть в обоих режимах.
// Пустая строка — условие не добавляется.
func addEquipmentSearch(w *whereBuilder, search *string) {
	if search == nil || *search == "" {
		return
	}
	pattern := "%" + *search + "%"
	terms := []string{
		"e.name", "e.vendor", "e.model", "e.serial_number", "e.inventory_number",
		"e.order_number", "e.shop", "e.holder_name",
		fullNameSQL("u"), "u.last_name", "u.first_name", "u.username", "u.email", "hd.name", "hd.abbreviation",
	}
	parts := make([]string, 0, len(terms))
	for _, term := range terms {
		w.idx++
		parts = append(parts, fmt.Sprintf("%s ILIKE $%d", term, w.idx))
		w.args = append(w.args, pattern)
	}
	// Отдел свободного держателя: снимок открытой выдачи (у системного
	// держателя отдел уже покрыт hd.name выше).
	w.idx++
	parts = append(parts, fmt.Sprintf(`EXISTS (SELECT 1 FROM %s a JOIN %s d ON d.id = a.department_id
		WHERE a.equipment_id = e.id AND a.unassigned_at IS NULL AND (d.name ILIKE $%d OR d.abbreviation ILIKE $%d))`,
		Tables.EquipmentAssignments, Tables.Departments, w.idx, w.idx))
	w.args = append(w.args, pattern)
	w.add("(" + strings.Join(parts, " OR ") + ")")
}

// addEquipmentPlaces объединяет выбранные места через OR: «площадка целиком»
// даёт условие только по site_id, «локация» — пару site_id + location_id. Так
// мультиселект может содержать и площадки, и отдельные локации одновременно,
// не превращая выбор локации в выбор всей площадки.
func addEquipmentPlaces(w *whereBuilder, places []models.EquipmentPlaceFilter) {
	if len(places) == 0 {
		return
	}
	parts := make([]string, 0, len(places))
	for _, place := range places {
		if place.LocationID == nil {
			w.idx++
			parts = append(parts, fmt.Sprintf("e.site_id = $%d", w.idx))
			w.args = append(w.args, place.SiteID)
			continue
		}
		siteIdx, locationIdx := w.idx+1, w.idx+2
		w.idx += 2
		parts = append(parts, fmt.Sprintf("(e.site_id = $%d AND e.location_id = $%d)", siteIdx, locationIdx))
		w.args = append(w.args, place.SiteID, *place.LocationID)
	}
	w.add("(" + strings.Join(parts, " OR ") + ")")
}

func (r *EquipmentRepo) Get(ctx context.Context, filter *models.EquipmentFilter) ([]*models.Equipment, int, error) {
	w := &whereBuilder{}
	eq(w, "e.realm_id", &filter.RealmID)
	inListOrEq(w, "e.type_id", filter.TypeIDs, filter.TypeID)
	inListOrEq(w, "e.status", filter.Statuses, filter.Status)
	eq(w, "e.is_kit", filter.IsKit)
	inListOrEq(w, "e.holder_user_id", filter.HolderIDs, filter.HolderID)
	if len(filter.Places) > 0 {
		addEquipmentPlaces(w, filter.Places)
	} else {
		eq(w, "e.site_id", filter.SiteID)
		eq(w, "e.location_id", filter.LocationID)
	}

	// Комплекты — логическая группировка, не физическая единица. На них нельзя
	// завести заявку, поэтому при подборе оборудования для заявки их исключаем.
	if filter.ExcludeKits {
		w.idx++
		w.add(fmt.Sprintf("e.is_kit = $%d", w.idx))
		w.args = append(w.args, false)
	}

	// LicenseList — срез для лицензионных селектов выдачи/переноса: типы
	// с show_in_license_list плюс единицы без типа (комплекты). Серверный
	// фильтр вместо клиентского по первым N единицам общего списка:
	// раньше нужные единицы могли не попасть в окно limit вообще.
	if filter.LicenseList {
		w.add("(e.type_id IS NULL OR et.show_in_license_list)")
	}

	// Списанное — «архив»: в общем списке его нет. Явный выбор статусов (в т.ч.
	// written_off в мультиселекте) или флаг includeWrittenOff возвращают записи.
	// Условие добавляем, только когда статус не задан: при явном фильтре IN/=
	// списанные уже попадут в выборку ровно тогда, когда их выбрали.
	if filter.Status == nil && len(filter.Statuses) == 0 && !filter.IncludeWrittenOff {
		w.add("e.status <> 'written_off'")
	}

	if filter.WarrantyWithinDays != nil && *filter.WarrantyWithinDays > 0 {
		w.idx++
		w.add(fmt.Sprintf("e.warranty_until IS NOT NULL AND e.warranty_until >= CURRENT_DATE AND e.warranty_until <= CURRENT_DATE + ($%d * interval '1 day')", w.idx))
		w.args = append(w.args, *filter.WarrantyWithinDays)
	}

	like := func(column string, val *string) {
		if val == nil || *val == "" {
			return
		}
		w.idx++
		w.add(fmt.Sprintf("%s ILIKE $%d", column, w.idx))
		w.args = append(w.args, "%"+*val+"%")
	}
	like("e.serial_number", filter.Serial)
	like("e.inventory_number", filter.Inventory)

	if filter.Search != nil && *filter.Search != "" {
		addEquipmentSearch(w, filter.Search)
	}

	query := equipmentSelectBase()
	if len(w.clauses) > 0 {
		query += " WHERE " + strings.Join(w.clauses, " AND ")
	}
	// Сортировка по типу (справочник): как у категорий по глобальному sort_order,
	// список единиц/комплектов идёт типами группирующим образом — клиенту не
	// нужно самому держать порядок групп, достаточно groupBy по type_id.
	// С заданным фильтром гарантии ведомость читается по возрастанию даты
	// окончания — именно для этого фильтр и задают.
	if filter.WarrantyWithinDays != nil && *filter.WarrantyWithinDays > 0 {
		query += " ORDER BY e.warranty_until ASC, e.name"
	} else {
		query += " ORDER BY COALESCE(et.sort_order, 0), e.name"
	}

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

	data, total, err := scanEquipmentRows(rows)
	if err != nil {
		return nil, 0, err
	}
	return data, total, nil
}

func (r *EquipmentRepo) GetByID(ctx context.Context, req *models.GetEquipmentByIdDTO) (*models.Equipment, error) {
	return r.getByID(ctx, nil, req)
}

// getByID — общая реализация чтения единицы. Внутри транзакции читать нужно через
// неё же (tx), иначе пул не увидит ещё не закоммиченную строку: так Create/Update
// возвращают состояние, записанное в той же транзакции.
//
// Чтение идёт через Query, а не QueryRow: сопоставление строки с моделью по
// именам колонок (pgx.RowToStructByName) требует описания полей, а его знает
// только набор строк — у одиночной строки pgx.Row их не отдаёт.
func (r *EquipmentRepo) getByID(ctx context.Context, tx Tx, req *models.GetEquipmentByIdDTO) (*models.Equipment, error) {
	query := equipmentSelectBase() + ` WHERE e.id = $1 AND e.realm_id = $2`

	rows, err := r.getExec(tx).Query(ctx, query, req.ID, req.RealmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data, _, err := scanEquipmentRows(rows)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, models.ErrNotFound
	}
	return data[0], nil
}

// GetStats возвращает счётчики единиц реалма (всего не-комплектов, комплектов и
// комплектующих/расходников на складе) для подписи в шапке страницы. Обычные
// карточки считаются по одной, количественные — по целым единицам остатка;
// дробная часть тысячных в счётчик не попадает.
func (r *EquipmentRepo) GetStats(ctx context.Context, realmID uuid.UUID) (*models.EquipmentStats, error) {
	query := fmt.Sprintf(`SELECT
			COUNT(*) FILTER (WHERE NOT e.is_kit)::int,
			COUNT(*) FILTER (WHERE e.is_kit)::int,
			(
				COUNT(*) FILTER (WHERE NOT e.is_kit AND NOT e.quantity_tracked AND e.status = 'in_stock' AND et.kind IN ('component', 'consumable'))
				+ COALESCE(FLOOR(SUM(e.quantity_milli) FILTER (
					WHERE NOT e.is_kit AND e.quantity_tracked
					  AND e.status IN ('in_stock', 'out_of_stock')
					  -- количественная периферия — тот же складской запас, что и расходники
					  AND et.kind IN ('consumable', 'periphery')
				) / 1000), 0)::bigint
			)::int
		FROM %s e
		LEFT JOIN %s et ON et.id = e.type_id
		WHERE e.realm_id = $1`, Tables.Equipment, Tables.EquipmentTypes)

	stats := &models.EquipmentStats{}
	if err := r.db.QueryRow(ctx, query, realmID).Scan(&stats.Units, &stats.Kits, &stats.StockParts); err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return stats, nil
}

// durationUnitOrYears приводит единицу длительности к допустимой CHECK
// ('years'/'months'): пустая строка (прямые вызовы репозитория в обход
// сервисной нормализации) не должна падать на ограничении.
func durationUnitOrYears(unit string) string {
	if unit == "months" {
		return "months"
	}
	return "years"
}

func (r *EquipmentRepo) Create(ctx context.Context, tx Tx, dto *models.EquipmentDTO) (*models.Equipment, error) {
	id := uuid.New()
	dto.ID = &id

	specs := dto.Specs
	if len(specs) == 0 {
		specs = []byte("{}")
	}

	// type_id NULL-able: у комплекта типа нет (см. equipment_type_nullable_for_kits).
	var typeID any
	if dto.TypeID != nil {
		typeID = dto.TypeID
	}
	query := fmt.Sprintf(`INSERT INTO %s (id, realm_id, type_id, name, vendor, model, serial_number, inventory_number,
			specs, shop, order_number, status, parent_id, site_id, holder_user_id, holder_name, location_id, purchase_date, warranty_until, notes, created_by, is_kit,
			commissioned_at, service_life_until, warranty_duration_value, warranty_duration_unit, service_life_duration_value, service_life_duration_unit)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''), $9::jsonb, NULLIF($10, ''), NULLIF($11, ''), $12, $13, $14, $15, NULLIF($16, ''), $17, $18::date, $19::date, $20, $21, $22, $23::date, $24::date, $25, $26, $27, $28)`,
		Tables.Equipment)

	_, err := r.getExec(tx).Exec(ctx, query,
		id, dto.RealmID, typeID, dto.Name, dto.Vendor, dto.Model,
		dto.SerialNumber, dto.InventoryNumber, specs, dto.Shop, dto.OrderNumber, dto.Status, dto.ParentID, dto.SiteID,
		dto.HolderUserID, dto.HolderName, dto.LocationID, dto.PurchaseDate, dto.WarrantyUntil,
		dto.Notes, dto.CreatedBy, dto.IsKit,
		dto.CommissionedAt, dto.ServiceLifeUntil, dto.WarrantyDurationValue, durationUnitOrYears(dto.WarrantyDurationUnit),
		dto.ServiceLifeDurationValue, durationUnitOrYears(dto.ServiceLifeDurationUnit))
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}

	// Новое название магазина из freeSolo-поля попадает в справочник подсказок —
	// в той же транзакции, чтобы список и единица не расходились.
	if dto.Shop != nil {
		if err := r.EnsureShop(ctx, tx, dto.RealmID, *dto.Shop); err != nil {
			return nil, err
		}
	}

	return r.getByID(ctx, tx, &models.GetEquipmentByIdDTO{ID: id, RealmID: dto.RealmID})
}

func (r *EquipmentRepo) Update(ctx context.Context, tx Tx, dto *models.EquipmentDTO) (*models.Equipment, error) {
	specs := dto.Specs
	if len(specs) == 0 {
		specs = []byte("{}")
	}

	// type_id NULL-able: у комплекта типа нет.
	var typeID any
	if dto.TypeID != nil {
		typeID = dto.TypeID
	}
	query := fmt.Sprintf(`UPDATE %s SET type_id=$2, name=$3, vendor=$4, model=$5, serial_number=$6, inventory_number=$7,
			specs=$8::jsonb, shop=NULLIF($9, ''), order_number=NULLIF($10, ''), status=$11, parent_id=$12, site_id=$13, holder_user_id=$14, holder_name=$15, location_id=$16,
			purchase_date=$17::date, warranty_until=$18::date, notes=$19,
			commissioned_at=$20::date, service_life_until=$21::date,
			warranty_duration_value=$22, warranty_duration_unit=$23,
			service_life_duration_value=$24, service_life_duration_unit=$25,
			updated_at=NOW()
		WHERE id=$1 AND realm_id=$26`, Tables.Equipment)

	res, err := r.getExec(tx).Exec(ctx, query,
		dto.ID, typeID, dto.Name, dto.Vendor, dto.Model,
		dto.SerialNumber, dto.InventoryNumber, specs, dto.Shop, dto.OrderNumber, dto.Status, dto.ParentID, dto.SiteID,
		dto.HolderUserID, dto.HolderName, dto.LocationID, dto.PurchaseDate, dto.WarrantyUntil,
		dto.Notes, dto.CommissionedAt, dto.ServiceLifeUntil,
		dto.WarrantyDurationValue, durationUnitOrYears(dto.WarrantyDurationUnit),
		dto.ServiceLifeDurationValue, durationUnitOrYears(dto.ServiceLifeDurationUnit), dto.RealmID)
	if err != nil {
		// Предварительная проверка merge_key в сервисе не защищает от гонки двух
		// правок: вторую останавливает partial unique index. Отдаём доменную
		// ошибку, а не сырой 23505.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "uq_equipment_quantity_merge" {
			return nil, models.ErrEquipmentQuantityDuplicate
		}
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if tag := res.RowsAffected(); tag == 0 {
		return nil, models.ErrNotFound
	}
	// Магазин мог быть изменён только в этой форме — добавляем его в справочник.
	if dto.Shop != nil {
		if err := r.EnsureShop(ctx, tx, dto.RealmID, *dto.Shop); err != nil {
			return nil, err
		}
	}
	return r.getByID(ctx, tx, &models.GetEquipmentByIdDTO{ID: *dto.ID, RealmID: dto.RealmID})
}

func (r *EquipmentRepo) Delete(ctx context.Context, dto *models.DelEquipmentDTO) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE id = $1 AND realm_id = $2`, Tables.Equipment)

	_, err := r.db.Exec(ctx, query, dto.ID, dto.RealmID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

// SetHolderAndStatus обновляет держателя, место и статус единицы.
func (r *EquipmentRepo) SetHolderAndStatus(ctx context.Context, tx Tx, dto *models.EquipmentHolderDTO) error {
	query := fmt.Sprintf(`UPDATE %s SET holder_user_id = $2, holder_name = NULLIF($3, ''), site_id = $4,
			location_id = $5, status = $6, updated_at = NOW() WHERE id = $1`, Tables.Equipment)

	_, err := r.getExec(tx).Exec(ctx, query, dto.ID, dto.UserID, dto.HolderName, dto.SiteID, dto.LocationID, dto.Status)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

// SetStatus меняет только статус единицы.
func (r *EquipmentRepo) SetStatus(ctx context.Context, tx Tx, realmID, id uuid.UUID, status models.EquipmentStatus) error {
	query := fmt.Sprintf(`UPDATE %s SET status = $3, updated_at = NOW() WHERE id = $1 AND realm_id = $2`, Tables.Equipment)

	res, err := r.getExec(tx).Exec(ctx, query, id, realmID, status)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if res.RowsAffected() == 0 {
		return models.ErrNotFound
	}
	return nil
}

// SetParent меняет только parent_id: compose-операциям не нужна полная модель,
// поэтому здесь нет повторного SELECT с JOIN-ами, как в Update.
func (r *EquipmentRepo) SetParent(ctx context.Context, tx Tx, realmID, id uuid.UUID, parentID *uuid.UUID) error {
	query := fmt.Sprintf(`UPDATE %s SET parent_id = $3, updated_at = NOW() WHERE id = $1 AND realm_id = $2`, Tables.Equipment)

	res, err := r.getExec(tx).Exec(ctx, query, id, realmID, parentID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	if res.RowsAffected() == 0 {
		return models.ErrNotFound
	}
	return nil
}
