package error_bot

import (
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
)

// BestEffort логирует и сигнализирует разработчику (error_bot) об ошибке,
// которая не должна превращать основную операцию в отказ для клиента: сбой
// после коммита, ошибка фоновой задачи/джобы, недоставленное побочное действие.
// Факт сбоя всё равно обязан быть виден, поэтому запись идёт и в лог, и в бот.
func BestEffort(action string, err error, attrs map[string]string) {
	if err == nil {
		return
	}
	errMsg := fmt.Sprintf("%s: %v", action, err)
	slogArgs := []any{}
	for k, v := range attrs {
		slogArgs = append(slogArgs, logger.StringAttr(k, v))
	}
	slogArgs = append(slogArgs, logger.ErrAttr(err))
	logger.Error(errMsg, slogArgs...)
	Send(nil, errMsg, attrs)
}
