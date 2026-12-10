package equipment

import (
	"context"
	"errors"
	"fmt"
	"github.com/Alexander272/IssueTrack/backend/internal/services/catalog"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/calendar"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/google/uuid"
)

// EquipmentPeriodicTaskService — сервис управления периодическими задачами оборудования.
type EquipmentPeriodicTaskService struct {
	repo         repository.Equipment
	tm           txmanager.Manager
	tickets      TicketCreator
	categories   catalog.Categories
	users        users.Users
	workingHours *calendar.WorkingHours
}

// EquipmentPeriodicTaskDeps — зависимости сервиса периодических задач.
type EquipmentPeriodicTaskDeps struct {
	Repo         repository.Equipment
	TxManager    txmanager.Manager
	Tickets      TicketCreator
	Categories   catalog.Categories
	Users        users.Users
	WorkingHours *calendar.WorkingHours
}

// NewEquipmentPeriodicTaskService создаёт сервис периодических задач.
func NewEquipmentPeriodicTaskService(deps *EquipmentPeriodicTaskDeps) *EquipmentPeriodicTaskService {
	return &EquipmentPeriodicTaskService{
		repo:         deps.Repo,
		tm:           deps.TxManager,
		tickets:      deps.Tickets,
		categories:   deps.Categories,
		users:        deps.Users,
		workingHours: deps.WorkingHours,
	}
}

// EquipmentPeriodicTasks — интерфейс сервиса периодических задач оборудования:
// CRUD шаблонов и просмотр экземпляров (HTTP), запуск pending-задач
// (планировщик), старт при выдаче и продолжение цепочки по завершённой заявке.
// Узкие срезы PeriodicTaskStarter / PeriodicTaskCompletionHook ниже остаются
// для внутренних потребителей, интерфейс их не заменяет.
type EquipmentPeriodicTasks interface {
	StartPeriodicTasksForAssignment(ctx context.Context, equipmentID, realmID uuid.UUID, assignedAt time.Time) error
	OnTicketCompleted(ctx context.Context, ticketID uuid.UUID, completedAt time.Time) error
	GetPeriodicTaskTemplates(ctx context.Context, realmID uuid.UUID, equipmentTypeID *uuid.UUID) ([]*models.EquipmentTypePeriodicTask, error)
	GetPeriodicTaskTemplateByID(ctx context.Context, id uuid.UUID, realmID uuid.UUID) (*models.EquipmentTypePeriodicTask, error)
	CreatePeriodicTaskTemplate(ctx context.Context, dto *models.EquipmentTypePeriodicTaskDTO) (*models.EquipmentTypePeriodicTask, error)
	UpdatePeriodicTaskTemplate(ctx context.Context, dto *models.EquipmentTypePeriodicTaskDTO) (*models.EquipmentTypePeriodicTask, error)
	DeletePeriodicTaskTemplate(ctx context.Context, dto *models.DelEquipmentTypePeriodicTaskDTO) error
	GetPeriodicTaskInstances(ctx context.Context, filter *models.GetEquipmentPeriodicTaskInstancesFilter) ([]*models.EquipmentPeriodicTaskInstance, int, error)
	ProcessPendingTasks(ctx context.Context) error
	ManualRunTask(ctx context.Context, dto *models.ManualPeriodicTaskRunDTO, actor *models.Actor) error
}

var _ EquipmentPeriodicTasks = (*EquipmentPeriodicTaskService)(nil)

// PeriodicTaskStarter — подключается из EquipmentService после коммита выдачи:
// у типа с autoStartOnFirstAssign при первой выдаче единицы должна создаваться
// первая pending-задача (старт = дата выдачи + период).
type PeriodicTaskStarter interface {
	StartPeriodicTasksForAssignment(ctx context.Context, equipmentID, realmID uuid.UUID, assignedAt time.Time) error
}

var _ PeriodicTaskStarter = (*EquipmentPeriodicTaskService)(nil)

func (s *EquipmentPeriodicTaskService) Tickets() TicketCreator               { return s.tickets }
func (s *EquipmentPeriodicTaskService) WorkingHours() *calendar.WorkingHours { return s.workingHours }

