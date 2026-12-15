package licenses

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

func (s *LicenseService) Assign(ctx context.Context, dto *models.AssignLicenseDTO) ([]*models.LicenseAssignment, error) {
	license, err := s.repo.GetByID(ctx, &models.GetLicenseByIdDTO{ID: dto.LicenseID, RealmID: dto.RealmID})
	if err != nil {
		return nil, fmt.Errorf("failed to get license. error: %w", err)
	}

	// Держатели: пакетный список (все, кто пользуется лицензией) либо
	// одиночная форма. Валидация — до транзакции, у каждого держателя.
	holders := dto.Holders
	if len(holders) == 0 {
		holders = []models.LicenseHolderInput{{
			HolderUserID: dto.HolderUserID,
			HolderName:   dto.HolderName,
			EquipmentID:  dto.EquipmentID,
		}}
	}
	for i := range holders {
		holders[i].HolderName = strings.TrimSpace(holders[i].HolderName)
		hasHolder := holders[i].HolderUserID != nil && *holders[i].HolderUserID != uuid.Nil
		if !hasHolder && holders[i].HolderName == "" && holders[i].EquipmentID == nil {
			return nil, models.ErrInvalidInput
		}
		if hasHolder && s.users != nil {
			if _, err := s.users.GetByID(ctx, *holders[i].HolderUserID); err != nil {
				if errors.Is(err, models.ErrNotFound) {
					return nil, models.ErrInvalidInput
				}
				return nil, fmt.Errorf("failed to resolve holder user. error: %w", err)
			}
		}
		if holders[i].EquipmentID != nil && s.equipment != nil {
			if _, err := s.equipment.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: *holders[i].EquipmentID, RealmID: dto.RealmID}); err != nil {
				if errors.Is(err, models.ErrNotFound) {
					return nil, models.ErrInvalidInput
				}
				return nil, fmt.Errorf("failed to resolve equipment. error: %w", err)
			}
		}
	}
	if dto.Seats <= 0 {
		dto.Seats = 1
	}
	if dto.AssignedAt != nil && dto.AssignedAt.After(time.Now().UTC()) {
		return nil, models.ErrInvalidInput
	}
	// Площадка выдачи по умолчанию — площадка самой лицензии.
	if dto.SiteID == nil {
		dto.SiteID = license.SiteID
	}

	created := make([]*models.LicenseAssignment, 0, len(holders))
	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		for _, holder := range holders {
			sub := *dto
			sub.HolderUserID = holder.HolderUserID
			sub.HolderName = holder.HolderName
			sub.EquipmentID = holder.EquipmentID
			sub.Holders = nil
			item, txErr := s.repo.Assign(ctx, tx, &sub)
			if txErr != nil {
				return txErr
			}
			created = append(created, item)
			if txErr := s.logActivity(ctx, tx, dto.Actor, license, "assigned", nil, assignmentSnapshot(item)); txErr != nil {
				return txErr
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to assign license seats. error: %w", err)
	}
	return created, nil
}

func (s *LicenseService) ReturnAssignment(ctx context.Context, dto *models.ReturnLicenseDTO) error {
	if dto.ReturnedAt != nil && dto.ReturnedAt.After(time.Now().UTC()) {
		return models.ErrInvalidInput
	}
	licenseID, err := s.repo.GetAssignmentLicenseID(ctx, dto.RealmID, dto.AssignmentID)
	if err != nil {
		return fmt.Errorf("failed to resolve license of assignment. error: %w", err)
	}
	license, err := s.repo.GetByID(ctx, &models.GetLicenseByIdDTO{ID: licenseID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get license. error: %w", err)
	}
	return s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		if err := s.repo.ReturnAssignment(ctx, tx, dto); err != nil {
			return err
		}
		return s.logActivity(ctx, tx, dto.Actor, license, "returned", nil, map[string]any{
			"assignmentId": dto.AssignmentID.String(),
			"comment":      dto.Comment,
		})
	})
}

