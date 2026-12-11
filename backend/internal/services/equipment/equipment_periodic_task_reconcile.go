package equipment

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// createInstallPending заводит первый pending install-цепочки для единицы от
// момента её установки. Общий шаг сидирования при создании шаблона (ещё
// незакоммиченные установленные единицы) и reconcile-джобы. Конфликт
// уникального индекса не ошибка: pending уже существует — работаем дальше.
func (s *EquipmentPeriodicTaskService) createInstallPending(ctx context.Context, tx repository.Tx, template *models.EquipmentTypePeriodicTask, eq *models.Equipment, moment *models.EquipmentInstallationMoment, createdBy *uuid.UUID) error {
	assignment, err := s.repo.GetLastAssignmentForEquipment(ctx, eq.ID)
	if err != nil {
		return fmt.Errorf("failed to get last assignment: %w", err)
	}
	lastAssignmentID := (*uuid.UUID)(nil)
	if assignment != nil {
		lastAssignmentID = &assignment.ID
	}

	instance := &models.EquipmentPeriodicTaskInstance{
		ID:               uuid.New(),
		RealmID:          template.RealmID,
		TemplateID:       template.ID,
		EquipmentID:      eq.ID,
		Status:           models.TaskInstancePending,
		ScheduledAt:      moment.At.AddDate(template.PeriodYears, template.PeriodMonths, template.PeriodDays),
		LastAssignmentID: lastAssignmentID,
		CreatedBy:        createdBy,
		StartSource:      models.PeriodicStartInstall,
	}
	if _, err := s.repo.CreatePeriodicTaskInstance(ctx, tx, instance); err != nil {
		return fmt.Errorf("failed to create install periodic task instance: %w", err)
	}
	return nil
}

// ReconcileInstalledPeriodicStarts — страховочные проходы для потерянных
// пост-коммит хуков install-цепочек: сначала симметричная отмена висящих
// pending, затем доводка потерянных стартов. Хуки старта/снятия best-effort
// (как у выдачи): их сбой не откатывает операцию, но без reconcile старт
// потерялся бы молча, а отменённый — создал заявку на снятую единицу.
//
// Условие восстановления — то же, что у guard'а первого старта: нет ни
// одного экземпляра со статусом <> 'cancelled' (pending, created и любые
// будущие статусы означают живую цепочку). Отменённые записи допустимы,
// кроме одного случая: ручная отмена (cancel_reason='manual') сделанная
// уже после фактической записи установки — её reconcile не воскрешает.
func (s *EquipmentPeriodicTaskService) ReconcileInstalledPeriodicStarts(ctx context.Context) error {
	if s.repo == nil {
		return nil
	}

	if err := s.cancelStaleInstallPeriodicTasks(ctx); err != nil {
		return err
	}

	templates, err := s.repo.GetEnabledInstallPeriodicTaskTemplates(ctx)
	if err != nil {
		return fmt.Errorf("failed to get install periodic task templates: %w", err)
	}

	for _, template := range templates {
		if err := s.reconcileInstallTemplate(ctx, template); err != nil {
			return err
		}
	}
	return nil
}

// cancelStaleInstallPeriodicTasks отменяет (removal) install-pending единиц,
// которые больше не установлены: снятие пост-коммит хуком не дошло (сбой,
// удаление хоста/комплекта мимо Remove/Detach). Один UPDATE в репозитории
// с инвертированным предикатом IsInstalled — построчных запросов на единицу
// здесь нет, перекрёстные оси не страдают (установлена по другой ветке —
// NOT EXISTS не срабатывает).
func (s *EquipmentPeriodicTaskService) cancelStaleInstallPeriodicTasks(ctx context.Context) error {
	if _, err := s.repo.CancelStaleInstallPeriodicTasks(ctx); err != nil {
		return fmt.Errorf("failed to cancel stale install periodic tasks: %w", err)
	}
	return nil
}

func (s *EquipmentPeriodicTaskService) reconcileInstallTemplate(ctx context.Context, template *models.EquipmentTypePeriodicTask) error {
	// Дешёвый SQL-вход: установленные единицы типа без единого живого
	// экземпляра этого шаблона. Остальные проверки — только по кандидатам.
	candidates, err := s.repo.GetInstallReconcileCandidates(ctx, template.RealmID, template.EquipmentTypeID, template.ID)
	if err != nil {
		return fmt.Errorf("failed to get install reconcile candidates: %w", err)
	}

	for _, eq := range candidates {
		moment, err := s.repo.GetInstallationMoment(ctx, eq.ID)
		if err != nil {
			return fmt.Errorf("failed to get installation moment: %w", err)
		}
		if moment == nil {
			// Дата установки достоверно не определяется — не угадываем.
			continue
		}
		// Сравнение с моментом фактической записи операции, а не с
		// бизнес-датой: при бэкдейте бизнес-дата может быть раньше ручной
		// отмены, хотя сама установка записана позже неё.
		suppressed, err := s.repo.HasManualCancelAfter(ctx, template.ID, eq.ID, template.RealmID, moment.RecordedAt)
		if err != nil {
			return fmt.Errorf("failed to check manual periodic task cancel: %w", err)
		}
		if suppressed {
			continue
		}
		if err := s.createInstallPending(ctx, nil, template, eq, moment, template.CreatedBy); err != nil {
			return err
		}
	}
	return nil
}
