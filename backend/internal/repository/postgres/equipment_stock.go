package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// EquipmentStock — количественный учёт: upsert позиции по merge_key,CHANGE
// остатка под блокировкой и журнал движений. Партий нет: одна карточка на
// нормализованный identity, приход добавляет количество, списание убавляет.
type EquipmentStock interface {
	// UpsertQuantity вставляет новую количественную позицию либо прибавляет
	// количество к существующей. inserted=true, если строка создана.
	UpsertQuantity(ctx context.Context, tx Tx, dto *models.EquipmentDTO, quantityMilli int64, set bool) (*models.Equipment, bool, error)
	// LockQuantity блокирует строку позиции до конца транзакции.
	LockQuantity(ctx context.Context, tx Tx, realmID, id uuid.UUID) (*models.Equipment, error)
	// ChangeQuantity меняет остаток на delta (может быть отрицательным) и
	// возвращает новое значение. CHECK в БД не даёт уйти в минус.
	ChangeQuantity(ctx context.Context, tx Tx, realmID, id uuid.UUID, delta int64) (int64, error)
	// SetQuantity устанавливает остаток (режим импорта «установить остаток»).
	SetQuantity(ctx context.Context, tx Tx, realmID, id uuid.UUID, quantityMilli int64) error
	// CreateMovement пишет строку журнала. quantityAfterMilli — остаток сразу
	// после операции, reason обязателен для списания (CHECK в БД).
	CreateMovement(ctx context.Context, tx Tx, m *models.EquipmentStockMovement) error
	// GetMovements возвращает журнал позиции.
	GetMovements(ctx context.Context, realmID, id uuid.UUID) ([]*models.EquipmentStockMovement, error)
	// HasQuantityTrackedByType — есть ли у типа позиции количественного учёта.
	HasQuantityTrackedByType(ctx context.Context, realmID, typeID uuid.UUID) (bool, error)
	// FindByMergeKey ищет позицию по ключу слития без блокировки (для Update).
	FindByMergeKey(ctx context.Context, tx Tx, realmID, id uuid.UUID, mergeKey string) (*uuid.UUID, error)
	// LockQuantityKey сериализует операции с одной позицией по ключу слития,
	// включая случай, когда строки ещё нет (advisory-лок живёт до коммита).
	LockQuantityKey(ctx context.Context, tx Tx, mergeKey string) error
}

func (r *EquipmentRepo) UpsertQuantity(ctx context.Context, tx Tx, dto *models.EquipmentDTO, quantityMilli int64, set bool) (*models.Equipment, bool, error) {
	id := uuid.New()
	if dto.ID != nil && *dto.ID != uuid.Nil {
		id = *dto.ID
	}

	// Выражения и предикат ON CONFLICT повторяют partial unique index из
	// миграции: с merge_key это одна колонка, но PostgreSQL требует совпадения.
	query := fmt.Sprintf(`
		INSERT INTO %s (
			id, realm_id, type_id, name, vendor, model, serial_number, inventory_number,
			specs, shop, order_number, status, site_id, location_id,
			purchase_date, warranty_until, notes, created_by,
			quantity_tracked, quantity_milli, is_kit
		) VALUES (
			-- name/vendor/model/notes в БД NOT NULL: пустое значение должно
			-- остаться пустой строкой, а не превратиться в NULL (serial/shop/
			-- order_number — nullable, там NULLIF уместен).
			$1, $2, $3, BTRIM($4), BTRIM($5), BTRIM($6),
			NULLIF(BTRIM($7), ''), $8, $9::jsonb, NULLIF(BTRIM($10), ''), NULLIF(BTRIM($11), ''),
			$12, $13, $14, $15::date, $16::date, BTRIM($17), $18,
			true, $19, false
		)
		ON CONFLICT (merge_key) WHERE quantity_tracked DO UPDATE SET
			quantity_milli = CASE WHEN $20 THEN EXCLUDED.quantity_milli
			                      ELSE %s.quantity_milli + EXCLUDED.quantity_milli END,
			-- Нулевой остаток — отдельный статус, а не списание: позицию можно
			-- пополнить. INSERT выше получает тот же статус из сервиса.
			status = CASE WHEN (CASE WHEN $20 THEN EXCLUDED.quantity_milli
			                      ELSE %s.quantity_milli + EXCLUDED.quantity_milli END) = 0
			              THEN 'out_of_stock'::equipment_status
			              ELSE 'in_stock'::equipment_status END,
			updated_at = NOW()
		RETURNING id, quantity_milli, (xmax = 0) AS inserted`, Tables.Equipment, Tables.Equipment, Tables.Equipment)

	actor := actorUUID(dto.Actor)
	specs := string(dto.Specs)
	if specs == "" {
		specs = "{}"
	}
	item := &models.Equipment{}
	var inserted bool
	err := r.getExec(tx).QueryRow(ctx, query,
		id, dto.RealmID, dto.TypeID, dto.Name, dto.Vendor, dto.Model,
		dto.SerialNumber, dto.InventoryNumber, specs, dto.Shop, dto.OrderNumber,
		dto.Status, dto.SiteID, dto.LocationID,
		dto.PurchaseDate, dto.WarrantyUntil, dto.Notes, actor, quantityMilli, set,
	).Scan(&item.ID, &item.QuantityMilli, &inserted)
	if err != nil {
		return nil, false, MapError(fmt.Errorf("failed to upsert quantity. error: %w", err))
	}
	item.Quantity = models.FormatQuantity(item.QuantityMilli)

	// Полная карточка нужна вызывающему (merged-ветка отдаёт существующие
	// реквизиты). Читаем тем же connection, что и upsert, — иначе в транзакции
	// изменения ещё не видны.
	full, err := r.getByIDEsc(ctx, tx, dto.RealmID, item.ID)
	if err != nil {
		return nil, false, err
	}
	return full, inserted, nil
}