// TransferAssignment переносит лицензию другому держателю: одна транзакция
// закрывает прежнюю выдачу и открывает новую со ссылкой на неё — цепочка
// переносов видна и по transferred_from_id, и по журналу («transferred»).
func (s *LicenseService) TransferAssignment(ctx context.Context, dto *models.TransferLicenseDTO) (*models.LicenseAssignment, error) {
	old, err := s.repo.GetAssignmentByID(ctx, dto.RealmID, dto.AssignmentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get assignment. error: %w", err)
	}
	if old.ReturnedAt != nil {
		return nil, models.ErrLicenseAssignmentClosed
	}

	dto.HolderName = strings.TrimSpace(dto.HolderName)
	hasHolder := dto.HolderUserID != nil && *dto.HolderUserID != uuid.Nil
	if !hasHolder && dto.HolderName == "" && dto.EquipmentID == nil {
		return nil, models.ErrInvalidInput
	}
	if dto.Seats < 0 {
		return nil, models.ErrInvalidInput
	}
	if dto.TransferredAt != nil && dto.TransferredAt.After(time.Now().UTC()) {
		return nil, models.ErrInvalidInput
	}
	if hasHolder && s.users != nil {
		if _, err := s.users.GetByID(ctx, *dto.HolderUserID); err != nil {
			if errors.Is(err, models.ErrNotFound) {
				return nil, models.ErrInvalidInput
			}
			return nil, fmt.Errorf("failed to resolve holder user. error: %w", err)
		}
	}
	if dto.EquipmentID != nil && s.equipment != nil {
		if _, err := s.equipment.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: *dto.EquipmentID, RealmID: dto.RealmID}); err != nil {
			if errors.Is(err, models.ErrNotFound) {
				return nil, models.ErrInvalidInput
			}
			return nil, fmt.Errorf("failed to resolve equipment. error: %w", err)
		}
	}

	license, err := s.repo.GetByID(ctx, &models.GetLicenseByIdDTO{ID: old.LicenseID, RealmID: dto.RealmID})
	if err != nil {
		return nil, fmt.Errorf("failed to get license. error: %w", err)
	}

	var created *models.LicenseAssignment
	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		var txErr error
		created, txErr = s.repo.TransferAssignment(ctx, tx, dto)
		if txErr != nil {
			return txErr
		}
		return s.logActivity(ctx, tx, dto.Actor, license, "transferred", nil, map[string]any{
			"fromAssignmentId": old.ID.String(),
			"fromHolder":       assignmentHolderLabel(old),
			"toHolder":         assignmentHolderLabel(created),
			"seats":            created.Seats,
			"comment":          dto.Comment,
		})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to transfer license assignment. error: %w", err)
	}
	return created, nil
}

func assignmentHolderLabel(a *models.LicenseAssignment) string {
	if a == nil {
		return "none"
	}
	if a.HolderFullName != "" {
		return a.HolderFullName
	}
	if a.HolderName != "" {
		return a.HolderName
	}
	if a.EquipmentName != "" {
		return a.EquipmentName
	}
	return "none"
}

func (s *LicenseService) GetKeyHistory(ctx context.Context, actorID, realmID, licenseID uuid.UUID) ([]*models.LicenseKeyHistory, error) {
	data, err := s.repo.GetKeyHistory(ctx, realmID, licenseID)
	if err != nil {
		return nil, fmt.Errorf("failed to get license key history. error: %w", err)
	}
	if !s.canSeeKey(ctx, actorID, realmID) {
		for _, h := range data {
			h.OldKey = maskedKeyPlaceholder
			h.NewKey = maskedKeyPlaceholder
		}
	}
	return data, nil
}

// LogKeyReveal записывает в журнал активности факт раскрытия секрета
// пользователем (глаз в UI). Раскрытие доступно только с license:write
// (без него сервер отдаёт маску) — тот же предикат гейтит и журнал: писать
// «показал» может только тот, кому секрет вообще показывали. Значение
// секрета в снапшот не кладётся — только имя поля.
func (s *LicenseService) LogKeyReveal(ctx context.Context, dto *models.LogKeyRevealDTO) error {
	if dto.Actor == nil {
		return models.ErrPermissionDenied
	}
	if dto.Field != "licenseKey" && dto.Field != "password" {
		return models.ErrInvalidInput
	}
	logAction := "key_revealed"
	switch dto.Action {
	case "", "revealed":
	case "copied":
		logAction = "key_copied"
	default:
		return models.ErrInvalidInput
	}
	if !s.canSeeKey(ctx, dto.Actor.ID, dto.RealmID) {
		return models.ErrPermissionDenied
	}
	license, err := s.repo.GetByID(ctx, &models.GetLicenseByIdDTO{ID: dto.LicenseID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get license. error: %w", err)
	}
	return s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		return s.logActivity(ctx, tx, dto.Actor, license, logAction, nil, map[string]any{"field": dto.Field})
	})
}

func (s *LicenseService) GetAssignments(ctx context.Context, realmID, licenseID uuid.UUID) ([]*models.LicenseAssignment, error) {
	data, err := s.repo.GetAssignments(ctx, realmID, licenseID)
	if err != nil {
		return nil, fmt.Errorf("failed to get license assignments. error: %w", err)
	}
	return data, nil
}

func assignmentSnapshot(a *models.LicenseAssignment) map[string]any {
	if a == nil {
		return map[string]any{}
	}
	holder := a.HolderFullName
	if holder == "" {
		holder = a.HolderName
	}
	if holder == "" {
		holder = a.EquipmentName
	}
	if holder == "" {
		holder = "none"
	}
	return map[string]any{
		"assignmentId": a.ID.String(),
		"holder":       holder,
		"seats":        a.Seats,
		"site":         a.SiteName,
		"assignedAt":   a.AssignedAt.UTC().Format(time.RFC3339),
		"comment":      a.Comment,
	}
}
