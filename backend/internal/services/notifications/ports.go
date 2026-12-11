package notifications

import (
	"context"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// Groups — минимальный порт чтения групп, нужный уведомлениям: менеджер группы
// для авто-подписки на создаваемую заявку и проверка членства пользователя в
// группах реалма для порогов «скоро срок». Полный интерфейс групп сервису не
// нужен — уведомления не управляют группами.
type Groups interface {
	GetByID(ctx context.Context, req *models.GetGroupDTO) (*models.Group, error)
	GetMemberGroups(ctx context.Context, userID uuid.UUID, realmID *uuid.UUID) ([]uuid.UUID, error)
}

// RealmSupervisors — минимальный порт выборки начальников области реалма.
// Нужен только авто-подписке при создании заявки: надзиратели подписываются на
// заявку без прохождения полного доступа.
type RealmSupervisors interface {
	GetRealmSupervisors(ctx context.Context, realmID uuid.UUID) ([]uuid.UUID, error)
}

// RealmSupervisorChecker — проверка «начальник области» через Casbin (единый
// источник: тот же предикат используют capabilities фронта и рассылка бота).
// Списочный GetRealmSupervisors для проверок прав не годится: его SQL ищет
// буквальные category/site:write и не видит wildcard-грант root (*:*).
type RealmSupervisorChecker interface {
	IsRealmSupervisor(ctx context.Context, userID uuid.UUID, realm string) (bool, error)
}

// PriorityReminderRescheduler — перепланирование джобов напоминаний по приоритету
// после сохранения настроек из UI. Реализует планировщик; интерфейс объявлен здесь,
// чтобы notifications не зависел от пакета scheduler (а тот зависит от notifications).
type PriorityReminderRescheduler interface {
	ReschedulePriorityReminder(ctx context.Context, rule *models.PriorityReminderRule) error
	RescheduleOverdueReminder(ctx context.Context, rule *models.OverdueReminderRule) error
}
