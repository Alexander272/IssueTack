package licenses

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

func (s *LicenseService) Get(ctx context.Context, actorID uuid.UUID, filter *models.LicenseFilter) ([]*models.License, int, error) {
	if err := s.applyCategoryScope(ctx, actorID, filter); err != nil {
		return nil, 0, err
	}
	data, total, err := s.repo.Get(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get licenses. error: %w", err)
	}
	for _, item := range data {
		attachHolderRefs(item)
	}
	if !s.canSeeKey(ctx, actorID, filter.RealmID) {
		maskLicenses(data)
	}
	return data, total, nil
}

func (s *LicenseService) GetByID(ctx context.Context, actorID uuid.UUID, req *models.GetLicenseByIdDTO) (*models.License, error) {
	data, err := s.repo.GetByID(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get license by id. error: %w", err)
	}
	if data.CategoryID != nil {
		ok, err := s.categoryAccessAllowed(ctx, actorID, data.RealmID, *data.CategoryID, false)
		if err != nil || !ok {
			return nil, models.ErrPermissionDenied
		}
	}
	attachHolderRefs(data)
	if !s.canSeeKey(ctx, actorID, req.RealmID) {
		maskLicenseKey(data)
	}
	return data, nil
}

func (s *LicenseService) GetHints(ctx context.Context, realmID uuid.UUID) (*models.LicenseHints, error) {
	vendors, err := s.repo.GetVendors(ctx, realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get license vendors. error: %w", err)
	}
	versions, err := s.repo.GetVersions(ctx, realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get license versions. error: %w", err)
	}
	shops, err := s.repo.GetShops(ctx, realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get license shops. error: %w", err)
	}
	return &models.LicenseHints{Vendors: vendors, Versions: versions, Shops: shops}, nil
}

// GetHolders — держатели с открытыми выдачами лицензий (сотрудники и
// устройства) для мультиселектов фильтров реестра, со скоупом категорий актора.
func (s *LicenseService) GetHolders(ctx context.Context, actorID uuid.UUID, realmID uuid.UUID) (*models.LicenseHolders, error) {
	filter := &models.LicenseFilter{RealmID: realmID}
	if err := s.applyCategoryScope(ctx, actorID, filter); err != nil {
		return nil, err
	}
	data, err := s.repo.GetHolders(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to get license holders. error: %w", err)
	}
	return data, nil
}

func (s *LicenseService) GetStats(ctx context.Context, actorID uuid.UUID, filter *models.LicenseFilter) (*models.LicenseStats, error) {
	if err := s.applyCategoryScope(ctx, actorID, filter); err != nil {
		return nil, err
	}
	data, err := s.repo.GetStats(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to get license stats. error: %w", err)
	}
	return data, nil
}

func (s *LicenseService) GetCategories(ctx context.Context, realmID uuid.UUID) ([]*models.LicenseCategory, error) {
	data, err := s.repo.GetCategories(ctx, realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get license categories. error: %w", err)
	}
	return data, nil
}

// checkCategoryNameUnique — имя категории в реалме уникально без учёта регистра
// (страхует уникальный индекс БД человекочитаемой ошибкой входа).
func (s *LicenseService) checkCategoryNameUnique(ctx context.Context, realmID uuid.UUID, name string, excludeID *uuid.UUID) error {
	existing, err := s.repo.GetCategories(ctx, realmID)
	if err != nil {
		return fmt.Errorf("failed to get license categories. error: %w", err)
	}
	for _, item := range existing {
		if excludeID != nil && item.ID == *excludeID {
			continue
		}
		if strings.EqualFold(item.Name, name) {
			return models.ErrInvalidInput
		}
	}
	return nil
}

