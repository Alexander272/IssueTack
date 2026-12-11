package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// EquipmentInstallations — факт установки единицы: предикат «установлена» и
// момент установки. Единственное место, где живёт определение установленной
// единицы: его используют автостарт периодических задач, отмена при снятии,
// completion-guard и reconcile — расходятся они не должны.
type EquipmentInstallations interface {
	// IsInstalled сообщает, установлена ли единица прямо сейчас: физический
	// родитель, открытое членство в комплекте или открытое размещение без
	// держателя от даты ввода (статус любой, кроме in_stock и written_off:
	// размещённая единица в ремонте/дефекте остаётся установленной).
	// Списанная (written_off) и удалённая единица установленной не считается
	// ни по одной ветке.
	IsInstalled(ctx context.Context, equipmentID uuid.UUID) (bool, error)
	// GetInstallationMoment возвращает бизнес-дату установки и момент записи
	// операции. nil без ошибки — единица не установлена либо дату достоверно
	// определить нельзя (например, установка без события журнала): вызывающий
	// пропускает единицу, а не угадывает дату.
	GetInstallationMoment(ctx context.Context, equipmentID uuid.UUID) (*models.EquipmentInstallationMoment, error)
	// GetInstallReconcileCandidates — дешёвый SQL-фильтр входа reconcile:
	// установленные живые единицы типа, у которых для шаблона нет ни одного
	// экземпляра <> 'cancelled'. Остальные проверки (момент, ручная отмена)
	// идут по этому короткому списку точечно.
	GetInstallReconcileCandidates(ctx context.Context, realmID, typeID, templateID uuid.UUID) ([]*models.Equipment, error)
}

