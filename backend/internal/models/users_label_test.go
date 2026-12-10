package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPersonName фиксирует единственную формулу «Фамилия Имя»: пробелы
// убираются только по краям, внутренние остаются как есть.
func TestPersonName(t *testing.T) {
	for _, tt := range []struct {
		name  string
		last  string
		first string
		want  string
	}{
		{name: "полные данные", last: "Иванов", first: "Иван", want: "Иванов Иван"},
		{name: "только фамилия", last: "Иванов", want: "Иванов"},
		{name: "только имя", first: "Иван", want: "Иван"},
		{name: "пусто", want: ""},
		{name: "пробелы по краям", last: " Иванов ", first: " Иван ", want: "Иванов   Иван"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, PersonName(tt.last, tt.first))
		})
	}
}

// TestUserShortLabel фиксирует формат подписи до выноса общего примитива
// сборки «Фамилия Имя»: без скобок, с fallback на username, nil → "".
func TestUserShortLabel(t *testing.T) {
	for _, tt := range []struct {
		name string
		user *UserShort
		want string
	}{
		{name: "nil", user: nil, want: ""},
		{name: "полные данные", user: &UserShort{LastName: "Иванов", FirstName: "Иван", Username: "iivanov"}, want: "Иванов Иван"},
		{name: "только фамилия", user: &UserShort{LastName: "Иванов", Username: "iivanov"}, want: "Иванов"},
		{name: "только имя", user: &UserShort{FirstName: "Иван", Username: "iivanov"}, want: "Иван"},
		{name: "только логин", user: &UserShort{Username: "iivanov"}, want: "iivanov"},
		{name: "всё пусто", user: &UserShort{}, want: ""},
		{name: "пробелы по краям ФИО", user: &UserShort{LastName: " Иванов ", FirstName: " Иван ", Username: "iivanov"}, want: "Иванов   Иван"},
		{name: "логин с пробелами не тримится", user: &UserShort{Username: " iivanov "}, want: " iivanov "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, UserShortLabel(tt.user))
		})
	}
}
