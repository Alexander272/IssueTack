package catalog

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// DepartmentService — справочник отделов (оргструктура заказчиков).
type DepartmentService struct {
	repo repository.Departments
}

// NewDepartmentService создаёт DepartmentService.
func NewDepartmentService(repo repository.Departments) *DepartmentService {
	return &DepartmentService{repo: repo}
}

// Departments — интерфейс работы с отделами.
type Departments interface {
	Get(ctx context.Context, dto *models.GetDepartmentsDTO) ([]*models.Department, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Department, error)
	Create(ctx context.Context, dto *models.DepartmentDTO) error
	Update(ctx context.Context, dto *models.DepartmentDTO) error
	Delete(ctx context.Context, dto *models.DelDepartmentDTO) error
}

func (s *DepartmentService) Get(ctx context.Context, dto *models.GetDepartmentsDTO) ([]*models.Department, error) {
	data, err := s.repo.Get(ctx, dto)
	if err != nil {
		return nil, fmt.Errorf("failed to get departments. error: %w", err)
	}
	return data, nil
}

func (s *DepartmentService) GetByID(ctx context.Context, id uuid.UUID) (*models.Department, error) {
	data, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get department by id. error: %w", err)
	}
	return data, nil
}

func (s *DepartmentService) Create(ctx context.Context, dto *models.DepartmentDTO) error {
	dto.Name = strings.TrimSpace(dto.Name)
	if dto.Name == "" {
		return fmt.Errorf("%w: укажите название отдела", models.ErrInvalidInput)
	}
	if err := s.repo.Create(ctx, dto); err != nil {
		return fmt.Errorf("failed to create department. error: %w", err)
	}
	return nil
}

func (s *DepartmentService) Update(ctx context.Context, dto *models.DepartmentDTO) error {
	dto.Name = strings.TrimSpace(dto.Name)
	if dto.Name == "" {
		return fmt.Errorf("%w: укажите название отдела", models.ErrInvalidInput)
	}
	if err := s.repo.Update(ctx, dto); err != nil {
		return fmt.Errorf("failed to update department. error: %w", err)
	}
	return nil
}

func (s *DepartmentService) Delete(ctx context.Context, dto *models.DelDepartmentDTO) error {
	if err := s.repo.Delete(ctx, dto); err != nil {
		return fmt.Errorf("failed to delete department. error: %w", err)
	}
	return nil
}
