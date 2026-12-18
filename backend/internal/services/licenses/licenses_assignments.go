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
	if err := s.checkLicenseCategoryAccessForLicense(ctx, actorID(dto.Actor), license); err != nil {
		return nil, err
	}

	// Держатели: пакетный список (все, кто пользуется лицензией) либо
	// одиночная форма. Валидация — до транзакции, у каждого держателя.
	holders := dto.Holders
	if len(holders) == 0 {
		holders = []models.LicenseHolderInput{{
			HolderUserID: dto.HolderUserID,
			HolderName:   dto.HolderName,
			EquipmentID:  dto.EquipmentID,
			DepartmentID: dto.DepartmentID,
		}}
	}
	for i := range holders {
		holders[i].HolderName = strings.TrimSpace(holders[i].HolderName)
		hasHolder := holders[i].HolderUserID != nil && *holders[i].HolderUserID != uuid.Nil
		if !hasHolder && holders[i].HolderName == "" && holders[i].EquipmentID == nil {
			return nil, models.ErrInvalidInput
		}
		if hasHolder && s.users != nil {
			userData, err := s.users.GetByID(ctx, *holders[i].HolderUserID)
			if err != nil {
				if errors.Is(err, models.ErrNotFound) {
					return nil, models.ErrInvalidInput
				}
				return nil, fmt.Errorf("failed to resolve holder user. error: %w", err)
			}
			// Отдел системного держателя: подставляем из его профиля, если в
			// форме отдел не выбран (репозиторий дублирует COALESCE на случай
			// прямого вызова мимо сервиса).
			if holders[i].DepartmentID == nil && userData.DepartmentID != nil {
				if deptID, parseErr := uuid.Parse(*userData.DepartmentID); parseErr == nil {
					holders[i].DepartmentID = &deptID
				}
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
			sub.DepartmentID = holder.DepartmentID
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
	if err := s.checkLicenseCategoryAccessForLicense(ctx, actorID(dto.Actor), license); err != nil {
		return err
	}
	old, err := s.repo.GetAssignmentByID(ctx, dto.RealmID, dto.AssignmentID)
	if err != nil {
		return fmt.Errorf("failed to get assignment. error: %w", err)
	}
	return s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		if err := s.repo.ReturnAssignment(ctx, tx, dto); err != nil {
			return err
		}
		// Снапшот возврата — как у выдачи (держатель/места/площадка), а не только
		// assignmentId: история должна читаться без джойна по строке выдачи.
		// Кто вернул — актор записи журнала, когда — returnedAt.
		newSnap := assignmentSnapshot(old)
		returnedAt := time.Now().UTC()
		if dto.ReturnedAt != nil {
			returnedAt = *dto.ReturnedAt
		}
		newSnap["returnedAt"] = returnedAt.UTC().Format(time.RFC3339)
		newSnap["comment"] = dto.Comment
		return s.logActivity(ctx, tx, dto.Actor, license, "returned", assignmentSnapshot(old), newSnap)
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
	// Отдел нового держателя: из формы; иначе отдел прежней выдачи
	// (репозиторий при системном новом держателе подставит его отдел).
	if dto.DepartmentID == nil {
		dto.DepartmentID = old.DepartmentID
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
	if err := s.checkLicenseCategoryAccessForLicense(ctx, actorID(dto.Actor), license); err != nil {
		return nil, err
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

// resolveHolderPart проверяет ровно один вид держателя части (пользователь,
// свободное имя или оборудование) и возвращает его человекочитаемую подпись
// для журнала. Существование пользователя/единицы — как в Assign.
func (s *LicenseService) resolveHolderPart(ctx context.Context, realmID uuid.UUID, part models.LicenseHolderInput) (string, error) {
	name := strings.TrimSpace(part.HolderName)
	hasUser := part.HolderUserID != nil && *part.HolderUserID != uuid.Nil
	hasEquip := part.EquipmentID != nil && *part.EquipmentID != uuid.Nil
	kinds := 0
	if hasUser {
		kinds++
	}
	if name != "" {
		kinds++
	}
	if hasEquip {
		kinds++
	}
	if kinds != 1 {
		return "", models.ErrInvalidInput
	}
	if hasUser {
		if s.users == nil {
			return "", models.ErrInvalidInput
		}
		user, err := s.users.GetByID(ctx, *part.HolderUserID)
		if err != nil {
			if errors.Is(err, models.ErrNotFound) {
				return "", models.ErrInvalidInput
			}
			return "", fmt.Errorf("failed to resolve holder user. error: %w", err)
		}
		label := models.PersonName(user.LastName, user.FirstName)
		if label == "" {
			label = user.Username
		}
		return label, nil
	}
	if hasEquip {
		if s.equipment == nil {
			return "", models.ErrInvalidInput
		}
		unit, err := s.equipment.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: *part.EquipmentID, RealmID: realmID})
		if err != nil {
			if errors.Is(err, models.ErrNotFound) {
				return "", models.ErrInvalidInput
			}
			return "", fmt.Errorf("failed to resolve equipment. error: %w", err)
		}
		return unit.Name, nil
	}
	return name, nil
}

// loadFreeAssignment грузит выдачу для link/split: открытую, именно свободную
// (импорт не разрешил держателя), принадлежащую лицензии из DTO.
func (s *LicenseService) loadFreeAssignment(ctx context.Context, realmID, licenseID, assignmentID uuid.UUID) (*models.LicenseAssignment, *models.License, error) {
	assignment, err := s.repo.GetAssignmentByID(ctx, realmID, assignmentID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get license assignment. error: %w", err)
	}
	if assignment.LicenseID != licenseID {
		return nil, nil, models.ErrNotFound
	}
	if assignment.ReturnedAt != nil {
		return nil, nil, models.ErrLicenseAssignmentClosed
	}
	if assignment.HolderUserID != nil || strings.TrimSpace(assignment.HolderName) == "" {
		return nil, nil, models.ErrInvalidInput
	}
	license, err := s.repo.GetByID(ctx, &models.GetLicenseByIdDTO{ID: licenseID, RealmID: realmID})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get license. error: %w", err)
	}
	return assignment, license, nil
}

// LinkHolder привязывает свободную выдачу (импорт не разрешил держателя)
// к сотруднику или оборудованию: заданное поле ставится, свободное имя
// очищается. Ручные выдачи диалогом выдачи привязываются сразу и сюда не попадают.
func (s *LicenseService) LinkHolder(ctx context.Context, dto *models.LinkLicenseHolderDTO) error {
	if dto.Actor == nil {
		return models.ErrPermissionDenied
	}
	hasUser := dto.HolderUserID != nil && *dto.HolderUserID != uuid.Nil
	hasEquip := dto.EquipmentID != nil && *dto.EquipmentID != uuid.Nil
	if hasUser == hasEquip {
		return models.ErrInvalidInput
	}
	previous, license, err := s.loadFreeAssignment(ctx, dto.RealmID, dto.LicenseID, dto.AssignmentID)
	if err != nil {
		return err
	}
	if err := s.checkLicenseCategoryAccessForLicense(ctx, actorID(dto.Actor), license); err != nil {
		return err
	}
	label, err := s.resolveHolderPart(ctx, dto.RealmID, models.LicenseHolderInput{
		HolderUserID: dto.HolderUserID,
		EquipmentID:  dto.EquipmentID,
	})
	if err != nil {
		return err
	}
	return s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		if err := s.repo.LinkHolder(ctx, tx, dto.RealmID, dto.AssignmentID, dto.HolderUserID, dto.EquipmentID); err != nil {
			return err
		}
		kind := "device"
		if hasUser {
			kind = "employee"
		}
		return s.logActivity(ctx, tx, dto.Actor, license, "holder_linked", assignmentSnapshot(previous), map[string]any{"holder": label, "kind": kind})
	})
}

