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
	StartPeriodicTasksForInstallation(ctx context.Context, equipmentID, realmID uuid.UUID, installedAt time.Time) error
	CancelPeriodicTasksOnRemoval(ctx context.Context, equipmentID, realmID uuid.UUID, force bool) error
	ReconcileInstalledPeriodicStarts(ctx context.Context) error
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

// PeriodicTaskStarter — подключается из EquipmentService после коммита
// выдачи/установки/снятия: у типа с autoStartOnFirstAssign при первой выдаче
// единицы должна создаваться первая pending-задача (старт = дата выдачи +
// период), у типа с autoStartOnInstall — после установки (старт = дата
// установки + период), а при снятии установки install-цепочка отменяется.
type PeriodicTaskStarter interface {
	StartPeriodicTasksForAssignment(ctx context.Context, equipmentID, realmID uuid.UUID, assignedAt time.Time) error
	StartPeriodicTasksForInstallation(ctx context.Context, equipmentID, realmID uuid.UUID, installedAt time.Time) error
	CancelPeriodicTasksOnRemoval(ctx context.Context, equipmentID, realmID uuid.UUID, force bool) error
}

var _ PeriodicTaskStarter = (*EquipmentPeriodicTaskService)(nil)

func (s *EquipmentPeriodicTaskService) Tickets() TicketCreator               { return s.tickets }
func (s *EquipmentPeriodicTaskService) WorkingHours() *calendar.WorkingHours { return s.workingHours }

// StartPeriodicTasksForAssignment заводит первую pending-задачу для выданной
// единицы: включённые шаблоны типа с autoStartOnFirstAssign, у которых для пары
// «шаблон — единица» ещё нет экземпляров. Старт планируется от даты выдачи
// (assignedAt) + период; у единиц без выдачи (нет присвоения) старт не планируется.
//
// Цепочка одна на пару «шаблон — единица», и её origin определяется тем, что
// случилось первым: если раньше был старт от установки, guard ниже видит её
// экземпляры и пропускает assign-старт (origin остаётся install); наоборот,
// после отмены install-pending, не успевшей создать заявку, guard
// (status <> 'cancelled') assign-старт пропускает дальше — цепочка
// стартовавшая от выдачи при снятии не отменяется (см. CancelPeriodicTasksOnRemoval).
func (s *EquipmentPeriodicTaskService) StartPeriodicTasksForAssignment(ctx context.Context, equipmentID, realmID uuid.UUID, assignedAt time.Time) error {
	return s.startPeriodicTasks(ctx, equipmentID, realmID, assignedAt, models.PeriodicStartAssign)
}

// StartPeriodicTasksForInstallation заводит первую pending-задачу для
// установленной единицы: включённые шаблоны типа с autoStartOnInstall.
// Старт планируется от даты установки (installedAt — бизнес-дата операции,
// у физического состава и комплектов это момент операции, при бэкдейте —
// заданная дата) + период. Идемпотентен через частичный уникальный индекс:
// повторный вызов при живом pending просто не создаёт второй.
func (s *EquipmentPeriodicTaskService) StartPeriodicTasksForInstallation(ctx context.Context, equipmentID, realmID uuid.UUID, installedAt time.Time) error {
	return s.startPeriodicTasks(ctx, equipmentID, realmID, installedAt, models.PeriodicStartInstall)
}

// startPeriodicTasks — общий старт цепочки от события source в момент at.
// Различие источников: assign отсекает уже заведённые цепочки guard'ом
// HasPeriodicTaskInstances (первый старт вообще), install опирается на
// уникальный индекс pending — после отмены при снятии повторная установка
// обязана завести цепочку заново, даже если история уже есть.
func (s *EquipmentPeriodicTaskService) startPeriodicTasks(ctx context.Context, equipmentID, realmID uuid.UUID, at time.Time, source models.PeriodicStartSource) error {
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
	if eq.QuantityTracked || eq.Status == models.EquipmentStatusWrittenOff {
		return nil
	}

	templates, err := s.repo.GetPeriodicTaskTemplates(ctx, realmID, eq.TypeID)
	if err != nil {
		return fmt.Errorf("failed to get periodic task templates: %w", err)
	}

	for _, template := range templates {
		triggered := (source == models.PeriodicStartAssign && template.AutoStartOnFirstAssign) ||
			(source == models.PeriodicStartInstall && template.AutoStartOnInstall)
		if !template.Enabled || !triggered || template.CreatedBy == nil {
			continue
		}
		if source == models.PeriodicStartAssign {
			started, err := s.repo.HasPeriodicTaskInstances(ctx, template.ID, equipmentID, realmID)
			if err != nil {
				return fmt.Errorf("failed to check periodic task instances: %w", err)
			}
			if started {
				continue
			}
		}

		assignment, err := s.repo.GetLastAssignmentForEquipment(ctx, equipmentID)
		if err != nil {
			return fmt.Errorf("failed to get last assignment: %w", err)
		}
		startAt := at
		if source == models.PeriodicStartAssign && assignment != nil && !assignment.AssignedAt.IsZero() {
			// Для выдачи якорь — фактическая строка выдачи (форма могла
			// прислать момент с точностью до минуты; строка — истина).
			// Для установки якорь — дата самой операции, последняя выдача
			// (например, у компонента её нет вовсе) расписание не двигает.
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
			StartSource:      source,
		}
		if _, err := s.repo.CreatePeriodicTaskInstance(ctx, nil, instance); err != nil {
			return fmt.Errorf("failed to create initial periodic task instance: %w", err)
		}
	}
	return nil
}

// CancelPeriodicTasksOnRemoval отменяет pending install-цепочек единицы при
// снятии установки. Вызывать строго после коммита операции снятия: предикат
// IsInstalled обязан видеть уже новое состояние, а не до-транзакционное.
// Отмена только по install-origin (репозиторий): цепочки от выдачи и ручные
// снятие не трогает. force=true — для переноса между хостами: там снятие и
// новая установка идут подряд, и предикат («всё ещё установлена» новому
// хосту) отмену намеренно пропускать не должен.
func (s *EquipmentPeriodicTaskService) CancelPeriodicTasksOnRemoval(ctx context.Context, equipmentID, realmID uuid.UUID, force bool) error {
	if s.repo == nil {
		return nil
	}
	if !force {
		installed, err := s.repo.IsInstalled(ctx, equipmentID)
		if err != nil {
			return fmt.Errorf("failed to check equipment installed: %w", err)
		}
		if installed {
			return nil
		}
	}
	if err := s.repo.CancelPendingPeriodicTaskInstances(ctx, realmID, equipmentID, models.PeriodicCancelRemoval); err != nil {
		return fmt.Errorf("failed to cancel periodic tasks on removal: %w", err)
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
	// Install-цепочка живёт, пока единица установлена: pending мог быть
	// отменён снятием, но завершение уже созданной заявки не должно
	// воскрешать цепочку в обход этой отмены.
	if instance.StartSource.Normalized() == models.PeriodicStartInstall {
		installed, err := s.repo.IsInstalled(ctx, instance.EquipmentID)
		if err != nil {
			return fmt.Errorf("failed to check equipment installed: %w", err)
		}
		if !installed {
			return nil
		}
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
			// Преемник наследует origin цепочки: иначе completion-шаг
			// install-цепочки перестал бы распознаваться отменой при снятии.
			StartSource: instance.StartSource.Normalized(),
		}
		if _, err := s.repo.CreatePeriodicTaskInstance(ctx, tx, nextInstance); err != nil {
			return fmt.Errorf("failed to create next periodic task instance: %w", err)
		}
		return nil
	})
}
