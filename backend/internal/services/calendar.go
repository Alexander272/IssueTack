package services

import (
	"github.com/Alexander272/IssueTrack/backend/internal/services/calendar"
)

// WorkCalendar — временный алиас пакета calendar: транспорт и ещё не вынесенные
// доменные сервисы ссылаются на старый путь services.WorkCalendar. Убирается на
// шаге очистки, когда обработчики перейдут на прямой импорт доменных пакетов.
type WorkCalendar = calendar.WorkCalendar