func (r *EquipmentRepo) LockQuantity(ctx context.Context, tx Tx, realmID, id uuid.UUID) (*models.Equipment, error) {
	query := fmt.Sprintf(`SELECT id FROM %s WHERE id = $1 AND realm_id = $2 AND quantity_tracked FOR UPDATE`, Tables.Equipment)
	var found uuid.UUID
	if err := r.getExec(tx).QueryRow(ctx, query, id, realmID).Scan(&found); err != nil {
		return nil, MapError(fmt.Errorf("failed to lock quantity position. error: %w", err))
	}
	return r.getByIDEsc(ctx, tx, realmID, id)
}

func (r *EquipmentRepo) ChangeQuantity(ctx context.Context, tx Tx, realmID, id uuid.UUID, delta int64) (int64, error) {
	query := fmt.Sprintf(`UPDATE %s SET quantity_milli = quantity_milli + $3, updated_at = NOW()
		WHERE id = $1 AND realm_id = $2 AND quantity_tracked
		RETURNING quantity_milli`, Tables.Equipment)
	var value int64
	if err := r.getExec(tx).QueryRow(ctx, query, id, realmID, delta).Scan(&value); err != nil {
		return 0, MapError(fmt.Errorf("failed to change quantity. error: %w", err))
	}
	return value, nil
}

func (r *EquipmentRepo) SetQuantity(ctx context.Context, tx Tx, realmID, id uuid.UUID, quantityMilli int64) error {
	query := fmt.Sprintf(`UPDATE %s SET quantity_milli = $3, updated_at = NOW()
		WHERE id = $1 AND realm_id = $2 AND quantity_tracked`, Tables.Equipment)
	if _, err := r.getExec(tx).Exec(ctx, query, id, realmID, quantityMilli); err != nil {
		return MapError(fmt.Errorf("failed to set quantity. error: %w", err))
	}
	return nil
}

