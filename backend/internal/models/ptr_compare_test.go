package models

import (
	"testing"

	"github.com/google/uuid"
)

func TestSamePtr_UUID(t *testing.T) {
	id := uuid.New()
	other := uuid.New()
	nilID := uuid.Nil

	tests := []struct {
		name string
		a    *uuid.UUID
		b    *uuid.UUID
		want bool
	}{
		{name: "nil/nil", a: nil, b: nil, want: true},
		{name: "nil/значение", a: nil, b: &id, want: false},
		{name: "значение/nil", a: &id, b: nil, want: false},
		{name: "равные", a: &id, b: &id, want: true},
		{name: "равные по значению, разные указатели", a: &id, b: func() *uuid.UUID { v := id; return &v }(), want: true},
		{name: "разные", a: &id, b: &other, want: false},
		{name: "zero uuid против значения", a: &nilID, b: &id, want: false},
		{name: "zero uuid равны", a: &nilID, b: &nilID, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SamePtr(tt.a, tt.b); got != tt.want {
				t.Errorf("SamePtr(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestSamePtr_String(t *testing.T) {
	s := "abc"
	same := "abc"
	diff := "xyz"
	emptyStr := ""

	tests := []struct {
		name string
		a    *string
		b    *string
		want bool
	}{
		{name: "nil/nil", a: nil, b: nil, want: true},
		{name: "nil/значение", a: nil, b: &s, want: false},
		{name: "значение/nil", a: &s, b: nil, want: false},
		{name: "равные", a: &s, b: &same, want: true},
		{name: "разные", a: &s, b: &diff, want: false},
		{name: "пустая строка против nil", a: &emptyStr, b: nil, want: false},
		{name: "nil против пустой строки", a: nil, b: &emptyStr, want: false},
		{name: "пустые строки равны", a: &emptyStr, b: &emptyStr, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SamePtr(tt.a, tt.b); got != tt.want {
				t.Errorf("SamePtr(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}