// GetInstallReconcileCandidates — см. интерфейс. Три ветки установленности
// повторяют предикат IsInstalled в выборке: на входе reconcile это один
// запрос вместо трёх точечных на единицу.
func (r *EquipmentRepo) GetInstallReconcileCandidates(ctx context.Context, realmID, typeID, templateID uuid.UUID) ([]*models.Equipment, error) {
	query := equipmentSelectBase() + fmt.Sprintf(` WHERE e.realm_id = $1 AND e.type_id = $2
		AND e.status <> 'written_off' AND COALESCE(e.quantity_tracked, false) = false
		AND (e.parent_id IS NOT NULL
			OR EXISTS (SELECT 1 FROM %s kc WHERE kc.component_id = e.id AND kc.ended_at IS NULL)
			OR (e.status <> 'in_stock' AND e.commissioned_at IS NOT NULL AND EXISTS (
				SELECT 1 FROM %s a
				WHERE a.equipment_id = e.id AND a.unassigned_at IS NULL
				  AND a.user_id IS NULL AND (a.holder_name IS NULL OR a.holder_name = '')
				  AND (a.assigned_at AT TIME ZONE 'UTC')::date = e.commissioned_at
			)))
		AND NOT EXISTS (
			SELECT 1 FROM %s i
			WHERE i.realm_id = $3 AND i.template_id = $4 AND i.equipment_id = e.id AND i.status <> 'cancelled'
		)
		ORDER BY e.name LIMIT 1000`,
		Tables.KitCompositions, Tables.EquipmentAssignments, Tables.EquipmentPeriodicTaskInstances)

	rows, err := r.db.Query(ctx, query, realmID, typeID, realmID, templateID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to query install reconcile candidates: %w", err))
	}
	defer rows.Close()

	data, _, err := scanEquipmentRows(rows)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// IsInstalled — предикат из интерфейса (см. EquipmentInstallations).
func (r *EquipmentRepo) IsInstalled(ctx context.Context, equipmentID uuid.UUID) (bool, error) {
	query := fmt.Sprintf(`SELECT EXISTS (
		SELECT 1 FROM %s e
		WHERE e.id = $1 AND e.status <> 'written_off' AND (
			e.parent_id IS NOT NULL
			OR EXISTS (SELECT 1 FROM %s kc WHERE kc.component_id = e.id AND kc.ended_at IS NULL)
			OR (e.status <> 'in_stock' AND e.commissioned_at IS NOT NULL AND EXISTS (
				SELECT 1 FROM %s a
				WHERE a.equipment_id = e.id AND a.unassigned_at IS NULL
				  AND a.user_id IS NULL AND (a.holder_name IS NULL OR a.holder_name = '')
				  AND (a.assigned_at AT TIME ZONE 'UTC')::date = e.commissioned_at
			))
		)
	) AS exists`,
		Tables.Equipment, Tables.KitCompositions, Tables.EquipmentAssignments)

	var exists bool
	if err := r.db.QueryRow(ctx, query, equipmentID).Scan(&exists); err != nil {
		return false, MapError(fmt.Errorf("failed to check equipment installed: %w", err))
	}
	return exists, nil
}

// GetInstallationMoment возвращает момент установки (см. интерфейс).
// Ветка физического состава: дата — последнее событие component_added по
// единице; события нет (старый путь мог его не писать) — nil, дату не угадываем.
// Ветка логического комплекта: бизнес-дата — started_at открытой записи
// состава, recorded-момент — последнее component_added по паре
// (комплект, компонент); события нет — recorded падает на бизнес-дату
// (известное расхождение: при бэкдейте recorded окажется раньше отмены,
// сделанной уже после фактической установки).
func (r *EquipmentRepo) GetInstallationMoment(ctx context.Context, equipmentID uuid.UUID) (*models.EquipmentInstallationMoment, error) {
	var parentID *uuid.UUID
	var status string
	var commissionedDate *time.Time
	err := r.db.QueryRow(ctx,
		fmt.Sprintf(`SELECT parent_id, status::text, commissioned_at FROM %s WHERE id = $1`, Tables.Equipment),
		equipmentID,
	).Scan(&parentID, &status, &commissionedDate)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, MapError(fmt.Errorf("failed to get equipment for installation moment: %w", err))
	}
	if status == string(models.EquipmentStatusWrittenOff) {
		return nil, nil
	}

	if parentID != nil {
		var at models.EquipmentInstallationMoment
		err = r.db.QueryRow(ctx, fmt.Sprintf(`
			SELECT created_at FROM %s
			WHERE component_id = $1 AND event_type::text = 'component_added'
			ORDER BY created_at DESC LIMIT 1`,
			Tables.EquipmentEvents), equipmentID,
		).Scan(&at.At)
		if err != nil {
			if err == pgx.ErrNoRows {
				return nil, nil
			}
			return nil, MapError(fmt.Errorf("failed to get installation moment: %w", err))
		}
		// Физический состав не хранит бизнес-дату установки: момент события —
		// одновременно дата планирования и момент записи операции.
		at.RecordedAt = at.At
		return &at, nil
	}

	// Логический комплект: открытое членство.
	var kitID uuid.UUID
	var at models.EquipmentInstallationMoment
	err = r.db.QueryRow(ctx, fmt.Sprintf(`
		SELECT kit_id, started_at FROM %s
		WHERE component_id = $1 AND ended_at IS NULL
		ORDER BY started_at DESC LIMIT 1`,
		Tables.KitCompositions), equipmentID,
	).Scan(&kitID, &at.At)
	if err != nil && err != pgx.ErrNoRows {
		return nil, MapError(fmt.Errorf("failed to get kit installation moment: %w", err))
	}
	if err == nil {
		at.RecordedAt = at.At
		var recordedAt time.Time
		err = r.db.QueryRow(ctx, fmt.Sprintf(`
			SELECT created_at FROM %s
			WHERE equipment_id = $1 AND component_id = $2 AND event_type::text = 'component_added'
			ORDER BY created_at DESC LIMIT 1`,
			Tables.EquipmentEvents), kitID, equipmentID,
		).Scan(&recordedAt)
		if err != nil && err != pgx.ErrNoRows {
			return nil, MapError(fmt.Errorf("failed to get kit installation recorded moment: %w", err))
		}
		if err == nil {
			at.RecordedAt = recordedAt
		}
		return &at, nil
	}

	// Ввод в эксплуатацию на месте: открытое размещение без держателя.
	// Статус не привязан к in_use: размещённая единица в ремонте/дефекте
	// остаётся установленной (её строка размещения открыта), а складская
	// строка после возврата отсекается статусом in_stock и несовпадением
	// даты строки с датой ввода.
	if status == string(models.EquipmentStatusInStock) || commissionedDate == nil {
		return nil, nil
	}
	var assignmentID uuid.UUID
	err = r.db.QueryRow(ctx, fmt.Sprintf(`
		SELECT id, assigned_at FROM %s
		WHERE equipment_id = $1 AND unassigned_at IS NULL
		  AND user_id IS NULL AND (holder_name IS NULL OR holder_name = '')
		ORDER BY assigned_at DESC LIMIT 1`,
		Tables.EquipmentAssignments), equipmentID,
	).Scan(&assignmentID, &at.At)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, MapError(fmt.Errorf("failed to get placement installation moment: %w", err))
	}
	if at.At.UTC().Format("2006-01-02") != commissionedDate.UTC().Format("2006-01-02") {
		// Открытая строка не от даты ввода — это складская строка после
		// возврата, а не размещение.
		return nil, nil
	}
	at.RecordedAt = at.At
	var recordedAt time.Time
	err = r.db.QueryRow(ctx, fmt.Sprintf(`
		SELECT created_at FROM %s
		WHERE equipment_id = $1 AND assignment_id = $2 AND event_type::text = 'assigned'
		ORDER BY created_at DESC LIMIT 1`,
		Tables.EquipmentEvents), equipmentID, assignmentID,
	).Scan(&recordedAt)
	if err != nil && err != pgx.ErrNoRows {
		return nil, MapError(fmt.Errorf("failed to get placement recorded moment: %w", err))
	}
	if err == nil {
		at.RecordedAt = recordedAt
	}
	return &at, nil
}