func (r *EquipmentRepo) CreateMovement(ctx context.Context, tx Tx, m *models.EquipmentStockMovement) error {
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	query := fmt.Sprintf(`INSERT INTO %s
		(id, realm_id, equipment_id, movement_type, quantity_milli, quantity_after_milli, reason, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, Tables.EquipmentStockMovements)
	_, err := r.getExec(tx).Exec(ctx, query,
		m.ID, m.RealmID, m.EquipmentID, m.MovementType, m.QuantityMilli, m.AfterMilli, m.Reason, m.CreatedBy)
	if err != nil {
		return MapError(fmt.Errorf("failed to create stock movement. error: %w", err))
	}
	return nil
}

func (r *EquipmentRepo) GetMovements(ctx context.Context, realmID, id uuid.UUID) ([]*models.EquipmentStockMovement, error) {
	query := fmt.Sprintf(`SELECT m.id, m.equipment_id, m.movement_type, m.quantity_milli,
			m.quantity_after_milli, m.reason, m.created_by, m.created_at,
			%s AS user_name
		FROM %s m JOIN %s e ON e.id = m.equipment_id
		LEFT JOIN %s u ON u.id = m.created_by
		WHERE m.equipment_id = $1 AND e.realm_id = $2
		ORDER BY m.created_at DESC`, fullNameSQL("u"),
		Tables.EquipmentStockMovements, Tables.Equipment, Tables.Users)

	rows, err := r.db.Query(ctx, query, id, realmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.EquipmentStockMovement{}
	for rows.Next() {
		item := &models.EquipmentStockMovement{}
		var userName *string
		if err := rows.Scan(&item.ID, &item.EquipmentID, &item.MovementType, &item.QuantityMilli,
			&item.AfterMilli, &item.Reason, &item.CreatedBy, &item.CreatedAt, &userName); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		if userName != nil {
			item.UserName = *userName
		}
		item.Quantity = models.FormatQuantity(item.QuantityMilli)
		item.QuantityAfter = models.FormatQuantity(item.AfterMilli)
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, nil
}

func (r *EquipmentRepo) HasQuantityTrackedByType(ctx context.Context, realmID, typeID uuid.UUID) (bool, error) {
	query := fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s WHERE realm_id = $1 AND type_id = $2 AND quantity_tracked)`, Tables.Equipment)
	var exists bool
	if err := r.db.QueryRow(ctx, query, realmID, typeID).Scan(&exists); err != nil {
		return false, MapError(fmt.Errorf("failed to check quantity positions. error: %w", err))
	}
	return exists, nil
}

// FindByMergeKey проверяет Update на конфликт с другой количественной карточкой.
// Возвращает id найденной позиции или nil, если ключ свободен.
func (r *EquipmentRepo) LockQuantityKey(ctx context.Context, tx Tx, mergeKey string) error {
	// Ordinary row lock не поможет, когда позиции ещё нет: две транзакции могут
	// не увидеть друг друга и обе дойти до INSERT. Advisory-лок по ключу держится
	// до конца транзакции, поэтому вторая операция увидит уже закоммиченную строку.
	query := `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`
	if _, err := r.getExec(tx).Exec(ctx, query, mergeKey); err != nil {
		return MapError(fmt.Errorf("failed to lock quantity key. error: %w", err))
	}
	return nil
}

func (r *EquipmentRepo) FindByMergeKey(ctx context.Context, tx Tx, realmID, id uuid.UUID, mergeKey string) (*uuid.UUID, error) {
	query := fmt.Sprintf(`
		SELECT id FROM %s
		WHERE realm_id = $1 AND quantity_tracked AND merge_key = $2 AND id <> $3
		LIMIT 1`, Tables.Equipment)
	var found uuid.UUID
	err := r.getExec(tx).QueryRow(ctx, query, realmID, mergeKey, id).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to check merge key. error: %w", err))
	}
	return &found, nil
}

// getByIDEsc читает полную карточку через тот же executor, что и preceding
// операция (в транзакции видны ещё не закоммиченные изменения). Стандартный
// GetByID ходит через пул и внутри транзакции не сработает.
func (r *EquipmentRepo) getByIDEsc(ctx context.Context, tx Tx, realmID, id uuid.UUID) (*models.Equipment, error) {
	// Одиночная единица читается через Query, а не QueryRow: pgx.Row не отдаёт
	// описания колонок, без которых RowToStructByName не работает.
	query := fmt.Sprintf(`%s WHERE e.id = $1 AND e.realm_id = $2`, equipmentSelectBase())
	rows, err := r.getExec(tx).Query(ctx, query, id, realmID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, MapError(err)
		}
		return nil, models.ErrNotFound
	}
	item, _, err := scanEquipmentRow(rows)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to scan equipment. error: %w", err))
	}
	return item, nil
}

func actorUUID(a *models.Actor) *uuid.UUID {
	if a == nil || a.ID == uuid.Nil {
		return nil
	}
	id := a.ID
	return &id
}
