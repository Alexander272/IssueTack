package postgres

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type notificationRepository struct {
	db *pgxpool.Pool
	Transaction
}

func NewNotificationRepo(db *pgxpool.Pool, tr Transaction) *notificationRepository {
	return &notificationRepository{
		db:          db,
		Transaction: tr,
	}
}

type Notifications interface {
	Create(ctx context.Context, tx Tx, dto *models.CreateNotificationDTO) error
	GetUnread(ctx context.Context, userID uuid.UUID) ([]*models.Notification, error)
	MarkRead(ctx context.Context, tx Tx, id uuid.UUID) error
	MarkAllRead(ctx context.Context, tx Tx, userID uuid.UUID) error
	// GetResponsibleByCategory возвращает «ответственного» за категорию — менеджера
	// группы-владельца категории (groups.manager_id, активного), если он назначен.
	GetResponsibleByCategory(ctx context.Context, categoryID uuid.UUID) ([]uuid.UUID, error)
	// GetCategoryEventSubscribers возвращает ID пользователей, у которых мастер-переключатель
	// enabled включён и заданное событие (поле eventField в матрице «категория × событие»)
	// включено для категории categoryID.
	GetCategoryEventSubscribers(ctx context.Context, categoryID uuid.UUID, eventField string) ([]uuid.UUID, error)
	// GetGroupEventSubscribers возвращает ID участников группы groupID, у которых включён
	// мастер-переключатель enabled и заданное событие включено для этой группы.
	GetGroupEventSubscribers(ctx context.Context, groupID uuid.UUID, eventField string) ([]uuid.UUID, error)
	// GetGroupMembersByGroupID возвращает ID всех активных участников группы groupID.
	GetGroupMembersByGroupID(ctx context.Context, groupID uuid.UUID) ([]uuid.UUID, error)
	GetSettings(ctx context.Context, userID uuid.UUID) (*models.NotificationSettings, error)
	SaveSettings(ctx context.Context, tx Tx, userID uuid.UUID, settings json.RawMessage) error
	// GetOverdueTicketIDsByPriority возвращает ID «активных» тикетов с просроченным
	// сроком (due_date < now) заданного приоритета в реалме.
	GetOverdueTicketIDsByPriority(ctx context.Context, realmID uuid.UUID, priority models.Priority, now time.Time) ([]uuid.UUID, error)
	// GetOverdueReminders возвращает сохранённые настройки напоминаний о просрочке
	// реалма (без дефолтов): пустой список — настройки не заданы.
	GetOverdueReminders(ctx context.Context, realmID uuid.UUID) ([]*models.OverdueReminder, error)
	// UpsertOverdueReminder сохраняет настройку просрочки одного приоритета реалма.
	UpsertOverdueReminder(ctx context.Context, tx Tx, reminder *models.OverdueReminder) error
	// ListEffectiveOverdueReminders возвращает эффективные правила просрочки всех
	// активных реалмов: сохранённые строки либо дефолты (лестница по приоритетам).
	ListEffectiveOverdueReminders(ctx context.Context, defaults models.OverdueReminderDefaults) ([]*models.OverdueReminderRule, error)
	// GetActiveByPriority возвращает ID активных непросроченных тикетов заданного
	// приоритета в реалме; before > 0 ограничивает по сроку только заявки с due_date,
	// заявки без срока попадают в выборку всегда.
	GetActiveByPriority(ctx context.Context, realmID uuid.UUID, priority models.Priority, before time.Duration) ([]uuid.UUID, error)
	// GetPriorityReminders возвращает сохранённые настройки напоминаний по приоритету
	// реалма (без дефолтов конфига): пустой список — настройки не заданы.
	GetPriorityReminders(ctx context.Context, realmID uuid.UUID) ([]*models.PriorityReminder, error)
	// UpsertPriorityReminder сохраняет настройку одного приоритета реалма.
	UpsertPriorityReminder(ctx context.Context, tx Tx, reminder *models.PriorityReminder) error
	// ListEffectivePriorityReminders возвращает эффективные правила напоминаний всех
	// активных реалмов: сохранённые строки либо дефолты конфига (минуты и заголовки
	// передаются параметрами), по строке на пару (реалм, приоритет).
	ListEffectivePriorityReminders(ctx context.Context, defaults models.PriorityReminderDefaults) ([]*models.PriorityReminderRule, error)
	// GetUpcomingDeadlineTicketIDs возвращает ID «активных» тикетов с будущим сроком (due_date > now)
	// и исполнителем — кандидатов на напоминание «скоро срок».
	GetUpcomingDeadlineTicketIDs(ctx context.Context, now time.Time) ([]uuid.UUID, error)
	// HasNotification возвращает true, если у пользователя уже есть уведомление заданного типа
	// по конкретному тикету (по полю data.ticket_id) — используется для дедупликации просрочки.
	HasNotification(ctx context.Context, userID, ticketID uuid.UUID, notifType string) (bool, error)
	// LatestNotificationAt возвращает момент последнего уведомления заданного типа
	// по тикету (MAX created_at по журналу), nil — уведомлений ещё не было.
	// Фаза просрочки выводится из него и текущего срока тикета в сервисе.
	LatestNotificationAt(ctx context.Context, ticketID uuid.UUID, notifType string) (*time.Time, error)
	// HasFutureDueDateChange возвращает true, если после момента after срок тикета
	// меняли на будущее значение (new_value > момента изменения): тикет успел
	// перестать быть просроченным — цикл просрочки начался заново.
	HasFutureDueDateChange(ctx context.Context, ticketID uuid.UUID, after time.Time) (bool, error)
	// ReleaseReminderSlot удаляет строку дедупа (ticket_id, event) — откат слота,
	// занятого до проверки opt-in, когда отправка не состоится.
	ReleaseReminderSlot(ctx context.Context, ticketID uuid.UUID, event string) error
	// HasDeadlineReminder возвращает true, если исполнителю уже создано напоминание «скоро срок»
	// по тикету на порог remindBeforeMinutes (дедупликация по data.remind_before).
	HasDeadlineReminder(ctx context.Context, userID, ticketID uuid.UUID, remindBeforeMinutes int) (bool, error)
	// CanSendReminder атомарно проверяет и фиксирует факт периодического напоминания
	// (ticket_id, event): true — если ранее не отправляли или отправляли раньше now-minInterval.
	CanSendReminder(ctx context.Context, ticketID uuid.UUID, event string, minInterval time.Duration) (bool, error)
}

