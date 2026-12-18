package models

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestEquipmentAgeBucket(t *testing.T) {
	today := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	d := func(s string) *string { return &s }
	cases := []struct {
		name string
		in   *string
		want string
	}{
		{"пусто", nil, "Не указан"},
		{"пустая строка", d(""), "Не указан"},
		{"сегодня", d("2026-12-17"), "До 1 года"},
		{"день назад через границу года", d("2025-12-17"), "До 1 года"},
		{"год и день назад", d("2025-12-16"), "1-3 года"},
		{"ровно три года", d("2023-12-17"), "1-3 года"},
		{"три года и день", d("2023-12-16"), "3-5 лет"},
		{"ровно пять лет", d("2021-12-17"), "3-5 лет"},
		{"старше пяти лет", d("2021-12-16"), "Больше 5 лет"},
		{"битая дата", d("not-a-date"), "Не указан"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, EquipmentAgeBucket(tc.in, today))
		})
	}
}