// StartPeriodicTasksForAssignment заводит первую pending-задачу для выданной
// единицы: включённые шаблоны типа с autoStartOnFirstAssign, у которых для пары
// «шаблон — единица» ещё нет экземпляров. Старт планируется от даты выдачи
// (assignedAt) + период; у единиц без выдачи (нет присвоения) старт не планируется.
func (s *EquipmentPeriodicTaskService) StartPeriodicTasksForAssignment(ctx context.Context, equipmentID, realmID uuid.UUID, assignedAt time.Time) error {
	if s.repo == nil {
		return nil
	}

	eq, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: equipmentID, RealmID: realmID})
	if err != nil {
		return fmt.Errorf("failed to get equipment for periodic tasks: %w", err)
	}
	if eq.TypeID == nil || *eq.TypeID == uuid.Nil {
		// У комплекта нет типа — правил для него не существует.
		return nil
	}

	templates, err := s.repo.GetPeriodicTaskTemplates(ctx, realmID, eq.TypeID)
	if err != nil {
		return fmt.Errorf("failed to get periodic task templates: %w", err)
	}

	for _, template := range templates {
		if !template.Enabled || !template.AutoStartOnFirstAssign || template.CreatedBy == nil {
			continue
		}
		started, err := s.repo.HasPeriodicTaskInstances(ctx, template.ID, equipmentID, realmID)
		if err != nil {
			return fmt.Errorf("failed to check periodic task instances: %w", err)
		}
		if started {
			continue
		}

		assignment, err := s.repo.GetLastAssignmentForEquipment(ctx, equipmentID)
		if err != nil {
			return fmt.Errorf("failed to get last assignment: %w", err)
		}
		startAt := assignedAt
		if assignment != nil && !assignment.AssignedAt.IsZero() {
			startAt = assignment.AssignedAt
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
			ScheduledAt:      startAt.AddDate(template.PeriodYears, template.PeriodMonths, template.PeriodDays),
			LastAssignmentID: lastAssignmentID,
			CreatedBy:        template.CreatedBy,
		}
		if err := s.repo.CreatePeriodicTaskInstance(ctx, nil, instance); err != nil {
			return fmt.Errorf("failed to create initial periodic task instance: %w", err)
		}
	}
	return nil
}

// PeriodicTaskCompletionHook — уведомление сервиса периодических задач о том,
// что порожденная заявка завершена. Нужно режиму base_mode = completion:
// следующий запуск отсчитывается от даты выполнения, а не от планового расписания,
// поэтому следующий pending создаётся не вместе с заявкой, а по её завершении.
type PeriodicTaskCompletionHook interface {
	OnTicketCompleted(ctx context.Context, ticketID uuid.UUID, completedAt time.Time) error
}

var _ PeriodicTaskCompletionHook = (*EquipmentPeriodicTaskService)(nil)

// OnTicketCompleted создаёт следующий pending-экземпляр для заявки, порожденной
// шаблоном с base_mode = completion. Идемпотентен: повторный вызов (resolved →
// closed, повторное сохранение формы) ничего не планирует, потому что
// next_scheduled_at у экземпляра уже проставлен.
func (s *EquipmentPeriodicTaskService) OnTicketCompleted(ctx context.Context, ticketID uuid.UUID, completedAt time.Time) error {
	instance, err := s.repo.GetPeriodicTaskInstanceByTicketID(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("failed to get periodic task instance by ticket: %w", err)
	}
	if instance == nil {
		// Заявка не порождена периодической задачей.
		return nil
	}

	template, err := s.repo.GetPeriodicTaskTemplateByID(ctx, nil, instance.TemplateID, instance.RealmID)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			// Шаблон удалён — цепочке больше не от чего продолжаться.
			return nil
		}
		return fmt.Errorf("failed to get periodic task template: %w", err)
	}
	if template.BaseMode != models.PeriodicBaseCompletion {
		// Режим «от плана»: следующая задача уже создана при открытии текущей.
		return nil
	}
	if !template.Enabled {
		return nil
	}

	nextAt := completedAt.UTC().AddDate(template.PeriodYears, template.PeriodMonths, template.PeriodDays)

	return s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		claimed, err := s.repo.SetPeriodicTaskInstanceNextScheduledAt(ctx, tx, instance.ID, instance.RealmID, nextAt)
		if err != nil {
			return err
		}
		if !claimed {
			// Завершение уже обработано (например, resolved → closed).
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
			CreatedBy:        instance.CreatedBy,
		}
		if err := s.repo.CreatePeriodicTaskInstance(ctx, tx, nextInstance); err != nil {
			return fmt.Errorf("failed to create next periodic task instance: %w", err)
		}
		return nil
	})
}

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
		if err := s.repo.CreatePeriodicTaskInstance(ctx, tx, instance); err != nil {
			return fmt.Errorf("failed to create instance: %w", err)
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
		}
		return s.repo.CreatePeriodicTaskInstance(ctx, tx, nextInstance)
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
	// Создание заранее: заявка появляется за N дней до плановой даты, а сама
	// плановая дата — её срок. При N = 0 срок не проставляется (прежнее
	// поведение: заявка создаётся «в срок», без дедлайна).
	if template.CreateAheadDays > 0 {
		due := scheduledAt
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
		name = fmt.Sprintf("%s (%s)", name, user.Username)
	}
	return name
}

