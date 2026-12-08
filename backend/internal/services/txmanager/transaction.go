package txmanager

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/pkg/logger"
)

// Manager — интерфейс выполнения функции внутри транзакции БД.
type Manager interface {
	// WithinTransaction выполняет функцию внутри транзакции.
	WithinTransaction(ctx context.Context, fn func(tx repository.Tx) error) error
}

// Service — реализация Manager поверх repository.Transaction.
type Service struct {
	repo repository.Transaction
}

// New создаёт менеджер транзакций.
func New(repo repository.Transaction) *Service {
	return &Service{repo: repo}
}

// WithinTransaction выполняет функцию внутри транзакции, откатывая её при ошибке или панике и коммитя при успехе.
func (tm *Service) WithinTransaction(ctx context.Context, fn func(tx repository.Tx) error) error {
	tx, err := tm.repo.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil {
				logger.Warn("transaction rollback failed on panic", logger.ErrAttr(rbErr))
			}
			panic(p)
		} else if err != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil {
				logger.Warn("transaction rollback failed on error", logger.ErrAttr(rbErr))
			}
		}
	}()

	if err = fn(tx); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			logger.Warn("transaction rollback failed after commit error", logger.ErrAttr(rbErr))
		}
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return nil
}
