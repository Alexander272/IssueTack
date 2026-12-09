package services

import (
	"github.com/Alexander272/IssueTrack/backend/internal/services/scheduler"
)

// Алиасы домена планировщика. Реализация вынесена в services/scheduler,
// корневой пакет хранит совместимые имена для композиционного корня и
// интеграционного wiring-теста. Убираются на шаге очистки.
type (
	SchedulerService = scheduler.SchedulerService
	SchedulerDeps    = scheduler.SchedulerDeps
	Scheduler        = scheduler.Scheduler
)

func NewSchedulerService(deps *SchedulerDeps) *SchedulerService {
	return scheduler.NewSchedulerService(deps)
}