func (s *LicenseService) CreateCategory(ctx context.Context, actorID uuid.UUID, dto *models.LicenseCategoryDTO) (*models.LicenseCategory, error) {
	// Справочник ведёт только начальник реалма и выше — как настройки продления.
	if err := s.checkSupervisor(ctx, actorID, dto.RealmID); err != nil {
		return nil, err
	}
	dto.Name = strings.TrimSpace(dto.Name)
	if dto.Name == "" {
		return nil, models.ErrInvalidInput
	}
	if err := s.checkCategoryNameUnique(ctx, dto.RealmID, dto.Name, nil); err != nil {
		return nil, err
	}
	created, err := s.repo.CreateCategory(ctx, dto)
	if err != nil {
		return nil, fmt.Errorf("failed to create license category. error: %w", err)
	}
	return created, nil
}

func (s *LicenseService) UpdateCategory(ctx context.Context, actorID uuid.UUID, dto *models.LicenseCategoryDTO) (*models.LicenseCategory, error) {
	if err := s.checkSupervisor(ctx, actorID, dto.RealmID); err != nil {
		return nil, err
	}
	if dto.ID == nil {
		return nil, models.ErrInvalidInput
	}
	dto.Name = strings.TrimSpace(dto.Name)
	if dto.Name == "" {
		return nil, models.ErrInvalidInput
	}
	if err := s.checkCategoryNameUnique(ctx, dto.RealmID, dto.Name, dto.ID); err != nil {
		return nil, err
	}
	updated, err := s.repo.UpdateCategory(ctx, dto)
	if err != nil {
		return nil, fmt.Errorf("failed to update license category. error: %w", err)
	}
	return updated, nil
}

func (s *LicenseService) DeleteCategory(ctx context.Context, actorID, realmID, id uuid.UUID) error {
	if err := s.checkSupervisor(ctx, actorID, realmID); err != nil {
		return err
	}
	if err := s.repo.DeleteCategory(ctx, realmID, id); err != nil {
		return fmt.Errorf("failed to delete license category. error: %w", err)
	}
	return nil
}

// validateLicenseCategory нормализует пустой uuid в отсутствие категории и
// проверяет, что указанная категория существует в том же реалме.
func (s *LicenseService) validateLicenseCategory(ctx context.Context, dto *models.LicenseDTO) error {
	if dto.CategoryID == nil {
		return nil
	}
	if *dto.CategoryID == uuid.Nil {
		dto.CategoryID = nil
		return nil
	}
	if _, err := s.repo.GetCategoryByID(ctx, dto.RealmID, *dto.CategoryID); err != nil {
		return models.ErrInvalidInput
	}
	return nil
}

// normalizeDates валидирует и нормализует даты/цену DTO in-place.
func normalizeDates(dto *models.LicenseDTO) error {
	var err error
	if dto.PurchaseDate, err = parseLicenseDate(dto.PurchaseDate); err != nil {
		return err
	}
	if dto.ActivationDate, err = parseLicenseDate(dto.ActivationDate); err != nil {
		return err
	}
	if dto.ExpiresAt, err = parseLicenseDate(dto.ExpiresAt); err != nil {
		return err
	}
	if dto.PurchaseDate != nil && dto.ExpiresAt != nil && *dto.ExpiresAt < *dto.PurchaseDate {
		return models.ErrInvalidInput
	}
	// Активация — между покупкой и окончанием.
	if dto.ActivationDate != nil && dto.PurchaseDate != nil && *dto.ActivationDate < *dto.PurchaseDate {
		return models.ErrInvalidInput
	}
	if dto.ActivationDate != nil && dto.ExpiresAt != nil && *dto.ExpiresAt < *dto.ActivationDate {
		return models.ErrInvalidInput
	}
	return nil
}

