package equipment

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// GetPeriodicTaskTemplates возвращает шаблоны периодических задач реалма.
// Если equipmentTypeID != nil, фильтрует по типу.
func (s *EquipmentPeriodicTaskService) GetPeriodicTaskTemplates(ctx context.Context, realmID uuid.UUID, equipmentTypeID *uuid.UUID) ([]*models.EquipmentTypePeriodicTask, error) {
	return s.repo.GetPeriodicTaskTemplates(ctx, realmID, equipmentTypeID)
}

// GetPeriodicTaskTemplateByID возвращает шаблон по ID.
func (s *EquipmentPeriodicTaskService) GetPeriodicTaskTemplateByID(ctx context.Context, id uuid.UUID, realmID uuid.UUID) (*models.EquipmentTypePeriodicTask, error) {
	return s.repo.GetPeriodicTaskTemplateByID(ctx, nil, id, realmID)
}

// CreatePeriodicTaskTemplate создаёт шаблон периодической задачи.
func (s *EquipmentPeriodicTaskService) CreatePeriodicTaskTemplate(ctx context.Context, dto *models.EquipmentTypePeriodicTaskDTO) (*models.EquipmentTypePeriodicTask, error) {
	if dto.Title == "" {
		return nil, models.ErrNotValid
	}
	if dto.CategoryID == uuid.Nil {
		return nil, models.ErrNotValid
	}
	if dto.RealmID == uuid.Nil {
		return nil, models.ErrNotValid
	}
	if dto.EquipmentTypeID == uuid.Nil {
		return nil, models.ErrNotValid
	}
	if !hasPeriod(dto.PeriodYears, dto.PeriodMonths, dto.PeriodDays) {
		return nil, models.ErrNotValid
	}
	normalized, err := normalizePeriodicTemplateDTO(dto)
	if err != nil {
		return nil, err
	}
	dto = normalized

	var template *models.EquipmentTypePeriodicTask
	var createErr error
	createErr = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		var txErr error
		template, txErr = s.repo.CreatePeriodicTaskTemplate(ctx, tx, dto)
		if txErr != nil {
			return txErr
		}

		// Если autoStartOnFirstAssign = true, создаём pending-задачи для всех единиц
		// типа, у которых ещё нет цепочки. Автор шаблона — создатель заявки.
		if dto.AutoStartOnFirstAssign && dto.CreatedBy != nil {
			if createErr = s.createInitialInstancesForType(ctx, tx, template, dto.CreatedBy); createErr != nil {
				return fmt.Errorf("failed to create initial instances: %w", createErr)
			}
		}
		// Аналогично для установки: единицы, уже установленные на этот момент,
		// получают первый запуск от даты установки (дату не удаётся определить
		// достоверно — единица пропускается). При обоих флагах pending один
		// (частичный уникальный индекс): досев от выдачи идёт первым, поэтому
		// у единицы, имеющей и выдачу, и установку, origin будет assign.
		if dto.AutoStartOnInstall && dto.CreatedBy != nil {
			if createErr = s.createInitialInstallInstancesForType(ctx, tx, template, dto.CreatedBy); createErr != nil {
				return fmt.Errorf("failed to create initial install instances: %w", createErr)
			}
		}

		return nil
	})
	if createErr != nil {
		return nil, createErr
	}
	return template, nil
}

// createInitialInstancesForType создаёт pending-задачи для всех единиц типа с
// последней выдачей (старт = дата выдачи + период). Единицы без выдачи пропускаются:
// первый старт для них вручную.
func (s *EquipmentPeriodicTaskService) createInitialInstancesForType(ctx context.Context, tx repository.Tx, template *models.EquipmentTypePeriodicTask, initiatorID *uuid.UUID) error {
	equipment, _, err := s.repo.Get(ctx, &models.EquipmentFilter{
		RealmID: template.RealmID,
		TypeID:  &template.EquipmentTypeID,
		Limit:   1000,
	})
	if err != nil {
		return fmt.Errorf("failed to get equipment: %w", err)
	}

	for _, eq := range equipment {
		assignment, err := s.repo.GetLastAssignmentForEquipment(ctx, eq.ID)
		if err != nil {
			return fmt.Errorf("failed to get assignment for equipment %s: %w", eq.ID, err)
		}
		if assignment == nil || assignment.AssignedAt.IsZero() {
			// Нет выдачи — первый старт не планируем.
			continue
		}

		instance := &models.EquipmentPeriodicTaskInstance{
			ID:               uuid.New(),
			RealmID:          template.RealmID,
			TemplateID:       template.ID,
			EquipmentID:      eq.ID,
			Status:           models.TaskInstancePending,
			ScheduledAt:      assignment.AssignedAt.AddDate(template.PeriodYears, template.PeriodMonths, template.PeriodDays),
			LastAssignmentID: &assignment.ID,
			CreatedBy:        initiatorID,
		}
		if _, err := s.repo.CreatePeriodicTaskInstance(ctx, tx, instance); err != nil {
			return fmt.Errorf("failed to create instance: %w", err)
		}
	}

	return nil
}

