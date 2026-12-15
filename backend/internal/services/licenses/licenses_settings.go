package licenses

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

const (
	licenseTaskMaxDaysBefore       = 3650
	licenseTaskMaxTitleRunes       = 200
	licenseTaskMaxDescriptionRunes = 2000
)

// checkSupervisor — настройки авто-задачи меняет только начальник области.
// Тот же предикат, что у напоминаний по приоритету и рассылки: единый
// Casbin-предикат (видит wildcard root), а не SQL-список супервизоров.
func (s *LicenseService) checkSupervisor(ctx context.Context, actorID, realmID uuid.UUID) error {
	if s.access == nil {
		return models.ErrPermissionDenied
	}
	ok, err := s.access.IsRealmSupervisor(ctx, actorID, realmID.String())
	if err != nil {
		return fmt.Errorf("failed to check realm supervisor: %w", err)
	}
	if !ok {
		return models.ErrPermissionDenied
	}
	return nil
}

func (s *LicenseService) GetTaskSettings(ctx context.Context, actorID, realmID uuid.UUID) (*models.LicenseTaskSettings, error) {
	if err := s.checkSupervisor(ctx, actorID, realmID); err != nil {
		return nil, err
	}
	stored, err := s.repo.GetTaskSettings(ctx, realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get license task settings. error: %w", err)
	}
	if stored == nil {
		return models.DefaultLicenseTaskSettings(realmID), nil
	}
	return stored, nil
}

func (s *LicenseService) SaveTaskSettings(ctx context.Context, actorID, realmID uuid.UUID, dto *models.LicenseTaskSettingsDTO) (*models.LicenseTaskSettings, error) {
	if err := s.checkSupervisor(ctx, actorID, realmID); err != nil {
		return nil, err
	}
	if dto.DaysBefore < 0 || dto.DaysBefore > licenseTaskMaxDaysBefore {
		return nil, models.ErrInvalidInput
	}
	if utf8.RuneCountInString(dto.Title) > licenseTaskMaxTitleRunes ||
		utf8.RuneCountInString(dto.Description) > licenseTaskMaxDescriptionRunes {
		return nil, models.ErrInvalidInput
	}
	dto.Priority = strings.TrimSpace(dto.Priority)
	if dto.Priority != "" && !models.Priority(dto.Priority).IsValid() {
		return nil, models.ErrInvalidInput
	}
	if dto.Enabled {
		if dto.CategoryID == nil || *dto.CategoryID == uuid.Nil {
			return nil, models.ErrInvalidInput
		}
		if err := s.validateSettingsCategory(ctx, *dto.CategoryID, realmID); err != nil {
			return nil, err
		}
	}

	existing, err := s.repo.GetTaskSettings(ctx, realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get license task settings. error: %w", err)
	}
	createdBy := actorID
	if existing != nil && existing.CreatedBy != nil {
		// Автор правила сохраняется: от его прав создаются авто-заявки,
		// смена автора молчаливой правкой настроек сломала бы цепочку.
		createdBy = *existing.CreatedBy
	}

	settings := &models.LicenseTaskSettings{
		RealmID:       realmID,
		Enabled:       dto.Enabled,
		DaysBefore:    dto.DaysBefore,
		CategoryID:    dto.CategoryID,
		Priority:      dto.Priority,
		Title:         strings.TrimSpace(dto.Title),
		Description:   strings.TrimSpace(dto.Description),
		SkipAutoRenew: dto.SkipAutoRenew,
		CreatedBy:     &createdBy,
	}
	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		return s.repo.UpsertTaskSettings(ctx, tx, settings)
	})
	if err != nil {
		return nil, fmt.Errorf("failed to save license task settings. error: %w", err)
	}
	return s.repo.GetTaskSettings(ctx, realmID)
}

// validateSettingsCategory проверяет, что категория принадлежит реалму и у
// неё есть группа: без группы TicketService заявку не создаст.
func (s *LicenseService) validateSettingsCategory(ctx context.Context, categoryID, realmID uuid.UUID) error {
	if s.categories == nil {
		return models.ErrInvalidInput
	}
	category, err := s.categories.GetByID(ctx, &models.GetCategoryByIdDTO{ID: categoryID, RealmID: realmID})
	if err != nil {
		return fmt.Errorf("failed to get category. error: %w", err)
	}
	if category.RealmID != realmID || category.GroupID == uuid.Nil {
		return models.ErrInvalidInput
	}
	return nil
}