func (r *notificationRepository) Create(ctx context.Context, tx Tx, dto *models.CreateNotificationDTO) error {
	query := fmt.Sprintf(`INSERT INTO %s (id, user_id, type, title, body, data) VALUES ($1, $2, $3, $4, $5, $6)`, Tables.Notifications)
	id := uuid.New()

	_, err := r.getExec(tx).Exec(ctx, query, id, dto.UserID, dto.Type, dto.Title, dto.Body, dto.Data)
	if err != nil {
		return MapError(fmt.Errorf("failed to create notification: %w", err))
	}
	return nil
}

func (r *notificationRepository) GetUnread(ctx context.Context, userID uuid.UUID) ([]*models.Notification, error) {
	query := fmt.Sprintf(`SELECT id, user_id, type, title, body, data, is_read, created_at FROM %s WHERE user_id = $1 AND is_read = FALSE ORDER BY created_at DESC`, Tables.Notifications)

	data := []*models.Notification{}
	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get unread notifications: %w", err))
	}
	defer rows.Close()

	for rows.Next() {
		item := &models.Notification{}
		if err := rows.Scan(&item.ID, &item.UserID, &item.Type, &item.Title, &item.Body, &item.Data, &item.IsRead, &item.CreatedAt); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}

	return data, nil
}

func (r *notificationRepository) MarkRead(ctx context.Context, tx Tx, id uuid.UUID) error {
	query := fmt.Sprintf(`UPDATE %s SET is_read = TRUE WHERE id = $1`, Tables.Notifications)
	_, err := r.getExec(tx).Exec(ctx, query, id)
	if err != nil {
		return MapError(fmt.Errorf("failed to mark notification as read: %w", err))
	}
	return nil
}

func (r *notificationRepository) MarkAllRead(ctx context.Context, tx Tx, userID uuid.UUID) error {
	query := fmt.Sprintf(`UPDATE %s SET is_read = TRUE WHERE user_id = $1 AND is_read = FALSE`, Tables.Notifications)
	_, err := r.getExec(tx).Exec(ctx, query, userID)
	if err != nil {
		return MapError(fmt.Errorf("failed to mark all notifications as read: %w", err))
	}
	return nil
}

