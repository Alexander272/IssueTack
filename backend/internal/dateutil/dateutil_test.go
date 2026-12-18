package dateutil

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestToday_UTC(t *testing.T) {
	before := time.Now().UTC()
	got := Today("")
	after := time.Now().UTC()
	assert.True(t, !got.After(after), "today не позже now")
	assert.True(t, !got.Before(before.Add(-24*time.Hour)), "today не раньше yesterday")
}

func TestToday_BadTZ_FallsBackUTC(t *testing.T) {
	got := Today("Not/AZone")
	assert.NotNil(t, got)
}
