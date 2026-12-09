package services

import (
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/audit"
)

// Алиасы домена аудита. Реализация вынесена в services/audit, корневой пакет
// хранит совместимые имена для композиционного корня и HTTP-обработчиков.
// Убираются на шаге очистки.
type (
	AuditLogs = audit.AuditLogs
)

// NewAuditLogService возвращает сервис через интерфейс: конкретный тип в
// доменном пакете не экспортируется (как и у остальных доменных сервисов).
func NewAuditLogService(repo repository.AuditLogs, tm TransactionManager) audit.AuditLogs {
	return audit.NewAuditLogService(repo, tm)
}
