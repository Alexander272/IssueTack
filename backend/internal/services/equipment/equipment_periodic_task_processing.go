package equipment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

// ProcessPendingTasks обрабатывает pending-задачи: создаёт заявки и планирует
// следующие. Ошибки одного экземпляра не останавливают обработку остальных.
func (s *EquipmentPeriodicTaskService) ProcessPendingTasks(ctx context.Context) error {
	now := time.Now().UTC()

	// Проверяем рабочее время.
	if s.workingHours != nil && !s.workingHours.Allows(now) {
		return nil
	}

	pending, err := s.repo.GetPendingPeriodicTasks(ctx, now, 100)
	if err != nil {
		return fmt.Errorf("failed to get pending tasks: %w", err)
	}

	for _, instance := range pending {
		if err := s.processSingleTask(ctx, instance); err != nil {
			error_bot.BestEffort("failed to process equipment periodic task", err, map[string]string{
				"instance_id":  instance.ID.String(),
				"equipment_id": instance.EquipmentID.String(),
			})
		}
	}

	return nil
}

// processSingleTask обрабатывает одну pending-задачу: claim → создание заявки →
// планирование следующего запуска. При сбое заявки claim откатывается, задача
// повторится на следующем тике.
func (s *EquipmentPeriodicTaskService) processSingleTask(ctx context.Context, instance *models.EquipmentPeriodicTaskInstance) error {
	if instance.Status != models.TaskInstancePending {
		return nil
	}

	template, err := s.repo.GetPeriodicTaskTemplateByID(ctx, nil, instance.TemplateID, instance.RealmID)
	if err != nil {
		return fmt.Errorf("failed to get template: %w", err)
	}
	if !template.Enabled {
		// Шаблон выключен: тик не должен стартить задачи.
		return nil
	}

	eq, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: instance.EquipmentID, RealmID: instance.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get equipment: %w", err)
	}

	nextAt := instance.ScheduledAt.AddDate(template.PeriodYears, template.PeriodMonths, template.PeriodDays)

	// Claim-first: атомарный перевод pending → created. Дедупликация конкуррирующих
	// тиков — через RowsAffected claim'а.
	claimed, err := s.repo.ClaimPeriodicTaskInstance(ctx, nil, instance.ID, instance.RealmID)
	if err != nil {
		return fmt.Errorf("failed to claim periodic task instance: %w", err)
	}
	if !claimed {
		// Уже обработан (конкурентный тик): пропускаем.
		return nil
	}

	ticketDTO, err := s.buildTicket(ctx, template, eq, instance.ScheduledAt)
	if err != nil {
		if revertErr := s.repo.RevertPeriodicTaskClaim(ctx, nil, instance.ID, instance.RealmID, instance.ScheduledAt, instance.LastAssignmentID); revertErr != nil {
			return fmt.Errorf("%w (revert failed: %v)", err, revertErr)
		}
		return err
	}

	if err := s.createTicket(ctx, ticketDTO); err != nil {
		if revertErr := s.repo.RevertPeriodicTaskClaim(ctx, nil, instance.ID, instance.RealmID, instance.ScheduledAt, instance.LastAssignmentID); revertErr != nil {
			return fmt.Errorf("failed to create ticket: %w (revert failed: %v)", err, revertErr)
		}
		return fmt.Errorf("failed to create ticket: %w", err)
	}
	if ticketDTO.ID == nil {
		if revertErr := s.repo.RevertPeriodicTaskClaim(ctx, nil, instance.ID, instance.RealmID, instance.ScheduledAt, instance.LastAssignmentID); revertErr != nil {
			return fmt.Errorf("ticket ID is nil after creation (revert failed: %v)", revertErr)
		}
		return fmt.Errorf("ticket ID is nil after creation")
	}

	// Заявка создана: привязываем её к экземпляру. Следующий запуск планируется
	// сразу только в режиме plan (якорь — расписание, а не now: интервалы
	// месяцев/лет не должны дрейфовать от момента обработки). В режиме completion
	// следующий pending создаст OnTicketCompleted по дате выполнения заявки.
	planNext := template.BaseMode != models.PeriodicBaseCompletion
	var nextScheduled *time.Time
	if planNext {
		nextScheduled = &nextAt
	}
	if err := s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		if err := s.repo.SetPeriodicTaskInstanceTicket(ctx, tx, instance, *ticketDTO.ID, nextScheduled); err != nil {
			return err
		}
		if !planNext {
			return nil
		}
		nextInstance := &models.EquipmentPeriodicTaskInstance{
			ID:               uuid.New(),
			RealmID:          instance.RealmID,
			TemplateID:       instance.TemplateID,
			EquipmentID:      instance.EquipmentID,
			Status:           models.TaskInstancePending,
			ScheduledAt:      nextAt,
			LastAssignmentID: instance.LastAssignmentID,
			CreatedBy:        template.CreatedBy,
			// Преемник наследует origin цепочки (отмена при снятии — только install).
			StartSource: instance.StartSource.Normalized(),
		}
		_, err := s.repo.CreatePeriodicTaskInstance(ctx, tx, nextInstance)
		return err
	}); err != nil {
		return fmt.Errorf("failed to schedule next periodic task: %w", err)
	}

	return nil
}

