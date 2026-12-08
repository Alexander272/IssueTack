package services

import "github.com/Alexander272/IssueTrack/backend/internal/services/notifications"

// Notifications — алиас на notifications.Notifications. Сервис уведомлений вынесен
// в доменный пакет, но потребители (tickets, comments, scheduler) ещё живут в
// корневом пакете; алиас позволяет им не меняться в этом шаге. Убирается на шаге
// очистки вместе с переездом потребителей на прямой импорт.
type Notifications = notifications.Notifications
