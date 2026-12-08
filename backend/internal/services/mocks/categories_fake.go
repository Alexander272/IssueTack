package mocks

import (
	"context"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// FakeCategoriesSvc — тестовый двойник сервиса категорий для доменов, которым
// нужны только чтение и проверка видимости скрытого (mattermost, оборудование).
// Встраивает repository.Categories, чтобы не дублировать полный набор методов
// сервиса: интерфейс совпадает по методам Get/GetByID/Create/Update/Delete/Reorder.
type FakeCategoriesSvc struct {
	repository.Categories
	GetFn     func(ctx context.Context, req *models.GetCategoriesDTO) ([]*models.Category, error)
	GetByIDFn func(ctx context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error)
}

func (f *FakeCategoriesSvc) Get(ctx context.Context, req *models.GetCategoriesDTO) ([]*models.Category, error) {
	if f.GetFn == nil {
		return nil, nil
	}
	return f.GetFn(ctx, req)
}

func (f *FakeCategoriesSvc) GetByID(ctx context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error) {
	if f.GetByIDFn == nil {
		return nil, nil
	}
	return f.GetByIDFn(ctx, req)
}

// CanSeeHidden по умолчанию скрывает скрытые категории; тесты, которым нужно
// иное, могут обернуть двойник своим типом.
func (f *FakeCategoriesSvc) CanSeeHidden(context.Context, uuid.UUID, uuid.UUID) bool {
	return false
}
