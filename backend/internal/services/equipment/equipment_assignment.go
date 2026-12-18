package equipment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/google/uuid"
)

// Assign выдаёт единицу (или комплект) держателю. Выдача пропагируется на весь
// состав. Если кто-то из состава уже выдан другому держателю — конфликт (обход
// только через force). Место выдача не меняет: пустые «Площадка»/«Локация» в теле
// означают «единица не переезжает», а явно указанное место важнее.
func (s *EquipmentService) Assign(ctx context.Context, dto *models.AssignEquipmentDTO) error {
	root, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: dto.ID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get equipment. error: %w", err)
	}
	if err := ensureNotQuantity(root); err != nil {
		return err
	}
	if root.Status == models.EquipmentStatusWrittenOff {
		return models.ErrEquipmentNotAssignable
	}

	// Дата выдачи: из формы приходит точный момент (datetime-local), по
	// умолчанию — сейчас. На будущее задать нельзя: проверка до транзакции,
	// чтобы не занимать её при отказе. Прошлое разрешено — акт оформляют
	// позже факта.
	assignedAt := time.Now()
	if dto.AssignedAt != nil {
		if dto.AssignedAt.After(assignedAt) {
			return models.ErrEquipmentAssignDateInFuture
		}
		assignedAt = *dto.AssignedAt
	}

	// Срок возврата: необязателен (выдают и бессрочно), но не может быть раньше
	// выдачи — иначе напоминание придёт сразу же. Проверка до транзакции.
	if dto.ReturnDueAt != nil && dto.ReturnDueAt.Before(assignedAt) {
		return models.ErrEquipmentReturnDueBeforeAssign
	}

	// Место — реквизит единицы («где она лежит»), а не часть выдачи: пустые
	// «Площадка»/«Локация» в диалоге означают «единица не переезжает». Раньше они
	// затирали место (SetHolderAndStatus записывал nil), и вместе с местом пропадала
	// подпись площадки в снимке события и в акте. Явно указанное место по-прежнему
	// важнее: единицу могут выдать сразу на другой объект.
	if !hasHolder(dto) && placeAbsent(dto.SiteID, dto.LocationID) {
		return models.ErrEquipmentNoHoldersOrLocation
	}
	if placeAbsent(dto.SiteID, dto.LocationID) {
		dto.SiteID, dto.LocationID = root.SiteID, root.LocationID
	}
	// Снимок события хранит название расположения: id в JSON исторических
	// записей фронт не читает, а переименование справочника не должно менять
	// прошлое.
	locationName, err := s.resolveLocation(ctx, dto.SiteID, dto.LocationID)
	if err != nil {
		return err
	}

	affected, err := s.collectSubtree(ctx, dto.RealmID, dto.ID)
	if err != nil {
		return fmt.Errorf("failed to collect equipment subtree. error: %w", err)
	}

	// Подписи для снимка события резолвятся до транзакции: ссылки наши же, транзакция
	// их не меняет, а внутри цикла они одинаковы для всего состава.
	holderFullName, siteName, err := s.resolveAssignmentLabels(ctx, dto.UserID, dto.SiteID)
	if err != nil {
		return err
	}

	for _, eq := range affected {
		open, err := s.repo.GetOpenAssignment(ctx, eq.ID)
		if err != nil && !errors.Is(err, models.ErrNotFound) {
			return fmt.Errorf("failed to get open assignment. error: %w", err)
		}
		if conflictsWith(open, dto) && !dto.Force {
			return models.ErrEquipmentAssigned
		}
	}

	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		opID := uuid.New()
		// Реальное время переоформления: им закрывается прежняя открытая выдача.
		// Новая запись получает assignedAt (момент из формы). При переоформлении
		// задним числом интервалы могут накладываться — осознанный компромисс:
		// закрывать чужую выдачу в прошлом хуже.
		now := time.Now()
		actorID := models.ActorID(dto.Actor)

		for _, eq := range affected {
			open, err := s.repo.GetOpenAssignment(ctx, eq.ID)
			if err != nil && !errors.Is(err, models.ErrNotFound) {
				return fmt.Errorf("failed to get open assignment. error: %w", err)
			}
			// Прежняя открытая выдача закрывается этой же операцией — событие
			// ссылается на неё (closed_assignment_id), поэтому лента истории
			// знает, что прежний период закрыт именно этой выдачей, а не
			// отдельной операцией.
			var closedID *uuid.UUID
			if err == nil {
				closedID = &open.ID
				if err := s.repo.CloseAssignment(ctx, tx, open.ID, now, ""); err != nil {
					return fmt.Errorf("failed to close assignment. error: %w", err)
				}
			}

			assignment := &models.EquipmentAssignment{
				ID:          uuid.New(),
				EquipmentID: eq.ID,
				UserID:      dto.UserID,
				HolderName:  dto.HolderName,
				// DepartmentID: nil при системном держателе repo подставит его отдел.
				DepartmentID: dto.DepartmentID,
				SiteID:       dto.SiteID,
				LocationID:   dto.LocationID,
				AssignedAt:   assignedAt,
				ReturnDueAt:  dto.ReturnDueAt,
				AssignedBy:   actorID,
				Comment:      dto.Comment,
			}
			if err := s.repo.CreateAssignment(ctx, tx, assignment); err != nil {
				return fmt.Errorf("failed to create assignment. error: %w", err)
			}

			if err := s.repo.SetHolderAndStatus(ctx, tx, &models.EquipmentHolderDTO{
				ID: eq.ID, UserID: dto.UserID, HolderName: dto.HolderName,
				SiteID: dto.SiteID, LocationID: dto.LocationID, Status: models.EquipmentStatusInUse,
			}); err != nil {
				return fmt.Errorf("failed to set holder. error: %w", err)
			}
			if err := s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
				EquipmentID: eq.ID, EventType: models.EquipmentEventAssigned, OperationID: opID,
				NewValue: assignmentJSON(dto, holderFullName, siteName, locationName), UserID: actorID, Comment: dto.Comment,
				// Явная связь со строкой выдачи: событие открыло её (assignment_id)
				// и, если была прежняя выдача, закрыло её (closed_assignment_id).
				// Лента истории соединяет их по этим ссылкам — момент выдачи из
				// формы и момент записи в журнал не обязаны совпадать.
				AssignmentID:       &assignment.ID,
				ClosedAssignmentID: closedID,
			}); err != nil {
				return fmt.Errorf("failed to create event. error: %w", err)
			}
		}

		if dto.SkipAct {
			return nil
		}
		// Снимок получателя для акта: приходит из формы (recipientName) — у неё
		// уже есть ФИО. Fallback на свободное holderName оставлен для клиентов,
		// которые ещё не шлют recipientName.
		recipientName := dto.RecipientName
		if recipientName == nil {
			recipientName = dto.HolderName
		}
		return s.createActTx(ctx, tx, &models.EquipmentActDTO{
			RealmID:                 dto.RealmID,
			KitEquipmentID:          &dto.ID,
			RecipientUserID:         dto.UserID,
			RecipientName:           recipientName,
			RecipientDepartmentName: dto.RecipientDepartmentName,
			SiteID:                  dto.SiteID,
			LocationID:              dto.LocationID,
			LocationName:            locationName,
			Comment:                 dto.Comment,
			IssuedAt:                &assignedAt,
			Actor:                   dto.Actor,
		}, affected)
	})
	if err != nil {
		return err
	}

	// Автоматические задачи после выдачи — после коммита: заявка ссылается на
	// единицу уже с новым держателем, и её сбой не откатывает выдачу.
	if !dto.SkipOperationTasks {
		s.runOperationTasks(ctx, erpAssign, dto.ID, dto.RealmID, dto.Actor)
	}

	// Выдача закрывает открытое размещение на месте: единица перестаёт быть
	// «установленной» по ветке ввода в эксплуатацию — install-цепочки
	// отменяются по предикату (по другой оси — комплект/хост — не трогаются).
	// Потерянную отмену доводит симметричный reconcile-проход.
	for _, eq := range affected {
		s.cancelPeriodicOnRemoval(ctx, eq.ID, dto.RealmID, false)
	}

	// Автостарт периодической задачи — после коммита выдачи, best-effort: сбой
	// не откатывает выдачу, но и не должен терять факт (заявка будет создана
	// следующим тиком планировщика, если старт не заводился).
	if s.periodicStarter != nil {
		if err := s.periodicStarter.StartPeriodicTasksForAssignment(ctx, dto.ID, dto.RealmID, assignedAt); err != nil {
			error_bot.BestEffort("failed to start equipment periodic task", err, map[string]string{
				"equipment_id": dto.ID.String(),
			})
		}
	}
	return nil
}

