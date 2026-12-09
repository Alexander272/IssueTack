package services

func ptr[T any](v T) *T { return &v }

func strPtr(s string) *string { return &s }
