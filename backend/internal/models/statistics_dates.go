package models

import (
	"time"
)

// ParseDateOnly — экспортированная обёртка над parseDateOnly.
func ParseDateOnly(s *string) (time.Time, bool) {
	return parseDateOnly(s)
}

// parseDateOnly разбирает дату «2006-01-02» (типа строки из БД) в время
// (UTC, начало дня).
func parseDateOnly(s *string) (time.Time, bool) {
	if s == nil || *s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", *s)
	if err != nil {
		return time.Time{}, false
	}
	return t.UTC(), true
}

// EquipmentAgeBucket — корзина возраста единицы от commissioned_at: «Не
// указан» при пустой дате, иначе интервалы до 1 года, 1–3, 3–5 лет, старше 5.
func EquipmentAgeBucket(commissioned *string, today time.Time) string {
	c, ok := parseDateOnly(commissioned)
	if !ok {
		return "Не указан"
	}
	// Границы — календарные: ровно год назад ещё «До 1 года», ровно три —
	// «1-3 года», ровно пять — «3-5 лет» (см. EquipmentAgeBucket в docs).
	switch {
	case !c.Before(today.AddDate(-1, 0, 0)):
		return "До 1 года"
	case !c.Before(today.AddDate(-3, 0, 0)):
		return "1-3 года"
	case !c.Before(today.AddDate(-5, 0, 0)):
		return "3-5 лет"
	default:
		return "Больше 5 лет"
	}
}

// LicenseExpired сообщает, что expires_at уже истёк (expires_at < today).
func LicenseExpired(expiresAt *string, today time.Time) bool {
	e, ok := parseDateOnly(expiresAt)
	if !ok {
		return false
	}
	return e.Before(today)
}

// LicenseWithinWindow сообщает, что today <= expires_at <= today+days.
func LicenseWithinWindow(expiresAt *string, today time.Time, days int) bool {
	e, ok := parseDateOnly(expiresAt)
	if !ok {
		return false
	}
	return !e.Before(today) && !e.After(today.AddDate(0, 0, days))
}