// applyTermMonths разрешает эффективный срок действия и выставляет ExpiresAt:
// TermMonths из DTO (nil — не менять/нет срока, 0 — сбросить, >0 — новый срок),
// при nil в DTO на правке — прежний срок карточки. Срок задан и активация есть:
// ExpiresAt = активация + срок (клиентское значение при этом игнорируется).
// Срок задан без активации: ExpiresAt пуст — лицензия ещё не активирована,
// а не бессрочная (статус pending).
func applyTermMonths(dto *models.LicenseDTO, previous *models.License) error {
	var term *int
	switch {
	case dto.TermMonths != nil && *dto.TermMonths < 0:
		return models.ErrInvalidInput
	case dto.TermMonths != nil && *dto.TermMonths == 0:
		term = nil
	case dto.TermMonths != nil:
		v := *dto.TermMonths
		term = &v
	case previous != nil && previous.TermMonths != nil:
		v := *previous.TermMonths
		term = &v
	}
	dto.TermMonths = term
	if term == nil {
		return nil
	}
	activation, err := parseLicenseDate(dto.ActivationDate)
	if err != nil {
		return err
	}
	dto.ActivationDate = activation
	if activation == nil {
		dto.ExpiresAt = nil
		return nil
	}
	t, err := time.Parse("2006-01-02", *activation)
	if err != nil {
		return models.ErrInvalidInput
	}
	computed := t.AddDate(0, *term, 0).Format("2006-01-02")
	dto.ExpiresAt = &computed
	return nil
}

// trimLicenseFields приводит текстовые реквизиты из Excel-реестра к виду
// без краевых пробелов (пустые строки остаются пустыми: колонки NOT NULL DEFAULT ”).
func trimLicenseFields(dto *models.LicenseDTO) {
	dto.ExternalID = strings.TrimSpace(dto.ExternalID)
	dto.Version = strings.TrimSpace(dto.Version)
	dto.Edition = strings.TrimSpace(dto.Edition)
	dto.Login = strings.TrimSpace(dto.Login)
	dto.Shop = strings.TrimSpace(dto.Shop)
	dto.OrderNumber = strings.TrimSpace(dto.OrderNumber)
}

func (s *LicenseService) Create(ctx context.Context, dto *models.LicenseDTO) (*models.License, error) {
	dto.Name = strings.TrimSpace(dto.Name)
	trimLicenseFields(dto)
	if dto.Name == "" {
		return nil, models.ErrInvalidInput
	}
	if dto.TotalSeats < 0 {
		return nil, models.ErrInvalidInput
	}
	if err := s.validateLicenseCategory(ctx, dto); err != nil {
		return nil, err
	}
	if dto.CategoryID != nil {
		ok, err := s.categoryAccessAllowed(ctx, actorID(dto.Actor), dto.RealmID, *dto.CategoryID, true)
		if err != nil || !ok {
			return nil, models.ErrPermissionDenied
		}
	}
	if err := applyTermMonths(dto, nil); err != nil {
		return nil, err
	}
	if err := normalizeDates(dto); err != nil {
		return nil, err
	}
	if dto.CreatedBy == nil {
		id := actorID(dto.Actor)
		dto.CreatedBy = &id
	}

	var created *models.License
	err := s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		var txErr error
		created, txErr = s.repo.Create(ctx, tx, dto)
		if txErr != nil {
			return txErr
		}
		return s.logActivity(ctx, tx, dto.Actor, created, "created", nil, licenseSnapshot(created))
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create license. error: %w", err)
	}
	return created, nil
}

