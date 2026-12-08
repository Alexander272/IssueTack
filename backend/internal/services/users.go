package services

import "github.com/Alexander272/IssueTrack/backend/internal/services/users"

// Алиасы домена пользователей. Сервис пользователей вынесен в services/users,
// но потребители (handlers, adapter, tickets, equipment, mattermost) ещё живут
// в корневом пакете; алиасы позволяют им не меняться в этом шаге. Убираются на
// шаге очистки вместе с переездом потребителей на прямой импорт.
type Users = users.Users
