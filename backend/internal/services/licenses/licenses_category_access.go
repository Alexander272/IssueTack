package licenses

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// isRealmSupervisorUser — предикат супервайзера реалма (тот же, что у
// настроек и грантов доступа по категориям). s.access == nil — не
// супервайзор (проверка не падает).
func (s *LicenseService) isRealmSupervisorUser(ctx context.Context, actorID, realmID uuid.UUID) (bool, error) {
	if s.access == nil {
		return false, nil
	}
	return s.access.IsRealmSupervisor(ctx, actorID, realmID.String())
}

// applyCategoryScope — для Get/GetStats: если актёр не супервайзер,
// вычисляет скоуп категорий, доступных актёру (публичные + категории
// с can_read) и кладёт его в filter.CategoryScopeIDs (даже пустой, но не
// nil). Супервайзор — скоуп не трогает.
func (s *LicenseService) applyCategoryScope(ctx context.Context, actorID uuid.UUID, filter *models.LicenseFilter) error {
	if filter == nil {
		return nil
	}
	sup, err := s.isRealmSupervisorUser(ctx, actorID, filter.RealmID)
	if err != nil {
		return fmt.Errorf("failed to check realm supervisor: %w", err)
	}
	if sup {
		return nil
	}
	scope, err := s.repo.GetCategoryAccessScope(ctx, filter.RealmID, actorID)
	if err != nil {
		return fmt.Errorf("failed to get category access scope. error: %w", err)
	}
	if scope == nil {
		scope = []uuid.UUID{}
	}
	filter.CategoryScopeIDs = scope
	return nil
}

// categoryAccessAllowed — доступ актёра к категории (флаг canWrite).
// Супервайзор обходит гранты; категория без строки в license_categories
// — false (fail-closed).
func (s *LicenseService) categoryAccessAllowed(ctx context.Context, actorID, realmID, categoryID uuid.UUID, canWrite bool) (bool, error) {
	sup, err := s.isRealmSupervisorUser(ctx, actorID, realmID)
	if err != nil {
		return false, err
	}
	if sup {
		return true, nil
	}
	return s.repo.CanAccessLicenseCategory(ctx, realmID, actorID, categoryID, canWrite)
}

// checkLicenseCategoryAccessForLicense — для операций над лицензией с
// категорией: нужен can_read по категории для актёра операции
// (actorID == uuid.Nil — проверка пропускается).
func (s *LicenseService) checkLicenseCategoryAccessForLicense(ctx context.Context, actorID uuid.UUID, license *models.License) error {
	if license == nil || license.CategoryID == nil || actorID == uuid.Nil {
		return nil
	}
	ok, err := s.categoryAccessAllowed(ctx, actorID, license.RealmID, *license.CategoryID, false)
	if err != nil || !ok {
		return models.ErrPermissionDenied
	}
	return nil
}

// ListCategoryAccess — все гранты реалма (чтение каталога — доступна
// начальнику реалма, как мутации грантов).
func (s *LicenseService) ListCategoryAccess(ctx context.Context, actorID uuid.UUID, realmID uuid.UUID) ([]*models.LicenseCategoryAccess, error) {
	if err := s.checkSupervisor(ctx, actorID, realmID); err != nil {
		return nil, err
	}
	data, err := s.repo.ListCategoryAccess(ctx, realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to list category access. error: %w", err)
	}
	return data, nil
}

// SetCategoryAccess — upsert гранта доступа (категории + субъект + права).
// Если переданы can_read=false и can_write=false — запись автоматически
// удаляется, и категория становится публичной (доступна всем с license:read).
// Это исправляет баг, когда upsert с false/false оставлял «мёртвую» запись,
// из-за которой категория скрывалась от всех кроме супервайзеров.
func (s *LicenseService) SetCategoryAccess(ctx context.Context, actorID uuid.UUID, dto *models.LicenseCategoryAccessDTO) (*models.LicenseCategoryAccess, error) {
	if err := s.checkSupervisor(ctx, actorID, dto.RealmID); err != nil {
		return nil, err
	}
	if dto.CategoryID == uuid.Nil ||
		(dto.SubjectType != models.LicenseAccessSubjectGroup && dto.SubjectType != models.LicenseAccessSubjectUser) ||
		dto.SubjectID == uuid.Nil {
		return nil, models.ErrInvalidInput
	}

	// ФИКС: если оба флага false — удаляем запись, чтобы категория стала публичной.
	// Раньше upsert с false/false оставлял строку с can_read=false, что делало
	// категорию невидимой для обычных пользователей (fail-closed наоборот).
	if !dto.CanRead && !dto.CanWrite {
		if err := s.repo.DeleteCategoryAccessBySubject(ctx, dto.RealmID, dto.CategoryID, dto.SubjectID, dto.SubjectType); err != nil {
			return nil, fmt.Errorf("failed to delete category access: %w", err)
		}
		// Категория теперь без grant-ов → публичная (видны всем с license:read)
		return nil, nil
	}

	created, err := s.repo.UpsertCategoryAccess(ctx, dto)
	if err != nil {
		return nil, fmt.Errorf("failed to set category access. error: %w", err)
	}
	return created, nil
}

// DeleteCategoryAccess — удаление гранта доступа.
func (s *LicenseService) DeleteCategoryAccess(ctx context.Context, actorID uuid.UUID, realmID uuid.UUID, id uuid.UUID) error {
	if err := s.checkSupervisor(ctx, actorID, realmID); err != nil {
		return err
	}
	if err := s.repo.DeleteCategoryAccess(ctx, id); err != nil {
		return fmt.Errorf("failed to delete category access. error: %w", err)
	}
	return nil
}
