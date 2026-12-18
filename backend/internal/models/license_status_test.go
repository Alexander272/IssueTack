package models

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestLicenseStatusOf(t *testing.T) {
	today := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	d := func(s string) *string { return &s }
	m := func(n int) *int { return &n }

	cases := []struct {
		name       string
		expiresAt  *string
		termMonths *int
		want       string
	}{
		{"истекла вчера", d("2026-12-16"), nil, LicenseStatusExpired},
		{"истекает сегодня", d("2026-12-17"), nil, LicenseStatusExpiring},
		{"истекает через 30 дней", d("2027-01-16"), nil, LicenseStatusExpiring},
		{"активна через 31 дней", d("2027-01-17"), nil, LicenseStatusActive},
		{"не активирована", nil, m(6), LicenseStatusPending},
		{"бессрочная", nil, nil, LicenseStatusPerpetual},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, LicenseStatusOf(tc.expiresAt, tc.termMonths, today))
		})
	}
}
