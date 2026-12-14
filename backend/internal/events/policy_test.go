package events

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func testEvent(action string) PolicyEvent {
	return PolicyEvent{
		ChangedBy:     uuid.New(),
		ChangedByName: "Администратор",
		Action:        action,
		EntityType:    "role",
	}
}

func receiveEvent(t *testing.T, ch PolicyUpdateListener) PolicyEvent {
	t.Helper()
	select {
	case e := <-ch:
		return e
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for policy event")
		return PolicyEvent{}
	}
}

// TestPolicyEventManager_Notify_BackToBackNotDropped — регресс задачи про
// потерю событий аудита: два события подряд без чтения канала не должны
// терять второе (буфер был 1, и аудит, записывающий первое событие в БД,
// молча терял второе при пакетном изменении прав).
func TestPolicyEventManager_Notify_BackToBackNotDropped(t *testing.T) {
	bus := &PolicyEventManager{}
	ch := bus.Subscribe()
	defer bus.Unsubscribe(ch)

	bus.Notify(testEvent("first"))
	bus.Notify(testEvent("second"))

	assert.Equal(t, "first", receiveEvent(t, ch).Action)
	assert.Equal(t, "second", receiveEvent(t, ch).Action)
}

// TestPolicyEventManager_Notify_BurstWithinBufferNotDropped: всплеск в
// пределах буфера (пакетные права, пока аудит пишет предыдущие) доходит
// до слушателя целиком и по порядку.
func TestPolicyEventManager_Notify_BurstWithinBufferNotDropped(t *testing.T) {
	bus := &PolicyEventManager{}
	ch := bus.Subscribe()
	defer bus.Unsubscribe(ch)

	for i := 0; i < listenerBufferSize; i++ {
		bus.Notify(testEvent(fmt.Sprintf("event-%d", i)))
	}
	for i := 0; i < listenerBufferSize; i++ {
		assert.Equal(t, fmt.Sprintf("event-%d", i), receiveEvent(t, ch).Action)
	}
}

// TestPolicyEventManager_Notify_OverflowDropsLoudlyAndDoesNotBlock: при
// полном буфере событие теряется для этого слушателя, но Notify не ждёт,
// сигнализирует эпизод переполнения один раз, а следующая успешная
// доставка сбрасывает флаг сигнализации.
func TestPolicyEventManager_Notify_OverflowDropsLoudlyAndDoesNotBlock(t *testing.T) {
	// error_bot.Send при пустом ERR_URL возвращается до Post — сети нет;
	// Setenv страхует от ERR_URL в окружении.
	t.Setenv("ERR_URL", "")

	bus := &PolicyEventManager{}
	ch := bus.Subscribe()
	defer bus.Unsubscribe(ch)

	for i := 0; i < listenerBufferSize; i++ {
		bus.Notify(testEvent("fill"))
	}
	// Буфер полон: эти вызовы обязаны вернуться сразу, а не ждать читателя.
	bus.Notify(testEvent("dropped-1"))
	bus.Notify(testEvent("dropped-2"))
	bus.mu.Lock()
	assert.True(t, bus.dropReported, "первая потеря сигнализирует эпизод переполнения")
	bus.mu.Unlock()

	// Читаем заполненное — доставлено ровно содержимое буфера.
	for i := 0; i < listenerBufferSize; i++ {
		assert.Equal(t, "fill", receiveEvent(t, ch).Action)
	}

	// Успешная доставка после переполнения сбрасывает флаг: следующий
	// эпизод снова сигнализируется.
	bus.Notify(testEvent("after-drain"))
	assert.Equal(t, "after-drain", receiveEvent(t, ch).Action)
	bus.mu.Lock()
	assert.False(t, bus.dropReported)
	bus.mu.Unlock()
}

// TestPolicyEventManager_Notify_SlowListenerDoesNotStarveFastOne: потеря
// для одного слушателя не мешает доставке другому, который успевает читать.
func TestPolicyEventManager_Notify_SlowListenerDoesNotStarveFastOne(t *testing.T) {
	t.Setenv("ERR_URL", "")

	bus := &PolicyEventManager{}
	slow := bus.Subscribe()
	defer bus.Unsubscribe(slow)
	fast := bus.Subscribe()
	defer bus.Unsubscribe(fast)

	for i := 0; i <= listenerBufferSize; i++ {
		action := fmt.Sprintf("event-%d", i)
		bus.Notify(testEvent(action))
		assert.Equal(t, action, receiveEvent(t, fast).Action, "быстрый слушатель получает каждое событие")
	}

	// Медленный получил ровно буфер; последнее событие для него потеряно.
	for i := 0; i < listenerBufferSize; i++ {
		assert.Equal(t, fmt.Sprintf("event-%d", i), receiveEvent(t, slow).Action)
	}
	assert.Empty(t, slow, "событие за пределами буфера медленного слушателя потеряно")
}
