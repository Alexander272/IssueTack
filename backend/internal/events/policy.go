package events

import (
	"sync"

	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
)

type PolicyUpdateListener chan PolicyEvent

// listenerBufferSize — глубина буфера канала подписчика. Слушателей двое с
// разной скоростью: аудит пишет каждое событие в БД (медленно), перезагрузчик
// Casbin перечитывает актуальное состояние. Буфер обязан поглощать всплеск
// пакетных изменений прав, пока аудит записывает предыдущие события: при
// буфере 1 второе событие подряд терялось молча.
const listenerBufferSize = 128

type PolicyEventManager struct {
	mu        sync.Mutex
	listeners []PolicyUpdateListener
	// dropReported — эпизод переполнения уже сигнализирован в error_bot:
	// при заклинившем слушателе каждое событие иначе слало бы сообщение.
	// Сбрасывается первой полностью успешной доставкой.
	dropReported bool
}

type PolicyEvent struct {
	ChangedBy     uuid.UUID       `json:"changedBy" db:"changed_by"`
	ChangedByName string          `json:"changedByName" db:"changed_by_name"`
	Action        string          `json:"action" db:"action"`
	EntityType    string          `json:"entityType" db:"entity_type"`
	Entity        *string         `json:"entity"` // Название объекта (напр. "john@email.com", "Администратор")
	EntityID      *uuid.UUID      `json:"entityId" db:"entity_id"`
	RealmID       *uuid.UUID      `json:"realmId"`
	RealmName     string          `json:"realmName"`
	OldValues     json.RawMessage `json:"oldValues" db:"old_values"`
	NewValues     json.RawMessage `json:"newValues" db:"new_values"`
}

func (e *PolicyEvent) SetOldValues(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	e.OldValues = data
	return nil
}

func (e *PolicyEvent) SetNewValues(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	e.NewValues = data
	return nil
}

func (m *PolicyEventManager) Subscribe() PolicyUpdateListener {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch := make(PolicyUpdateListener, listenerBufferSize)
	m.listeners = append(m.listeners, ch)
	return ch
}

func (m *PolicyEventManager) Unsubscribe(ch PolicyUpdateListener) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, l := range m.listeners {
		if l == ch {
			close(ch)
			m.listeners = append(m.listeners[:i], m.listeners[i+1:]...)
			break
		}
	}
}

// Notify рассылает событие подписчикам неблокирующе: издатель (запрос прав,
// синк пользователей) не должен ждать медленного слушателя. Обратная сторона —
// при полном буфере событие теряется для этого слушателя, поэтому потеря
// обязана быть громкой: Error-лог на каждое потерянное событие и error_bot
// один раз на эпизод переполнения (повторный сигнал — после первой полностью
// успешной доставки). Для аудита потеря означает пропуск записи в журнале;
// для перезагрузчика Casbin безразлична (следующее событие перезагрузит
// актуальное состояние из БД).
func (m *PolicyEventManager) Notify(event PolicyEvent) {
	m.mu.Lock()
	failed := false
	for _, ch := range m.listeners {
		select {
		case ch <- event:
		default:
			failed = true
		}
	}
	report := false
	if failed && !m.dropReported {
		m.dropReported = true
		report = true
	}
	if !failed {
		m.dropReported = false
	}
	m.mu.Unlock()

	if !failed {
		return
	}
	logger.Error("policy event dropped: listener buffer full",
		logger.StringAttr("action", event.Action),
		logger.StringAttr("entity_type", event.EntityType),
		logger.StringAttr("changed_by", event.ChangedBy.String()),
	)
	// Send — сетевой вызов с таймаутом: под мьютексом он держал бы шину
	// (Subscribe/Unsubscribe/Close и чужие Notify) на секунды, поэтому
	// сигнализируем после разблокировки, решение принято под мьютексом выше.
	if report {
		error_bot.Send(nil, "policy event dropped: listener buffer full, audit log may miss entries", event)
	}
}

func (m *PolicyEventManager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, ch := range m.listeners {
		close(ch)
	}
	m.listeners = nil
}