// ManualRunTask запускает периодическую задачу вручную: всегда создаёт заявку
// сейчас. Семантика цепочки:
//   - shift=true — ручной запуск заменяет ближайший плановый: pending считается
//     выполненным сейчас, заявка создаётся сейчас, следующий автоматический
//     старт = now + период;
//   - shift=false — pending остаётся на исходном расписании (при отсутствии pending
//     создаётся новый старт на now + период — цепочка обязана стартовать);
//   - pending нет вообще — создаём старт на now + период и заявку сейчас.
func (s *EquipmentPeriodicTaskService) ManualRunTask(ctx context.Context, dto *models.ManualPeriodicTaskRunDTO, actor *models.Actor) error {
	if actor == nil {
		return models.ErrPermissionDenied
	}

	template, err := s.repo.GetPeriodicTaskTemplateByID(ctx, nil, dto.TemplateID, dto.RealmID)
	if err != nil {
		return fmt.Errorf("failed to get template: %w", err)
	}
	if !template.Enabled {
		return models.ErrNotValid
	}

	eq, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: dto.EquipmentID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get equipment: %w", err)
	}

	now := time.Now().UTC()

	pending, err := s.repo.GetPendingPeriodicTaskInstance(ctx, dto.TemplateID, dto.EquipmentID, dto.RealmID)
	if err != nil {
		return fmt.Errorf("failed to get pending periodic task: %w", err)
	}

	shiftNext := dto.ShiftNext
	pendingFromDB := pending != nil
	if pending == nil {
		// pending нет — первая задача цепочки: старт на now, создаём экземпляр
		// (цепочка обязана стартовать).
		assignment, err := s.repo.GetLastAssignmentForEquipment(ctx, eq.ID)
		if err != nil {
			return fmt.Errorf("failed to get last assignment: %w", err)
		}
		lastAssignmentID := (*uuid.UUID)(nil)
		if assignment != nil {
			lastAssignmentID = &assignment.ID
		}
		pending = &models.EquipmentPeriodicTaskInstance{
			ID:               uuid.New(),
			RealmID:          template.RealmID,
			TemplateID:       template.ID,
			EquipmentID:      eq.ID,
			Status:           models.TaskInstancePending,
			ScheduledAt:      now,
			LastAssignmentID: lastAssignmentID,
			CreatedBy:        &actor.ID,
		}
		if err := s.repo.CreatePeriodicTaskInstance(ctx, nil, pending); err != nil {
			return fmt.Errorf("failed to create periodic task instance: %w", err)
		}
	}

	// Запуск всегда создаёт заявку сейчас: актор — инициатор ручного запуска.
	// Срок считаем как now + аванс — тем же интервалом «заявка появляется за N
	// дней до срока». Срок «now» сделал бы заявку просроченной сразу после
	// создания, а при N = 0 срок по-прежнему не ставится.
	ticketDTO, err := s.buildTicket(ctx, template, eq, now.AddDate(0, 0, template.CreateAheadDays))
	if err != nil {
		return err
	}
	ticketDTO.Actor = actor
	ticketDTO.CreatorID = actor.ID
	ticketDTO.OwnerID = &actor.ID

	if err := s.createTicket(ctx, ticketDTO); err != nil {
		return fmt.Errorf("failed to create ticket: %w", err)
	}
	if ticketDTO.ID == nil {
		return fmt.Errorf("ticket ID is nil after creation")
	}
	ticketID := *ticketDTO.ID

	// Сдвиг: при shift=true ручной запуск заменяет ближайший плановый — экземпляр
	// считается выполненным сейчас (расписание переписывается на now), поэтому
	// следующий автоматический старт = now + период. При shift=false pending
	// остаётся на исходном расписании.
	if shiftNext && pendingFromDB {
		if err := s.repo.ReschedulePendingInstance(ctx, nil, pending, now); err != nil {
			return fmt.Errorf("failed to reschedule pending periodic task: %w", err)
		}
		pending.ScheduledAt = now
	}

	// Заявка создана — привязываем экземпляр. Следующий старт планируется сразу
	// только в режиме plan (якорь — расписание, не now): в режиме completion он
	// будет создан по дате выполнения заявки.
	planNext := template.BaseMode != models.PeriodicBaseCompletion
	created := *pending
	created.Status = models.TaskInstanceCreated
	created.TicketID = &ticketID
	created.CreatedAt = &now
	var nextAt time.Time
	if planNext {
		nextAt = created.ScheduledAt.AddDate(template.PeriodYears, template.PeriodMonths, template.PeriodDays)
		created.NextScheduledAt = &nextAt
	} else {
		created.NextScheduledAt = nil
	}
	if err := s.repo.UpdatePeriodicTaskInstance(ctx, nil, &created); err != nil {
		return fmt.Errorf("failed to update periodic task instance: %w", err)
	}
	if !planNext {
		return nil
	}

	nextInstance := &models.EquipmentPeriodicTaskInstance{
		ID:               uuid.New(),
		RealmID:          template.RealmID,
		TemplateID:       template.ID,
		EquipmentID:      eq.ID,
		Status:           models.TaskInstancePending,
		ScheduledAt:      nextAt,
		LastAssignmentID: created.LastAssignmentID,
		CreatedBy:        created.CreatedBy,
	}
	return s.repo.CreatePeriodicTaskInstance(ctx, nil, nextInstance)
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
	if !dto.BaseMode.IsValid() || dto.CreateAheadDays < 0 {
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

// inventoryLabel собирает человекочитаемый номер единицы для описания заявки.
func inventoryLabel(eq *models.Equipment) string {
	if eq.InventoryNumber == nil || *eq.InventoryNumber == "" {
		return "не указан"
	}
	return *eq.InventoryNumber
}