// createTicket создаёт заявку по шаблону. Срок (dueDate) — необязательный реквизит:
// если автор шаблона не вправе его ставить, заявка создаётся без срока, а не
// роняет всю цепочку (TicketService проверяет срок до записи в БД, поэтому
// повторный вызов без dueDate безопасен).
func (s *EquipmentPeriodicTaskService) createTicket(ctx context.Context, dto *models.TicketDTO) error {
	err := s.tickets.Create(ctx, dto)
	if err == nil || dto.DueDate == nil || !errors.Is(err, models.ErrPermissionDenied) {
		return err
	}

	logger.Warn("periodic task ticket due date denied, creating without due date",
		logger.StringAttr("template_title", dto.Title),
		logger.ErrAttr(err),
	)
	dto.DueDate = nil
	return s.tickets.Create(ctx, dto)
}

// buildTicket собирает TicketDTO для заявки, порождаемой шаблоном. Создателем
// (и, соответственно, заказчиком/исполнителем по правилам TicketService) становится
// автор шаблона: recurring-задача живёт в его правах. Группа — из категории.
// scheduledAt — плановая дата запуска: в этот момент задача считается наступившей,
// а при create_ahead_days > 0 заявка создаётся раньше (выборка pending), и
// scheduledAt становится её сроком выполнения (due_date).
func (s *EquipmentPeriodicTaskService) buildTicket(ctx context.Context, template *models.EquipmentTypePeriodicTask, eq *models.Equipment, scheduledAt time.Time) (*models.TicketDTO, error) {
	authorID := uuid.Nil
	if template.CreatedBy != nil {
		authorID = *template.CreatedBy
	}
	if authorID == uuid.Nil {
		return nil, fmt.Errorf("periodic task template %s has no author", template.ID)
	}

	category, err := s.categories.GetByID(ctx, &models.GetCategoryByIdDTO{ID: template.CategoryID, RealmID: template.RealmID})
	if err != nil {
		return nil, fmt.Errorf("failed to get category: %w", err)
	}
	if category.GroupID == uuid.Nil {
		return nil, fmt.Errorf("periodic task category %s has no group", template.CategoryID)
	}

	// Площадка берётся из оборудования: единица может перемещаться между площадками,
	// и заявка должна идти на ту, где оборудование находится сейчас. Площадка из шаблона
	// — fallback, если у единицы она не указана.
	var siteID uuid.UUID
	if eq.SiteID != nil && *eq.SiteID != uuid.Nil {
		siteID = *eq.SiteID
	} else if template.SiteID != nil {
		siteID = *template.SiteID
	}

	authorName := s.authorName(ctx, authorID)
	ticketDTO := &models.TicketDTO{
		Actor: &models.Actor{
			ID:   authorID,
			Name: authorName,
		},
		RealmID:     &template.RealmID,
		Title:       template.Title,
		Description: fmt.Sprintf("%s\n\nОборудование: %s (инв. № %s)", template.Description, eq.Name, inventoryLabel(eq)),
		Status:      models.StatusOpen,
		Priority:    models.Priority(template.Priority),
		CategoryID:  template.CategoryID,
		GroupID:     &category.GroupID,
		// Заказчик и создатель — автор шаблона: заявка «для него», и права на создание
		// (которые у автора шаблона должны быть) проверяет TicketService.
		OwnerID:     &authorID,
		CreatorID:   authorID,
		SiteID:      siteID,
		EquipmentID: &eq.ID,
	}
	// Срок выполнения. «Создавать заранее» (аванс > 0) срок не перекрывается:
	// сроком является плановая дата, как раньше. Исключение — тумблер
	// SumAheadAndDue: срок = плановая дата + DueDays, то есть окно от создания
	// заявки равно аванс + срок. Без аванса DueDays — срок в днях от создания;
	// при DueDays=0 срок не задаём, и TicketService подставит дефолт категории.
	if template.CreateAheadDays > 0 {
		due := scheduledAt
		if template.SumAheadAndDue && template.DueDays > 0 {
			due = due.AddDate(0, 0, template.DueDays)
		}
		ticketDTO.DueDate = &due
	} else if template.DueDays > 0 {
		due := time.Now().UTC().AddDate(0, 0, template.DueDays)
		ticketDTO.DueDate = &due
	}
	return ticketDTO, nil
}

// authorName собирает человекочитаемое имя автора по ID (best-effort: без пользователя
// остаётся пустая строка, права всё равно резолвятся по ID).
func (s *EquipmentPeriodicTaskService) authorName(ctx context.Context, userID uuid.UUID) string {
	if s.users == nil {
		return ""
	}
	user, err := s.users.GetByID(ctx, userID)
	if err != nil || user == nil {
		return ""
	}
	name := models.PersonName(user.LastName, user.FirstName)
	if user.Username != "" {
		if name == "" {
			return user.Username
		}
		name = fmt.Sprintf("%s (%s)", name, user.Username)
	}
	return name
}

// inventoryLabel собирает человекочитаемый номер единицы для описания заявки.
func inventoryLabel(eq *models.Equipment) string {
	if eq.InventoryNumber == nil || *eq.InventoryNumber == "" {
		return "не указан"
	}
	return *eq.InventoryNumber
}