// GetResponsibleByCategory возвращает «ответственного» за категорию — менеджера
// группы-владельца категории (groups.manager_id), если он назначен и активен.
// Узкий круг (в отличие от всех участников группы) сужает получателей уведомлений
// о заявках категории до одного ключевого человека.
func (r *notificationRepository) GetResponsibleByCategory(ctx context.Context, categoryID uuid.UUID) ([]uuid.UUID, error) {
	query := fmt.Sprintf(`
		SELECT g.manager_id AS user_id
		FROM %s c
		JOIN %s g ON g.id = c.group_id
		JOIN %s u ON u.id = g.manager_id AND u.is_active = true
		WHERE c.id = $1
	`, Tables.Categories, Tables.Groups, Tables.Users)

	rows, err := r.db.Query(ctx, query, categoryID)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get responsible by category: %w", err))
	}
	defer rows.Close()

	var data []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, id)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}

	return data, nil
}

func (r *notificationRepository) GetGroupMembersByGroupID(ctx context.Context, groupID uuid.UUID) ([]uuid.UUID, error) {
	query := fmt.Sprintf(`
		SELECT gm.user_id
		FROM %s gm
		JOIN %s u ON u.id = gm.user_id
		WHERE gm.group_id::text = $1 AND u.is_active = true`, Tables.GroupMembers, Tables.Users)

	rows, err := r.db.Query(ctx, query, groupID.String())
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get group members: %w", err))
	}
	defer rows.Close()

	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, MapError(fmt.Errorf("failed to scan group member: %w", err))
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("failed to iterate group members: %w", err))
	}
	return ids, nil
}

func (r *notificationRepository) GetCategoryEventSubscribers(ctx context.Context, categoryID uuid.UUID, eventField string) ([]uuid.UUID, error) {
	query := fmt.Sprintf(`
		SELECT user_id
		FROM %s
		WHERE settings->>'enabled' = 'true'
			AND EXISTS (
				SELECT 1 FROM jsonb_array_elements(settings->'categories') c
				WHERE c->>'id' = $1 AND c->>$2 = 'true'
			)`, Tables.NotificationSettings)

	return r.querySubscribers(ctx, subscriberQuery{
		Query:      query,
		ID:         categoryID.String(),
		EventField: eventField,
		ErrMsg:     "failed to get category event subscribers",
	})
}

func (r *notificationRepository) GetGroupEventSubscribers(ctx context.Context, groupID uuid.UUID, eventField string) ([]uuid.UUID, error) {
	query := fmt.Sprintf(`
		SELECT DISTINCT gm.user_id
		FROM %s gm
		JOIN %s uns ON uns.user_id = gm.user_id
		WHERE gm.group_id::text = $1
			AND uns.settings->>'enabled' = 'true'
			AND EXISTS (
				SELECT 1 FROM jsonb_array_elements(uns.settings->'groups') g
				WHERE g->>'id' = $1 AND g->>$2 = 'true'
			)`, Tables.GroupMembers, Tables.NotificationSettings)

	return r.querySubscribers(ctx, subscriberQuery{
		Query:      query,
		ID:         groupID.String(),
		EventField: eventField,
		ErrMsg:     "failed to get group event subscribers",
	})
}

// subscriberQuery — параметры общей выборки подписчиков: сам запрос, значение
// $1 (id категории/группы) и имя jsonb-поля события. id и eventField — обе
// строки, поэтому передаются полями, а не позиционно: перестановка давала бы
// тихую пустую выборку вместо ошибки.
type subscriberQuery struct {
	Query      string
	ID         string
	EventField string
	ErrMsg     string
}

func (r *notificationRepository) querySubscribers(ctx context.Context, q subscriberQuery) ([]uuid.UUID, error) {
	rows, err := r.db.Query(ctx, q.Query, q.ID, q.EventField)
	if err != nil {
		return nil, MapError(fmt.Errorf("%s: %w", q.ErrMsg, err))
	}
	defer rows.Close()

	var data []uuid.UUID
	for rows.Next() {
		var uid uuid.UUID
		if err := rows.Scan(&uid); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, uid)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}

	return data, nil
}

