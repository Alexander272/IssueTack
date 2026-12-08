package services

import (
	"github.com/Alexander272/IssueTrack/backend/internal/services/catalog"
)

// Алиасы домена каталога (группы, категории, разделы, подкатегории, площадки).
// Сервисы вынесены в services/catalog, но потребители (handlers, middleware,
// оборудование) ещё живут в корневом пакете; алиасы позволяют им не меняться
// в этом шаге. Убираются на шаге очистки вместе с переездом потребителей на
// прямой импорт.
type (
	Groups            = catalog.Groups
	Categories        = catalog.Categories
	CategoryGroups    = catalog.CategoryGroups
	CategoryModifiers = catalog.CategoryModifiers
	Sites             = catalog.Sites
)
