package mattermost

import (
	"sync"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
)

// broadcastJobTTL — сколько хранится отчёт о завершённой рассылке. Задачи
// живут в памяти процесса: история рассылок не нужна, а клиент забирает отчёт
// в первые минуты после отправки.
const broadcastJobTTL = time.Hour

// broadcastJobStore — задачи рассылки в памяти. Мьютекс защищает карту и поля
// задач: горутина рассылки их обновляет, HTTP-обработчик в это же время читает.
type broadcastJobStore struct {
	mu   sync.Mutex
	jobs map[string]*models.BroadcastJob
}

func newBroadcastJobStore() *broadcastJobStore {
	return &broadcastJobStore{jobs: make(map[string]*models.BroadcastJob)}
}

// add сохраняет задачу и попутно убирает просроченные отчёты.
func (s *broadcastJobStore) add(job *models.BroadcastJob) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.pruneLocked(time.Now())
	s.jobs[job.ID] = job
}

// get отдаёт копию задачи: отчёт сериализуется уже без блокировки, и горутина
// рассылки не должна дописывать в него в этот момент.
func (s *broadcastJobStore) get(id string) (models.BroadcastJob, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.pruneLocked(time.Now())
	job, ok := s.jobs[id]
	if !ok {
		return models.BroadcastJob{}, false
	}
	return snapshotBroadcastJob(job), true
}

// update меняет задачу под блокировкой: поля прогресса пишет только горутина
// рассылки, но читатель мог запросить отчёт в этот же момент.
func (s *broadcastJobStore) update(id string, fn func(job *models.BroadcastJob)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if job, ok := s.jobs[id]; ok {
		fn(job)
	}
}

// pruneLocked удаляет завершённые задачи старше TTL. Вызывать под s.mu.
func (s *broadcastJobStore) pruneLocked(now time.Time) {
	for id, job := range s.jobs {
		if job.Status != models.BroadcastJobDone || job.FinishedAt == nil {
			continue
		}
		if now.Sub(*job.FinishedAt) > broadcastJobTTL {
			delete(s.jobs, id)
		}
	}
}

func snapshotBroadcastJob(job *models.BroadcastJob) models.BroadcastJob {
	snapshot := *job
	// Пустой список отправляем массивом, а не null: фронт перебирает его без
	// проверки на nil.
	snapshot.Failures = append([]models.BroadcastMessageFailure{}, job.Failures...)
	return snapshot
}
