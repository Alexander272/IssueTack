package tickets

import (
	"context"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
)

// Update обновляет поля тикета с учётом прав доступа и правил переходов по статусам.
// Пользователь с work-доступом может менять только статус; «чистый» владелец —
// только допустимые переходы из трёх (отменить, принять решение, вернуть в работу);
// статус closed можно поставить только из resolved. Тело — updateTicket в переданной
// транзакции; уведомления подписчиков отправляет после коммита.
func (s *TicketService) Update(ctx context.Context, dto *models.TicketDTO) error {
	var changes []*models.FieldChange
	err := s.tx.WithinTransaction(ctx, func(newTx repository.Tx) error {
		var txErr error
		changes, txErr = s.updateTicket(ctx, newTx, dto, nil)
		return txErr
	})
	if err != nil {
		return err
	}

	// Завершение заявки, порожденной периодической задачей, может планировать
	// следующий запуск (base_mode = completion). Ошибка хука не откатывает уже
	// сохранённую заявку: это фоновая цепочка, а не часть транзакции статуса.
	if s.periodicHook != nil && dto.ID != nil && dto.HasField("status") && dto.Status.IsInactive() {
		if hookErr := s.periodicHook.OnTicketCompleted(ctx, *dto.ID, time.Now().UTC()); hookErr != nil {
			logger.Warn("failed to schedule next periodic task after ticket completion",
				logger.StringAttr("ticket_id", dto.ID.String()),
				logger.ErrAttr(hookErr),
			)
		}
	}

	s.notifyTicketUpdated(ctx, dto, changes)
	return nil
}

// ticketUpdateOptions — необязательные уточнения updateTicket. Сейчас это только
// подмена тега в снапшоте журнала: уведомления и Mattermost получают исходные
// изменения DTO, а история может назвать изменение точнее.
type ticketUpdateOptions struct {
	logTagAlias map[models.ActivityType]models.ActivityType
}