// createInitialInstallInstancesForType создаёт pending-задачи для уже
// установленных единиц типа (старт = дата установки + период). Единицы без
// достоверно определяемой даты установки пропускаются: функцию повторно
// использует reconcile-джоба, и угадывать дату там так же нельзя.
func (s *EquipmentPeriodicTaskService) createInitialInstallInstancesForType(ctx context.Context, tx repository.Tx, template *models.EquipmentTypePeriodicTask, initiatorID *uuid.UUID) error {
	equipment, _, err := s.repo.Get(ctx, &models.EquipmentFilter{
		RealmID: template.RealmID,
		TypeID:  &template.EquipmentTypeID,
		Limit:   1000,
	})
	if err != nil {
		return fmt.Errorf("failed to get equipment: %w", err)
	}

	for _, eq := range equipment {
		if eq.QuantityTracked || eq.Status == models.EquipmentStatusWrittenOff {
			continue
		}
		moment, err := s.repo.GetInstallationMoment(ctx, eq.ID)
		if err != nil {
			return fmt.Errorf("failed to get installation moment: %w", err)
		}
		if moment == nil {
			continue
		}
		if err := s.createInstallPending(ctx, tx, template, eq, moment, initiatorID); err != nil {
			return err
		}
	}

	return nil
}

// UpdatePeriodicTaskTemplate обновляет шаблон периодической задачи. Автор
// (created_by) сохраняется: при пустом CreatedBy (обновление старого шаблона)
// COALESCE оставляет прежнего.
func (s *EquipmentPeriodicTaskService) UpdatePeriodicTaskTemplate(ctx context.Context, dto *models.EquipmentTypePeriodicTaskDTO) (*models.EquipmentTypePeriodicTask, error) {
	if dto.Title == "" {
		return nil, models.ErrNotValid
	}
	if dto.CategoryID == uuid.Nil {
		return nil, models.ErrNotValid
	}
	if dto.RealmID == uuid.Nil {
		return nil, models.ErrNotValid
	}
	if dto.EquipmentTypeID == uuid.Nil {
		return nil, models.ErrNotValid
	}
	if !hasPeriod(dto.PeriodYears, dto.PeriodMonths, dto.PeriodDays) {
		return nil, models.ErrNotValid
	}
	normalized, err := normalizePeriodicTemplateDTO(dto)
	if err != nil {
		return nil, err
	}
	dto = normalized

	var template *models.EquipmentTypePeriodicTask
	var updateErr error
	updateErr = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		var txErr error
		template, txErr = s.repo.UpdatePeriodicTaskTemplate(ctx, tx, dto)
		return txErr
	})
	if updateErr != nil {
		return nil, updateErr
	}
	return template, nil
}

// DeletePeriodicTaskTemplate удаляет шаблон периодической задачи.
func (s *EquipmentPeriodicTaskService) DeletePeriodicTaskTemplate(ctx context.Context, dto *models.DelEquipmentTypePeriodicTaskDTO) error {
	if dto.ID == uuid.Nil {
		return models.ErrNotValid
	}
	return s.repo.DeletePeriodicTaskTemplate(ctx, dto)
}

// GetPeriodicTaskInstances возвращает экземпляры периодических задач.
func (s *EquipmentPeriodicTaskService) GetPeriodicTaskInstances(ctx context.Context, filter *models.GetEquipmentPeriodicTaskInstancesFilter) ([]*models.EquipmentPeriodicTaskInstance, int, error) {
	return s.repo.GetPeriodicTaskInstances(ctx, filter)
}

// templatePeriodMinDays — нижняя граница длины периода в днях (февраль — 28).
// Нужна как предел для аванса: аванс отсчитывается назад от плановой даты, и
// если он не меньше периода, следующая заявка попадает в окно создания ещё до
// того, как закончился текущий цикл.
func templatePeriodMinDays(dto *models.EquipmentTypePeriodicTaskDTO) int {
	return dto.PeriodYears*365 + dto.PeriodMonths*28 + dto.PeriodDays
}

// normalizePeriodicTemplateDTO проверяет режим расчёта и срок создания заранее.
// Пустой base_mode (старый клиент/старые данные) трактуется как plan. Возвращает
// копию DTO: тело запроса сервис не мутирует.
func normalizePeriodicTemplateDTO(dto *models.EquipmentTypePeriodicTaskDTO) (*models.EquipmentTypePeriodicTaskDTO, error) {
	if !dto.BaseMode.IsValid() || dto.CreateAheadDays < 0 || dto.DueDays < 0 {
		return nil, models.ErrNotValid
	}
	if dto.PeriodYears < 0 || dto.PeriodMonths < 0 || dto.PeriodDays < 0 {
		return nil, models.ErrNotValid
	}
	normalized := *dto
	if normalized.BaseMode == "" {
		normalized.BaseMode = models.PeriodicBasePlan
	}
	// Аванс обязан быть меньше периода. Иначе pending создаётся после claim'а
	// текущей заявки и сразу попадает в окно создания — цепочка плодила бы
	// заявку на каждом тике планировщика.
	if minDays := templatePeriodMinDays(&normalized); minDays > 0 && normalized.CreateAheadDays >= minDays {
		return nil, models.ErrNotValid
	}
	return &normalized, nil
}

// hasPeriod сообщает, что период задан хотя бы одним ненулевым компонентом
// (годы/месяцы/дни): все нули — невалидный шаблон.
func hasPeriod(years, months, days int) bool {
	return years > 0 || months > 0 || days > 0
}