func (r *notificationRepository) GetSettings(ctx context.Context, userID uuid.UUID) (*models.NotificationSettings, error) {
	query := fmt.Sprintf(`SELECT user_id, settings FROM %s WHERE user_id = $1`, Tables.NotificationSettings)

	settings := &models.NotificationSettings{}
	err := r.db.QueryRow(ctx, query, userID).Scan(&settings.UserID, &settings.Settings)
	if err != nil {
		if err == pgx.ErrNoRows {
			return &models.NotificationSettings{
				UserID:   userID,
				Settings: []byte(`{"enabled":true,"categories":[],"groups":[]}`),
			}, nil
		}
		return nil, MapError(fmt.Errorf("failed to get notification settings: %w", err))
	}
	return settings, nil
}

// SaveSettings сохраняет персональные настройки уведомлений пользователя (upsert).
func (r *notificationRepository) SaveSettings(ctx context.Context, tx Tx, userID uuid.UUID, settings json.RawMessage) error {
	query := fmt.Sprintf(`
		INSERT INTO %s (user_id, settings)
		VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET settings = EXCLUDED.settings`, Tables.NotificationSettings)

	_, err := r.getExec(tx).Exec(ctx, query, userID, settings)
	if err != nil {
		return MapError(fmt.Errorf("failed to save notification settings: %w", err))
	}
	return nil
}

// GetOverdueTicketIDsByPriority возвращает ID активных тикетов с просроченным
// сроком (due_date < now) заданного приоритета в реалме.
func (r *notificationRepository) GetOverdueTicketIDsByPriority(ctx context.Context, realmID uuid.UUID, priority models.Priority, now time.Time) ([]uuid.UUID, error) {
	// Только open/in_progress: pending/on_hold (ожидание/пауза) просрочку не пингуем.
	query := fmt.Sprintf(`
		SELECT id
		FROM %s
		WHERE realm_id = $1
			AND priority = $2
			AND due_date < $3
			AND closed_at IS NULL
			AND status IN ('open', 'in_progress')`, Tables.Tickets)

	rows, err := r.db.Query(ctx, query, realmID, priority, now)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get overdue ticket ids: %w", err))
	}
	defer rows.Close()

	var data []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, id)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}

	return data, nil
}

func (r *notificationRepository) GetActiveByPriority(ctx context.Context, realmID uuid.UUID, priority models.Priority, before time.Duration) ([]uuid.UUID, error) {
	args := []any{realmID, priority}
	dueWindow := ""
	if before > 0 {
		args = append(args, before.Seconds())
		dueWindow = " AND (t.due_date IS NULL OR t.due_date <= NOW() + make_interval(secs => $3))"
	}

	query := fmt.Sprintf(`
		SELECT t.id
		FROM %s t
		WHERE t.realm_id = $1
			AND t.priority = $2
			AND t.status IN ('open','in_progress','pending','on_hold')
			AND (t.due_date IS NULL OR t.due_date >= NOW())%s
		ORDER BY t.created_at`, Tables.Tickets, dueWindow)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get active priority ticket ids: %w", err))
	}
	defer rows.Close()

	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return ids, nil
}

// HasNotification возвращает true, если у пользователя уже есть уведомление заданного типа
// по конкретному тикету (по полю data.ticket_id).
func (r *notificationRepository) HasNotification(ctx context.Context, userID, ticketID uuid.UUID, notifType string) (bool, error) {
	query := fmt.Sprintf(`
		SELECT EXISTS(
			SELECT 1 FROM %s
			WHERE user_id = $1 AND type = $2 AND data->>'ticket_id' = $3
		)`, Tables.Notifications)

	var exists bool
	if err := r.db.QueryRow(ctx, query, userID, notifType, ticketID.String()).Scan(&exists); err != nil {
		return false, MapError(fmt.Errorf("failed to check existing notification: %w", err))
	}
	return exists, nil
}

// GetUpcomingDeadlineTicketIDs возвращает ID активных тикетов с будущим сроком и исполнителем.
func (r *notificationRepository) GetUpcomingDeadlineTicketIDs(ctx context.Context, now time.Time) ([]uuid.UUID, error) {
	query := fmt.Sprintf(`
		SELECT id
		FROM %s
		WHERE due_date > $1
			AND closed_at IS NULL
			AND assignee_id IS NOT NULL
			AND status IN ('open', 'in_progress', 'pending', 'on_hold')`, Tables.Tickets)

	rows, err := r.db.Query(ctx, query, now)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get upcoming-deadline ticket ids: %w", err))
	}
	defer rows.Close()

	var data []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, MapError(fmt.Errorf("scan row error: %w", err))
		}
		data = append(data, id)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}

	return data, nil
}

