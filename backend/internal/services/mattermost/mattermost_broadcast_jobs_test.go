package mattermost

import (
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBroadcastJobStore_GetReturnsCopy(t *testing.T) {
	store := newBroadcastJobStore()
	job := &models.BroadcastJob{
		ID:       "job-1",
		Status:   models.BroadcastJobRunning,
		Failures: []models.BroadcastMessageFailure{{Reason: "a"}},
	}
	store.add(job)

	got, ok := store.get("job-1")
	require.True(t, ok)
	got.Failures[0].Reason = "changed"

	fresh, ok := store.get("job-1")
	require.True(t, ok)
	assert.Equal(t, "a", fresh.Failures[0].Reason, "чтение не должно менять сохранённый отчёт")
}

func TestBroadcastJobStore_EmptyFailuresIsArray(t *testing.T) {
	store := newBroadcastJobStore()
	store.add(&models.BroadcastJob{ID: "job-1", Status: models.BroadcastJobRunning})

	got, ok := store.get("job-1")
	require.True(t, ok)
	assert.NotNil(t, got.Failures, "пустой список неудач должен быть массивом")
	assert.Empty(t, got.Failures)
}

func TestBroadcastJobStore_UnknownJob(t *testing.T) {
	store := newBroadcastJobStore()

	_, ok := store.get("missing")
	assert.False(t, ok)
}

func TestBroadcastJobStore_Update(t *testing.T) {
	store := newBroadcastJobStore()
	store.add(&models.BroadcastJob{ID: "job-1", Status: models.BroadcastJobRunning})

	store.update("job-1", func(job *models.BroadcastJob) {
		job.Sent++
		job.Processed++
	})
	store.update("missing", func(job *models.BroadcastJob) {
		t.Fatal("неизвестная задача не должна обновляться")
	})

	got, ok := store.get("job-1")
	require.True(t, ok)
	assert.Equal(t, 1, got.Sent)
	assert.Equal(t, 1, got.Processed)
}

func TestBroadcastJobStore_PrunesExpiredDoneJobs(t *testing.T) {
	store := newBroadcastJobStore()
	finished := time.Now().Add(-broadcastJobTTL - time.Minute)
	done := &models.BroadcastJob{
		ID: "done", Status: models.BroadcastJobDone, FinishedAt: &finished,
	}
	running := &models.BroadcastJob{ID: "running", Status: models.BroadcastJobRunning}
	store.add(done)
	store.add(running)

	// add() чистит просроченные отчёты; незавершённые задачи не трогает.
	store.add(&models.BroadcastJob{ID: "new", Status: models.BroadcastJobRunning})

	_, ok := store.get("done")
	assert.False(t, ok, "завершённая задача старше TTL удаляется")
	_, ok = store.get("running")
	assert.True(t, ok)
	_, ok = store.get("new")
	assert.True(t, ok)
}
