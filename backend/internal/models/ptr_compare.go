package models

// SamePtr сравнивает два указателя по значению: оба nil — равны, один nil —
// не равны, иначе сравниваются сами значения.
func SamePtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
