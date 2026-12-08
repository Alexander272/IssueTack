package services

import (
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
)

// TransactionManager — алиас на txmanager.Manager. Сервисы-домены импортируют
// txmanager напрямую; корневой пакет держит алиас, чтобы существующие
// Deps/поля сервисов не менялись в этом шаге.
type TransactionManager = txmanager.Manager

// NewTransactionManager создаёт менеджер транзакций.
func NewTransactionManager(repo repository.Transaction) *txmanager.Service {
	return txmanager.New(repo)
}