// LatestNotificationAt возвращает MAX(created_at) уведомлений заданного типа
// по тикету (по полю data.ticket_id); нет строк — nil-результат (не ошибка).
func (r *notificationRepository) LatestNotificationAt(ctx context.Context, ticketID uuid.UUID, notifType string) (*time.Time, error) {
	query := fmt.Sprintf(`
		SELECT MAX(created_at) FROM %s
		WHERE type = $1 AND data->>'ticket_id' = $2`, Tables.Notifications)

	var latest *time.Time
	if err := r.db.QueryRow(ctx, query, notifType, ticketID.String()).Scan(&latest); err != nil {
		return nil, MapError(fmt.Errorf("failed to get latest ticket notification: %w", err))
	}
	return latest, nil
}

// HasFutureDueDateChange ищет в журнале активности смену срока тикета не раньше
// after, где новое значение было будущим на момент изменения (new_value > created_at):
// тикет с этого момента переставал быть просроченным до нового срока.
func (r *notificationRepository) HasFutureDueDateChange(ctx context.Context, ticketID uuid.UUID, after time.Time) (bool, error) {
	query := `
		SELECT EXISTS(
			SELECT 1 FROM activity_logs
			WHERE entity_type = 'ticket'
				AND entity_id = $1
				AND action = 'due_date_changed'
				AND created_at >= $2
				AND new_value->>'due_date_changed' ~ '^\d{4}-\d{2}-\d{2}T'
				AND (new_value->>'due_date_changed')::timestamptz > created_at
		)`

	var exists bool
	if err := r.db.QueryRow(ctx, query, ticketID, after).Scan(&exists); err != nil {
		return false, MapError(fmt.Errorf("failed to check due date changes: %w", err))
	}
	return exists, nil
}

// ReleaseReminderSlot удаляет строку дедупа (ticket_id, event).
func (r *notificationRepository) ReleaseReminderSlot(ctx context.Context, ticketID uuid.UUID, event string) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE ticket_id = $1 AND event = $2`, Tables.ReminderLastSent)
	if _, err := r.db.Exec(ctx, query, ticketID, event); err != nil {
		return MapError(fmt.Errorf("failed to release reminder slot: %w", err))
	}
	return nil
}

// HasDeadlineReminder возвращает true, если исполнителю уже создано напоминание «скоро срок»
// по тикету на конкретный порог (по полям data.ticket_id и data.remind_before).
func (r *notificationRepository) HasDeadlineReminder(ctx context.Context, userID, ticketID uuid.UUID, remindBeforeMinutes int) (bool, error) {
	query := fmt.Sprintf(`
		SELECT EXISTS(
			SELECT 1 FROM %s
			WHERE user_id = $1
				AND type = $2
				AND data->>'ticket_id' = $3
				AND data->>'remind_before' = $4
		)`, Tables.Notifications)

	var exists bool
	notifType := string(models.NotificationDeadlineSoon)
	if err := r.db.QueryRow(ctx, query, userID, notifType, ticketID.String(), strconv.Itoa(remindBeforeMinutes)).Scan(&exists); err != nil {
		return false, MapError(fmt.Errorf("failed to check existing deadline reminder: %w", err))
	}
	return exists, nil
}

// CanSendReminder проверяет, можно ли отправить периодическое напоминание.
// Возвращает true, если ранее не отправляли ИЛИ отправляли давно (sent_at < now-minInterval).
//
// Атомарность: INSERT ... ON CONFLICT DO UPDATE с WHERE-условием на sent_at.
func (r *notificationRepository) CanSendReminder(ctx context.Context, ticketID uuid.UUID, event string, minInterval time.Duration) (bool, error) {
	cutoff := time.Now().Add(-minInterval)
	query := fmt.Sprintf(`
		INSERT INTO %s (ticket_id, event, sent_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (ticket_id, event) DO UPDATE
		SET sent_at = NOW()
		WHERE reminder_last_sent.sent_at < $3
		RETURNING TRUE`, Tables.ReminderLastSent)

	var ok bool
	err := r.db.QueryRow(ctx, query, ticketID, event, cutoff).Scan(&ok)
	if err == pgx.ErrNoRows {
		// Строка существует, но sent_at >= cutoff — уже было отправлено недавно
		return false, nil
	}
	if err != nil {
		return false, MapError(fmt.Errorf("failed to upsert reminder_last_sent: %w", err))
	}
	return true, nil
}
