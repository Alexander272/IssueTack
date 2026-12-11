package postgres

import (
	"context"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// EquipmentPeriodicTasks — шаблоны и экземпляры периодических задач.
type EquipmentPeriodicTasks interface {
	GetPeriodicTaskTemplates(ctx context.Context, realmID uuid.UUID, equipmentTypeID *uuid.UUID) ([]*models.EquipmentTypePeriodicTask, error)
	// GetEnabledInstallPeriodicTaskTemplates возвращает включённые шаблоны
	// с автостартом от установки по всем реалмам — вход reconcile-джобы.
	GetEnabledInstallPeriodicTaskTemplates(ctx context.Context) ([]*models.EquipmentTypePeriodicTask, error)
	GetPeriodicTaskTemplateByID(ctx context.Context, tx Tx, id uuid.UUID, realmID uuid.UUID) (*models.EquipmentTypePeriodicTask, error)
	CreatePeriodicTaskTemplate(ctx context.Context, tx Tx, dto *models.EquipmentTypePeriodicTaskDTO) (*models.EquipmentTypePeriodicTask, error)
	UpdatePeriodicTaskTemplate(ctx context.Context, tx Tx, dto *models.EquipmentTypePeriodicTaskDTO) (*models.EquipmentTypePeriodicTask, error)
	DeletePeriodicTaskTemplate(ctx context.Context, dto *models.DelEquipmentTypePeriodicTaskDTO) error

	GetPeriodicTaskInstances(ctx context.Context, filter *models.GetEquipmentPeriodicTaskInstancesFilter) ([]*models.EquipmentPeriodicTaskInstance, int, error)
	// GetPendingPeriodicTasks возвращает задачи со статусом pending, по включённым
	// шаблонам (шаблон должен быть enabled). Экземпляр готов к запуску за
	// create_ahead_days до плановой даты (scheduled_at), то есть заявку можно
	// создать заранее.
	GetPendingPeriodicTasks(ctx context.Context, now time.Time, limit int) ([]*models.EquipmentPeriodicTaskInstance, error)
	// CreatePeriodicTaskInstance вставляет экземпляр; false — pending на эту
	// пару уже существует (частичный уникальный индекс, DO NOTHING).
	CreatePeriodicTaskInstance(ctx context.Context, tx Tx, instance *models.EquipmentPeriodicTaskInstance) (bool, error)
	// CancelPendingPeriodicTaskInstances отменяет pending install-цепочек
	// единицы с причиной (см. models.PeriodicCancelReason).
	CancelPendingPeriodicTaskInstances(ctx context.Context, realmID, equipmentID uuid.UUID, reason models.PeriodicCancelReason) error
	// HasManualCancelAfter — была ли ручная отмена цепочки не раньше after.
	HasManualCancelAfter(ctx context.Context, templateID, equipmentID, realmID uuid.UUID, after time.Time) (bool, error)
	// CancelStaleInstallPeriodicTasks одним UPDATE отменяет install-pending
	// единиц, которые больше не установлены (симметричный проход reconcile).
	CancelStaleInstallPeriodicTasks(ctx context.Context) (int64, error)
	UpdatePeriodicTaskInstance(ctx context.Context, tx Tx, instance *models.EquipmentPeriodicTaskInstance) error
	// ClaimPeriodicTaskInstance атомарно переводит pending-экземпляр в created
	// (claim сбрасывает ticket_id/created_at/next_scheduled_at — они проставляются
	// после фактического создания заявки; при сбое заявки claim откатывается).
	ClaimPeriodicTaskInstance(ctx context.Context, tx Tx, id uuid.UUID, realmID uuid.UUID) (bool, error)
	// RevertPeriodicTaskClaim возвращает экзаемпляр из created обратно в pending
	// (раскрывает claim после сбоя создания заявки): расписание и последняя выдача
	// восстанавливаются из снимка, взятого до claim.
	RevertPeriodicTaskClaim(ctx context.Context, tx Tx, id uuid.UUID, realmID uuid.UUID, scheduledAt time.Time, lastAssignmentID *uuid.UUID) error
	// SetPeriodicTaskInstanceTicket привязывает созданную заявку к экземпляру
	// и проставляет next_scheduled_at (расписание следующего запуска). nil —
	// следующий запуск будет рассчитан по завершении заявки (base_mode = completion).
	SetPeriodicTaskInstanceTicket(ctx context.Context, tx Tx, instance *models.EquipmentPeriodicTaskInstance, ticketID uuid.UUID, nextScheduledAt *time.Time) error
	// GetPeriodicTaskInstanceByTicketID ищет экземпляр, породивший заявку:
	// по нему хук завершения решает, нужно ли планировать следующий запуск.
	GetPeriodicTaskInstanceByTicketID(ctx context.Context, ticketID uuid.UUID) (*models.EquipmentPeriodicTaskInstance, error)
	// SetPeriodicTaskInstanceNextScheduledAt проставляет next_scheduled_at, если
	// он ещё не задан (идемпотентное завершение цепочки). true — значение записано
	// впервые, false — завершение уже обработано.
	SetPeriodicTaskInstanceNextScheduledAt(ctx context.Context, tx Tx, id uuid.UUID, realmID uuid.UUID, nextAt time.Time) (bool, error)
	// ReschedulePendingInstance переписывает расписание pending-экземпляра
	// (ручной запуск с shift=true).
	ReschedulePendingInstance(ctx context.Context, tx Tx, instance *models.EquipmentPeriodicTaskInstance, scheduledAt time.Time) error
	// HasPeriodicTaskInstances сообщает, есть ли уже экземпляры (не отменённые)
	// для пары «шаблон — единица»: автостарт при первой выдаче должен сработать
	// только если цепочка ещё не заводилась.
	HasPeriodicTaskInstances(ctx context.Context, templateID, equipmentID, realmID uuid.UUID) (bool, error)
	// GetPendingPeriodicTaskInstance возвращает единственный pending-экземпляр
	// пары «шаблон — единица».
	GetPendingPeriodicTaskInstance(ctx context.Context, templateID, equipmentID, realmID uuid.UUID) (*models.EquipmentPeriodicTaskInstance, error)
}
