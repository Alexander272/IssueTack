package mocks

import (
	"context"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// FakeCategoriesSvc — тестовый двойник сервиса категорий для доменов, которым
// нужны только чтение и проверка видимости скрытого (mattermost, оборудование).
// Реализует catalog.Categories явными методами: Get/GetByID делегируют Fn-полям,
// остальные методы паникуют — раньше они шли во встроенный repository.Categories,
// который всегда оставался nil (nil pointer panic при вызове).
type FakeCategoriesSvc struct {
	GetFn     func(ctx context.Context, req *models.GetCategoriesDTO) ([]*models.Category, error)
	GetByIDFn func(ctx context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error)
}

func (f *FakeCategoriesSvc) Get(ctx context.Context, req *models.GetCategoriesDTO) ([]*models.Category, error) {
	if f.GetFn == nil {
		panic("FakeCategoriesSvc: Get не реализован — задайте GetFn")
	}
	return f.GetFn(ctx, req)
}

func (f *FakeCategoriesSvc) GetByID(ctx context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error) {
	if f.GetByIDFn == nil {
		panic("FakeCategoriesSvc: GetByID не реализован — задайте GetByIDFn")
	}
	return f.GetByIDFn(ctx, req)
}

func (f *FakeCategoriesSvc) Create(context.Context, *models.CategoryDTO) error {
	panic("FakeCategoriesSvc: Create не реализован")
}

func (f *FakeCategoriesSvc) Update(context.Context, *models.CategoryDTO) error {
	panic("FakeCategoriesSvc: Update не реализован")
}

func (f *FakeCategoriesSvc) Delete(context.Context, *models.DelCategoryDTO) error {
	panic("FakeCategoriesSvc: Delete не реализован")
}

func (f *FakeCategoriesSvc) Reorder(context.Context, *models.ReorderCategoriesDTO) error {
	panic("FakeCategoriesSvc: Reorder не реализован")
}

// CanSeeHidden по умолчанию скрывает скрытые категории; тесты, которым нужно
// иное, могут обернуть двойник своим типом.
func (f *FakeCategoriesSvc) CanSeeHidden(context.Context, uuid.UUID, uuid.UUID) bool {
	return false
}
