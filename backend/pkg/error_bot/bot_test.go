package error_bot

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// syncBuffer — буфер с мьютексом: slog-обработчик может писать из другой горутины,
// а тест читает содержимое после вызова.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *syncBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

// captureLogs подменяет дефолтный slog-логгер на текстовый обработчик с буфером
// и возвращает его вместе с функцией восстановления.
func captureLogs(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

// Пустой ERR_URL означает, что бот выключен. Тишина в логе скрывала бы это,
// поэтому первый вызов Send обязан оставить явное предупреждение (и только первый,
// иначе при выключенном боте лог состоял бы из одного предупреждения).
func TestSend_NotConfigured_LogsWarning(t *testing.T) {
	buf := captureLogs(t)
	t.Setenv("ERR_URL", "")

	notConfiguredOnce = sync.Once{}

	Send(nil, "boom", nil)

	logs := buf.String()
	if !strings.Contains(logs, "error_bot is disabled") {
		t.Fatalf("expected warning about disabled error_bot, got: %q", logs)
	}
	if !strings.Contains(logs, "ERR_URL") {
		t.Fatalf("expected warning to mention ERR_URL, got: %q", logs)
	}

	// Повторный вызов не дублирует предупреждение.
	buf.Reset()
	Send(nil, "boom again", nil)
	if strings.Contains(buf.String(), "error_bot is disabled") {
		t.Fatalf("warning must be written only once, got: %q", buf.String())
	}
}

// При заданном ERR_URL сообщение уходит POST-запросом с текстом ошибки.
func TestSend_PostsMessage(t *testing.T) {
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("failed to read body: %v", err)
		}
		body = string(raw)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	t.Setenv("ERR_URL", server.URL)
	t.Setenv("SERVICE_ID", "ITS")
	t.Setenv("SERVICE_NAME", "IssueTrack")

	Send(nil, "boom", nil)

	if !strings.Contains(body, "boom") {
		t.Fatalf("expected error text in request body, got: %q", body)
	}
}
