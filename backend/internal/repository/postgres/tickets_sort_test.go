package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseSortKey(t *testing.T) {
	tests := []struct {
		name      string
		key       string
		wantField string
		wantDir   string
	}{
		{name: "без суффикса", key: "dueDate", wantField: "dueDate", wantDir: "ASC"},
		{name: "asc", key: "dueDate_asc", wantField: "dueDate", wantDir: "ASC"},
		{name: "desc", key: "dueDate_desc", wantField: "dueDate", wantDir: "DESC"},
		{name: "только суффикс", key: "_desc", wantField: "", wantDir: "DESC"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			field, dir := parseSortKey(tt.key)
			assert.Equal(t, tt.wantField, field)
			assert.Equal(t, tt.wantDir, dir)
		})
	}
}

func TestBuildOrderBy(t *testing.T) {
	const defaultOrder = " ORDER BY t.created_at DESC, t.id ASC"

	tests := []struct {
		name string
		sort string
		want string
	}{
		{name: "пусто", sort: "", want: defaultOrder},
		{name: "только пробелы", sort: "   ", want: defaultOrder},
		{name: "один ключ asc", sort: "dueDate_asc", want: " ORDER BY t.due_date ASC, t.id ASC"},
		{name: "один ключ без суффикса", sort: "status", want: " ORDER BY t.status ASC, t.id ASC"},
		{
			name: "несколько ключей",
			sort: "priority_desc,dueDate_asc,ticketNumber_asc",
			want: " ORDER BY " + sortMapping["priority"] + " DESC, t.due_date ASC, t.ticket_number ASC, t.id ASC",
		},
		{
			name: "пробелы вокруг ключей",
			sort: " dueDate_asc , title_desc ",
			want: " ORDER BY t.due_date ASC, t.title DESC, t.id ASC",
		},
		{
			name: "неизвестные ключи пропускаются",
			sort: "unknown_asc,dueDate_desc,subtasks_asc",
			want: " ORDER BY t.due_date DESC, t.id ASC",
		},
		{
			name: "дубликаты схлопываются",
			sort: "status_asc,status_desc,dueDate_asc",
			want: " ORDER BY t.status ASC, t.due_date ASC, t.id ASC",
		},
		{
			name: "лимит три ключа",
			sort: "status_asc,priority_desc,dueDate_asc,ticketNumber_asc",
			want: " ORDER BY t.status ASC, " + sortMapping["priority"] + " DESC, t.due_date ASC, t.id ASC",
		},
		{
			name: "мусор из пустых кусков",
			sort: ",,_desc,dueDate_asc,",
			want: " ORDER BY t.due_date ASC, t.id ASC",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, buildOrderBy(tt.sort))
		})
	}
}