// Unassign снимает выдачу с единицы и её состава, возвращая на хранение.
func (s *EquipmentService) Unassign(ctx context.Context, dto *models.UnassignEquipmentDTO) error {
	root, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: dto.ID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get equipment. error: %w", err)
	}
	if err := ensureNotQuantity(root); err != nil {
		return err
	}
	if root.Status == models.EquipmentStatusWrittenOff {
		return models.ErrEquipmentNotAssignable
	}

	// Место возврата: явное из тела > «дом» единицы (место последнего периода без
	// держателя) > её текущее место. Возврат ставит единицу туда, откуда её выдали,
	// а не в кабинет держателя: место — реквизит единицы, с держателем оно не
	// приезжает и не уезжает. Дом ищем у корня и ставим всему составу — выдача тоже
	// пропагируется одним местом. Место всё же придётся указать (EQ008), если у
	// единицы его нет вообще: без держателя и без места она перестанет быть учтена,
	// а инвариант «держатель или место» держит CHECK в equipment_assignments.
	siteID, locationID := dto.SiteID, dto.LocationID
	if placeAbsent(siteID, locationID) {
		storedSiteID, storedLocationID, err := s.repo.GetLastStoredPlace(ctx, dto.ID)
		switch {
		case err == nil:
			siteID, locationID = storedSiteID, storedLocationID
		case errors.Is(err, models.ErrNotFound):
			siteID, locationID = root.SiteID, root.LocationID
		default:
			return fmt.Errorf("failed to get last stored place. error: %w", err)
		}
		if placeAbsent(siteID, locationID) {
			return models.ErrEquipmentNoHoldersOrLocation
		}
	}
	locationName, err := s.resolveLocation(ctx, siteID, locationID)
	if err != nil {
		return err
	}

	affected, err := s.collectSubtree(ctx, dto.RealmID, dto.ID)
	if err != nil {
		return fmt.Errorf("failed to collect equipment subtree. error: %w", err)
	}

	// Название площадки возврата — тоже снимок события (см. resolveAssignmentLabels).
	_, siteName, err := s.resolveAssignmentLabels(ctx, nil, siteID)
	if err != nil {
		return err
	}

	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		opID := uuid.New()
		now := time.Now()
		actorID := models.ActorID(dto.Actor)

		for _, eq := range affected {
			open, err := s.repo.GetOpenAssignment(ctx, eq.ID)
			if err != nil && !errors.Is(err, models.ErrNotFound) {
				return fmt.Errorf("failed to get open assignment. error: %w", err)
			}
			// Возврат закрывает выдачу и открывает строку «на складе» — операция
			// меняет две строки, и обе ссылки событие хранит явно.
			var closedID *uuid.UUID
			if err == nil {
				closedID = &open.ID
				if err := s.repo.CloseAssignment(ctx, tx, open.ID, now, dto.Comment); err != nil {
					return fmt.Errorf("failed to close assignment. error: %w", err)
				}
			}

			stored := &models.EquipmentAssignment{
				ID:          uuid.New(),
				EquipmentID: eq.ID,
				SiteID:      siteID,
				LocationID:  locationID,
				AssignedAt:  now,
				AssignedBy:  actorID,
				Comment:     dto.Comment,
			}
			if err := s.repo.CreateAssignment(ctx, tx, stored); err != nil {
				return fmt.Errorf("failed to create assignment. error: %w", err)
			}

			if err := s.repo.SetHolderAndStatus(ctx, tx, &models.EquipmentHolderDTO{
				ID: eq.ID, SiteID: siteID, LocationID: locationID, Status: models.EquipmentStatusInStock,
			}); err != nil {
				return fmt.Errorf("failed to set holder. error: %w", err)
			}
			if err := s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
				EquipmentID: eq.ID, EventType: models.EquipmentEventUnassigned, OperationID: opID,
				NewValue: assignmentJSON(&models.AssignEquipmentDTO{SiteID: siteID, LocationID: locationID}, "", siteName, locationName),
				UserID:   actorID, Comment: dto.Comment,
				// Строка «на складе» — открыта этой операцией; прежняя выдача —
				// закрыта ею же.
				AssignmentID:       &stored.ID,
				ClosedAssignmentID: closedID,
			}); err != nil {
				return fmt.Errorf("failed to create event. error: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Автоматические задачи после возврата — как и при выдаче: после коммита,
	// сбой не откатывает возврат.
	s.runOperationTasks(ctx, erpUnassign, dto.ID, dto.RealmID, dto.Actor)

	// Возврат снимает установку с места (и с выдачи по составу): install-
	// цепочки отменяются — но только если единица после возврата больше нигде
	// не установлена (предикат внутри отмены, вызов строго после коммита).
	for _, eq := range affected {
		s.cancelPeriodicOnRemoval(ctx, eq.ID, dto.RealmID, false)
	}
	return nil
}

// resolveAssignmentLabels достаёт подписи держателя и площадки для снимка события
// «выдано/возвращено»: в JSON рядом с id ложатся названия, чтобы лента истории не
// тянула справочники реалма, а снимок пережил удаление пользователя или площадки.
func (s *EquipmentService) resolveAssignmentLabels(ctx context.Context, userID, siteID *uuid.UUID) (string, string, error) {
	var holderName, siteName string

	if userID != nil {
		name, err := s.repo.GetUserFullName(ctx, *userID)
		if err != nil {
			return "", "", fmt.Errorf("failed to get holder name. error: %w", err)
		}
		holderName = name
	}
	if siteID != nil {
		name, err := s.repo.GetSiteName(ctx, *siteID)
		if err != nil {
			return "", "", fmt.Errorf("failed to get site name. error: %w", err)
		}
		siteName = name
	}
	return holderName, siteName, nil
}
