package tickets

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

// TestLogPersonName фиксирует формат журнала активности до выноса общего
// примитива сборки «Фамилия Имя»: скобки с username, fallback на id и
// регистронезависимое сравнение username с ФИО остаются прежними.
func TestLogPersonName(t *testing.T) {
	id := uuid.New()
	for _, tt := range []struct {
		name     string
		first    string
		last     string
		username string
		want     string
	}{
		{name: "полные данные", last: "Иванов", first: "Иван", username: "iivanov", want: "Иванов Иван (iivanov)"},
		{name: "без имени", last: "Иванов", username: "iivanov", want: "Иванов (iivanov)"},
		{name: "без фамилии", first: "Иван", username: "iivanov", want: "Иван (iivanov)"},
		{name: "только логин", username: "iivanov", want: "iivanov"},
		{name: "всё пусто — сырой id", want: id.String()},
		{name: "пробелы по краям", last: " Иванов ", first: " Иван ", username: "iivanov", want: "Иванов   Иван (iivanov)"},
		{name: "логин равен ФИО", last: "Иванов", first: "Иван", username: "Иванов Иван", want: "Иванов Иван"},
		{name: "логин равен ФИО в другом регистре", last: "Иванов", first: "Иван", username: "иванов иван", want: "Иванов Иван"},
		{name: "логин с пробелами не тримится", last: "Иванов", first: "Иван", username: " iivanov ", want: "Иванов Иван ( iivanov )"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, logPersonName(tt.first, tt.last, tt.username, id))
		})
	}
}
