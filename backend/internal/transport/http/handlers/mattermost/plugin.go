package mattermost

import (
	"fmt"
	"strings"
	"time"
)

// maxPluginBodyBytes — общий лимит тела multipart-запроса создания заявки из
// плагина MM (все файлы сразу). Пер-файл лимит (по умолчанию 10 МБ) отдельно
// enforce-ится в AttachmentService при загрузке.
const maxPluginBodyBytes = 64 << 20

// maxPluginFiles — ограничение числа файлов в одном запросе плагина.
const maxPluginFiles = 10

// pluginBoolQuery разбирает необязательный булев query-параметр плагина
// (archived): понимает 1/true/yes и 0/false/no, отсутствие — false.
func pluginBoolQuery(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes":
		return true
	}
	return false
}

// parsePluginDate разбирает дату фильтра плагина (YYYY-MM-DD) в локальном
// поясе сервера: closed_at хранится в UTC, а пользователь выбирает день по
// своим часам. endOfDay=true сдвигает дату на начало следующего дня, чтобы
// фильтр «по» включал выбранный день целиком (в SQL — строгое <).
func parsePluginDate(raw string, endOfDay bool) (*time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02", raw, time.Local)
	if err != nil {
		return nil, fmt.Errorf("invalid date: %w", err)
	}
	if endOfDay {
		t = t.AddDate(0, 0, 1)
	}
	return &t, nil
}
