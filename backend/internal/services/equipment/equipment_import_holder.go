package equipment

import (
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
)

// importHolderIndex — поиск получателя среди пользователей реалма по ФИО,
// логину или почте. Ключи нормализованы, поэтому «Иванов  Иван» и «иванов
// иван» — один ключ.
type importHolderIndex struct {
	byKey map[string][]*models.UserData
}

// newImportHolderIndex создаёт пустой индекс получателей.
func newImportHolderIndex() *importHolderIndex {
	return &importHolderIndex{byKey: map[string][]*models.UserData{}}
}

// add добавляет пользователя в индекс под всеми его ключами.
func (i *importHolderIndex) add(user *models.UserData) {
	for _, key := range importHolderKeys(user) {
		if key == "" {
			continue
		}
		i.byKey[key] = append(i.byKey[key], user)
	}
}

// find ищет получателя по значению из файла.
//
// Активные пользователи предпочтительнее: однофамилец отключённый не должен
// перехватывать выдачу у живого сотрудника. Неоднозначность (несколько
// совпадений) считается «не нашли»: имя записывается свободным значением,
// а не приписывается случайному сотруднику.
func (i *importHolderIndex) find(name string) (*models.UserData, bool) {
	candidates := i.byKey[normalizeImportText(name)]
	if len(candidates) == 0 {
		return nil, false
	}
	active := make([]*models.UserData, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.IsActive {
			active = append(active, candidate)
		}
	}
	if len(active) > 0 {
		candidates = active
	}
	if len(candidates) != 1 {
		return nil, false
	}
	return candidates[0], true
}

// importHolderKeys — ключи пользователя: логин, ФИО в обоих порядках и почта.
func importHolderKeys(user *models.UserData) []string {
	first := strings.TrimSpace(user.FirstName)
	last := strings.TrimSpace(user.LastName)
	return []string{
		normalizeImportText(user.Username),
		normalizeImportText(last + " " + first),
		normalizeImportText(first + " " + last),
		normalizeImportText(user.Email),
	}
}
