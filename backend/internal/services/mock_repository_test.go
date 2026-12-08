package services

import (
	"context"

	"github.com/Alexander272/IssueTrack/backend/internal/repository/postgres"
	"github.com/google/uuid"
)

// fakeFavoriteCleaner — записывающий двойник FavoriteCleaner: проверяет, что
// temporary-пины снимаются при заморозке (и не трогаются в остальных случаях).
type fakeFavoriteCleaner struct {
	calls [][]uuid.UUID
	err   error
}

func (f *fakeFavoriteCleaner) DeleteTemporaryByTickets(_ context.Context, _ postgres.Tx, ticketIDs []uuid.UUID) error {
	if f.err != nil {
		return f.err
	}
	f.calls = append(f.calls, append([]uuid.UUID(nil), ticketIDs...))
	return nil
}

// ticketIDs возвращает все id, переданные в очистку, в порядке вызовов.
func (f *fakeFavoriteCleaner) ticketIDs() []uuid.UUID {
	ids := []uuid.UUID{}
	for _, call := range f.calls {
		ids = append(ids, call...)
	}
	return ids
}
