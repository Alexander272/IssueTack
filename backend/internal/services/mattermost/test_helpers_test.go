package mattermost

// Локальные копии корневых тестовых хелперов internal/services: пакет
// mattermost больше не живёт в корневом test-пакете. Дубль отмечен в TODO.md
// (свести к одному месту на шаге очистки).
func ptr[T any](v T) *T { return &v }

func strPtr(s string) *string { return &s }