func (s *LicenseService) Update(ctx context.Context, dto *models.LicenseDTO) (*models.License, error) {
	if dto.ID == nil {
		return nil, models.ErrInvalidInput
	}
	dto.Name = strings.TrimSpace(dto.Name)
	trimLicenseFields(dto)
	if dto.Name == "" {
		return nil, models.ErrInvalidInput
	}
	if dto.TotalSeats < 0 {
		return nil, models.ErrInvalidInput
	}
	if len(strings.TrimSpace(dto.KeyChangeReason)) > 200 {
		return nil, models.ErrInvalidInput
	}

	previous, err := s.repo.GetByID(ctx, &models.GetLicenseByIdDTO{ID: *dto.ID, RealmID: dto.RealmID})
	if err != nil {
		return nil, fmt.Errorf("failed to get license. error: %w", err)
	}
	if err := s.validateLicenseCategory(ctx, dto); err != nil {
		return nil, err
	}
	if dto.CategoryID != nil {
		ok, err := s.categoryAccessAllowed(ctx, actorID(dto.Actor), dto.RealmID, *dto.CategoryID, true)
		if err != nil || !ok {
			return nil, models.ErrPermissionDenied
		}
	}
	// Срок/дату окончания разрешаем от прежней карточки до валидации дат:
	// сдвиг активации должен пересчитать ExpiresAt ещё до проверки порядка дат.
	if err := applyTermMonths(dto, previous); err != nil {
		return nil, err
	}
	if err := normalizeDates(dto); err != nil {
		return nil, err
	}
	// Пустой/видимый-маской ключ из формы = «не менять»: ключ мог быть
	// скрыт от редактора (нет license:write на чтении... но правка идёт под
	// write; тем не менее форма при masked-ответе присылает пусто).
	if dto.LicenseKey == "" || dto.LicenseKey == maskedKeyPlaceholder {
		dto.LicenseKey = previous.LicenseKey
	}
	if dto.Password == "" || dto.Password == maskedKeyPlaceholder {
		dto.Password = previous.Password
	}
	if dto.CardKey == "" || dto.CardKey == maskedKeyPlaceholder {
		dto.CardKey = previous.CardKey
	}
	if dto.RenewalTaskEnabled == nil {
		dto.RenewalTaskEnabled = &previous.RenewalTaskEnabled
	}
	// Урезать места ниже уже выданных нельзя — иначе учёт расходится с фактом.
	if dto.TotalSeats > 0 && previous.UsedSeats > dto.TotalSeats {
		return nil, models.ErrLicenseSeatsExceeded
	}

	var updated *models.License
	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		var txErr error
		updated, txErr = s.repo.Update(ctx, tx, dto)
		if txErr != nil {
			return txErr
		}
		// При продлении ключ может смениться — прежнее значение фиксируем в
		// истории ключей в той же транзакции (журнал ключ не содержит).
		if dto.LicenseKey != previous.LicenseKey {
			changedBy := actorID(dto.Actor)
			// Причина пока фиксированная: форма её не спрашивает, но поле в DTO
			// и колонка уже есть — вернётся вместе с полем, когда понадобится.
			reasonText := strings.TrimSpace(dto.KeyChangeReason)
			if reasonText == "" {
				reasonText = "Продление"
			}
			reason := &reasonText
			if err := s.repo.CreateKeyHistory(ctx, tx, &models.LicenseKeyHistory{
				RealmID: dto.RealmID, LicenseID: *dto.ID,
				OldKey: previous.LicenseKey, NewKey: dto.LicenseKey, Reason: reason,
				ChangedBy: &changedBy,
			}); err != nil {
				return err
			}
		}
		return s.logActivity(ctx, tx, dto.Actor, updated, "updated", licenseSnapshot(previous), licenseSnapshot(updated))
	})
	if err != nil {
		return nil, fmt.Errorf("failed to update license. error: %w", err)
	}
	return updated, nil
}

func (s *LicenseService) Delete(ctx context.Context, dto *models.DelLicenseDTO) error {
	previous, err := s.repo.GetByID(ctx, &models.GetLicenseByIdDTO{ID: dto.ID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get license. error: %w", err)
	}
	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		if err := s.logActivity(ctx, tx, dto.Actor, previous, "deleted", licenseSnapshot(previous), nil); err != nil {
			return err
		}
		// Вложения: записи — в той же транзакции, файлы с диска — только после коммита.
		if s.attachments != nil {
			if err := s.attachments.DeleteByEntity(ctx, tx, "license", dto.ID); err != nil {
				return err
			}
		}
		return s.repo.Delete(ctx, dto)
	})
	if err == nil && s.attachments != nil {
		s.attachments.RemoveEntityDir("license", dto.ID)
	}
	return err
}