// SplitAssignment разбивает одну свободную выдачу (несколько людей в одной
// ячейке импорта) на несколько: по одному месту на часть, с проверкой лимита
// в репозитории под блокировкой лицензии.
func (s *LicenseService) SplitAssignment(ctx context.Context, dto *models.SplitLicenseAssignmentDTO) ([]*models.LicenseAssignment, error) {
	if dto.Actor == nil {
		return nil, models.ErrPermissionDenied
	}
	if len(dto.Parts) < 2 {
		return nil, models.ErrInvalidInput
	}
	previous, license, err := s.loadFreeAssignment(ctx, dto.RealmID, dto.LicenseID, dto.AssignmentID)
	if err != nil {
		return nil, err
	}
	if err := s.checkLicenseCategoryAccessForLicense(ctx, actorID(dto.Actor), license); err != nil {
		return nil, err
	}
	labels := make([]string, len(dto.Parts))
	parts := make([]models.LicenseHolderInput, len(dto.Parts))
	for i, part := range dto.Parts {
		part.HolderName = strings.TrimSpace(part.HolderName)
		label, err := s.resolveHolderPart(ctx, dto.RealmID, part)
		if err != nil {
			return nil, err
		}
		// Отдел части: из формы; иначе отдел разделяемой выдачи.
		if part.DepartmentID == nil {
			part.DepartmentID = previous.DepartmentID
		}
		labels[i] = label
		parts[i] = part
	}

	var created []*models.LicenseAssignment
	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		var txErr error
		created, txErr = s.repo.SplitAssignment(ctx, tx, dto.RealmID, dto.LicenseID, dto.AssignmentID, &dto.Actor.ID, parts)
		if txErr != nil {
			return txErr
		}
		return s.logActivity(ctx, tx, dto.Actor, license, "split", assignmentSnapshot(previous), map[string]any{"holders": strings.Join(labels, ", ")})
	})
	if err != nil {
		return nil, fmt.Errorf("failed to split license assignment. error: %w", err)
	}
	return created, nil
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
	if dto.Field != "licenseKey" && dto.Field != "password" && dto.Field != "cardKey" {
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
	department := a.DepartmentName
	if department == "" {
		department = "none"
	}
	return map[string]any{
		"department":   department,
		"assignmentId": a.ID.String(),
		"holder":       holder,
		"seats":        a.Seats,
		"site":         a.SiteName,
		"assignedAt":   a.AssignedAt.UTC().Format(time.RFC3339),
		"comment":      a.Comment,
	}
}
