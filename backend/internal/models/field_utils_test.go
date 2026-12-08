package models

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestFormatFieldValue_DueDateContract закрепляет контракт бывшего
// formatDueDateValue: отсутствие срока — "none", установленный срок — RFC3339.
// Функция заменена на FormatFieldValue, и этот тест доказывает, что для срока
// поведение не изменилось.
func TestFormatFieldValue_DueDateContract(t *testing.T) {
	var nilDueDate *time.Time
	dueDate := time.Date(2026, 12, 8, 10, 30, 0, 0, time.FixedZone("UTC+5", 5*60*60))

	tests := []struct {
		name  string
		value any
		want  string
	}{
		{name: "untyped nil", value: nil, want: "none"},
		{name: "typed nil due date", value: nilDueDate, want: "none"},
		{name: "due date", value: dueDate, want: "2026-12-08T10:30:00+05:00"},
		{name: "due date pointer", value: &dueDate, want: "2026-12-08T10:30:00+05:00"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, FormatFieldValue(tt.value))
		})
	}
}
