package equipment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/services/catalog"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/calendar"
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
