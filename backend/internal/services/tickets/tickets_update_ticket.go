package tickets

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// updateTicket — тело Update внутри уже открытой транзакции: проверки прав, запись
// изменений и журнал. Возвращает изменения для уведомления после коммита — их
// рассылает вызывающий (Update либо DecideDueDateRequest, который проводит решение
// по переносу срока и смену срока одной транзакцией).
func (s *TicketService) updateTicket(
	ctx context.Context,
	newTx repository.Tx,
	dto *models.TicketDTO,
	opts *ticketUpdateOptions,
) (changes []*models.FieldChange, err error) {
	err = func() error {
		assignedOnly := false
		adminOnlyEdit := false
		ownerOnly := false
		if err := s.access.CheckAccess(ctx, &models.AccessCheckDTO{TicketID: *dto.ID, UserID: dto.Actor.ID, Action: string(access.Write)}); err != nil {
			if workErr := s.access.CheckWorkAccess(ctx, &models.AccessCheckDTO{TicketID: *dto.ID, UserID: dto.Actor.ID}); workErr != nil {
				old, loadErr := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: *dto.ID})
				if loadErr != nil {
					return fmt.Errorf("failed to load ticket for access check: %w", loadErr)
				}
				// Владелец заявки сохраняет ограниченный доступ к ней даже без
				// write/work-прав: ему доступны решения по статусам через
				// ownerTransitionAllowed. Автор без владельца остаётся «заказчиком»
				// своей заявки (см. canEditFields ниже).
				if !isOwnerOnlyOrCreatorWithoutOwner(old, dto.Actor.ID) {
					if errors.Is(err, models.ErrPermissionDenied) {
						return denyTicketAccess("update", "write_or_work_access", dto.Actor.ID, *dto.ID)
					}
					return err
				}
				ownerOnly = true
			}
			assignedOnly = true
		}

		oldTicket, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: *dto.ID})
		if err != nil {
			return err
		}

		// Серверная часть правила выбора заказчика (P2): явно выбранный заказчик
		// должен быть выбран разрешённым пользователем (менеджер/исполнитель) и быть
		// активным пользователем области — иначе изменение заказчика отклоняется.
		// Проверяем до fallback: снятый в форме заказчик (OwnerID == nil) — это не
		// явный выбор, а «без заказчика» → он заменяется создателем без валидации.
		// Эхо текущего заказчика (форма шлёт все поля разом) выбором не считается:
		// иначе автор без групп не смог бы отредактировать заголовок своей заявки.
		if dto.HasField("ownerId") && dto.OwnerID != nil &&
			(oldTicket.Owner == nil || *dto.OwnerID != oldTicket.Owner.ID) {
			if oldTicket.RealmID == nil {
				return models.ErrInvalidInput
			}
			if err := s.validateOwnerSelection(ctx, dto.Actor.ID, *oldTicket.RealmID, *dto.OwnerID); err != nil {
				return err
			}
		}

		// Снятый в форме заказчик трактуется как «заявка для создателя»: колонка
		// owner_id в БД NOT NULL, поэтому очистка поля не должна писать NULL.
		// Так же, как при создании без заказчика, им становится создатель.
		if dto.HasField("ownerId") && dto.OwnerID == nil {
			dto.OwnerID = &oldTicket.Creator.ID
		}

		// Скрытая площадка недоступна для заявок: переносить заявку на неё нельзя.
		if dto.SiteID != uuid.Nil && (oldTicket.Site == nil || dto.SiteID != oldTicket.Site.ID) {
			site, err := s.sites.GetByID(ctx, &models.GetSiteByIdDTO{ID: dto.SiteID})
			if err != nil {
				return fmt.Errorf("failed to get site: %w", err)
			}
			if site.IsHidden {
				return models.ErrSiteHidden
			}
		}

		// Скрытие заявки от заказчика и отключение уведомлений ему (ownerMuted) —
		// действие менеджера группы/начальника области. При снятии явного заказчика
		// (владелец становится создателем) флаг принудительно сбрасывается.
		if dto.HasField("ownerMuted") || dto.HasField("ownerId") {
			resultOwnerID := oldTicket.Creator.ID
			if oldTicket.Owner != nil {
				resultOwnerID = oldTicket.Owner.ID
			}
			if dto.HasField("ownerId") && dto.OwnerID != nil {
				resultOwnerID = *dto.OwnerID
			}
			resultOwnerMuted := oldTicket.OwnerMuted
			if dto.HasField("ownerMuted") {
				resultOwnerMuted = dto.OwnerMuted
			}
			if resultOwnerID == oldTicket.Creator.ID {
				resultOwnerMuted = false
			}
			if dto.HasField("ownerMuted") && resultOwnerMuted != oldTicket.OwnerMuted {
				okManage, err := s.access.CanManage(ctx, dto.Actor.ID, oldTicket)
				if err != nil {
					return fmt.Errorf("failed to check owner mute access: %w", err)
				}
				if !okManage {
					return denyTicketAccess("update", "owner_muted_requires_manager", dto.Actor.ID, *dto.ID)
				}
			}
			if resultOwnerMuted != oldTicket.OwnerMuted || (dto.HasField("ownerMuted") && dto.OwnerMuted != resultOwnerMuted) {
				dto.OwnerMuted = resultOwnerMuted
				dto.MarkProvided("ownerMuted")
			}
		}

		if dto.HasField("status") && dto.Status != oldTicket.Status {
			ok, err := s.canChangeStatus(ctx, oldTicket, dto.Actor.ID)
			if err != nil {
				return fmt.Errorf("failed to check status access: %w", err)
			}
			if !ok {
				return denyTicketAccess("update", "status_change", dto.Actor.ID, *dto.ID)
			}
		}

		if ownerOnly && dto.HasField("status") && dto.Status != oldTicket.Status && !s.ownerTransitionAllowed(oldTicket, dto) {
			return denyTicketAccess("update", "owner_transition", dto.Actor.ID, *dto.ID)
		}

		// Закрытая/отменённая заявка — терминальна: её статус изменить нельзя
		// (resolved при этом допускает переходы →closed и →in_progress выше).
		if dto.HasField("status") && oldTicket.Status != dto.Status &&
			(oldTicket.Status == models.StatusClosed || oldTicket.Status == models.StatusCancelled) {
			return models.ErrTicketFrozen
		}

		if dto.HasField("status") && dto.Status != oldTicket.Status &&
			(dto.Status == models.StatusClosed || dto.Status == models.StatusCancelled) {
			ok, err := s.isCreatorOrManager(ctx, oldTicket, dto.Actor.ID)
			if err != nil {
				return fmt.Errorf("failed to check close access: %w", err)
			}
			if !ok && s.isOwner(oldTicket, dto.Actor.ID) {
				ok = true
			}
			if !ok {
				return denyTicketAccess("update", "close_or_cancel", dto.Actor.ID, *dto.ID)
			}
		}

		if dto.HasField("status") && dto.Status != oldTicket.Status {
			switch dto.Status {
			case models.StatusResolved:
				n, err := s.subtasks.GetUnresolvedCount(ctx, *dto.ID)
				if err != nil {
					return fmt.Errorf("failed to check subtasks: %w", err)
				}
				if n > 0 {
					return models.ErrSubtasksNotResolved
				}
			case models.StatusClosed:
				if oldTicket.Status != models.StatusResolved {
					return models.ErrCloseRequiresResolved
				}
			}
		}

		if dto.HasField("status") {
			now := time.Now()
			switch dto.Status {
			case models.StatusResolved:
				if oldTicket.ResolvedAt == nil {
					dto.ResolvedAt = &now
					dto.MarkProvided("resolvedAt")
				}
			case models.StatusClosed, models.StatusCancelled:
				if oldTicket.ClosedAt == nil {
					dto.ClosedAt = &now
					dto.MarkProvided("closedAt")
				}
			default:
				if oldTicket.ClosedAt != nil {
					dto.ClosedAt = nil
					dto.MarkProvided("closedAt")
				}
				if oldTicket.ResolvedAt != nil {
					dto.ResolvedAt = nil
					dto.MarkProvided("resolvedAt")
				}
				// Возврат владельцем решения в работу (resolved → in_progress)
				// не отвязывает дубли: они остаются закрытыми со ссылкой на
				// основную, пока исполнитель явно не снимет пометку через
				// UnlinkDuplicate. Связь — отдельный факт, а не следствие статуса.
			}
		}

		// Подкатегория: смена только в open, только исполнителем/начальником области;
		// при смене категории она сбрасывается. Параметры применяются разово.
		modifierResult, err := s.prepareUpdateModifier(ctx, &updateModifierInput{
			DTO: dto, Old: oldTicket, ActorID: dto.Actor.ID,
		})
		if err != nil {
			return err
		}

		changes = dto.GetChanges(oldTicket)

		// У заявки с подкатегорией срок и приоритет вправе править только
		// начальник области, менеджер группы или исполнитель-создатель (пока
		// open и он остаётся исполнителем). Разовую подстановку при выборе
		// подкатегории это ограничение не блокирует.
		if !modifierResult.MayOverride && !modifierResult.Applied &&
			(modifierID(oldTicket) != nil || dto.CategoryModifierID != nil) {
			for _, change := range changes {
				if change.Tag == models.ActionDueDateChanged || change.Tag == models.ActionPriorityChanged {
					return denyTicketAccess("update", "modifier_due_priority", dto.Actor.ID, *dto.ID)
				}
			}
		}

		// Неактивные статусы (resolved/closed/cancelled) — «замороженные»: менять
		// разрешено только сам статус (resolved→closed, resolved→in_progress и т.п.).
		// Все прочие поля (срок, приоритет, исполнитель, заголовок и др.) изменить нельзя.
		// Исключение: при возврате из resolved в in_progress менеджер может указать новый срок.
		if oldTicket.Status.IsInactive() {
			for _, change := range changes {
				// При возврате из resolved разрешены: смена статуса, срок (dueDate), закрытие.
				if change.Tag != models.ActionStatusChanged && change.Tag != models.ActionClosed && change.Tag != models.ActionDueDateChanged {
					return models.ErrTicketFrozen
				}
				// Срок разрешён только при переходе resolved → in_progress.
				if change.Tag == models.ActionDueDateChanged && (oldTicket.Status != models.StatusResolved || dto.Status != models.StatusInProgress) {
					return models.ErrTicketFrozen
				}
			}
		}

		// Тонкие права операций: смена группы и исполнителя доступна начальнику области,
		// менеджеру группы тикета или исполнителю области (участнику групп). Исполнителю
		// можно назначать любого активного исполнителя реалма. Менеджер (manager_id)
		// определяется менеджером группы автоматически — ручное изменение запрещено всем.
		// Эти ограничения действуют поверх прочих прав — независимо от assignedOnly/
		// ownerOnly и права правки полей (canEditFields). Эхо текущего значения не
		// создаёт change и проходит беспрепятственно.
		isAdmin, err := s.access.CanAdministerTickets(ctx, dto.Actor.ID, oldTicket)
		if err != nil {
			return fmt.Errorf("failed to check admin access: %w", err)
		}
		for _, change := range changes {
			switch change.Tag {
			case models.ActionGroupChanged, models.ActionGroupAssigned:
				if isAdmin {
					continue
				}
				isManager, mgrErr := s.isManagerOfGroup(ctx, oldTicket.Group, dto.Actor.ID)
				if mgrErr != nil {
					return mgrErr
				}
				if isManager {
					continue
				}
				if oldTicket.RealmID == nil {
					return denyTicketAccess("update", "group_change_no_realm", dto.Actor.ID, *dto.ID)
				}
				memberGroups, mgrErr := s.groups.GetMemberGroups(ctx, dto.Actor.ID, oldTicket.RealmID)
				if mgrErr != nil {
					return fmt.Errorf("failed to get member groups: %w", mgrErr)
				}
				if len(memberGroups) == 0 {
					return denyTicketAccess("update", "group_change_not_member", dto.Actor.ID, *dto.ID)
				}
			case models.ActionAssigned, models.ActionAssignChanged:
				if isAdmin {
					continue
				}
				isManager, mgrErr := s.isManagerOfGroup(ctx, oldTicket.Group, dto.Actor.ID)
				if mgrErr != nil {
					return mgrErr
				}
				if isManager {
					continue
				}
				if oldTicket.RealmID == nil || dto.AssigneeID == nil {
					return denyTicketAccess("update", "assignee_change_no_realm", dto.Actor.ID, *dto.ID)
				}
				memberGroups, mgrErr := s.groups.GetMemberGroups(ctx, dto.Actor.ID, oldTicket.RealmID)
				if mgrErr != nil {
					return fmt.Errorf("failed to get member groups: %w", mgrErr)
				}
				if len(memberGroups) == 0 {
					return denyTicketAccess("update", "assignee_change_not_member", dto.Actor.ID, *dto.ID)
				}
				if err := s.validateRealmExecutor(ctx, *dto.AssigneeID, *oldTicket.RealmID); err != nil {
					return err
				}
			case models.ActionManagerChanged:
				return denyTicketAccess("update", "manager_change_forbidden", dto.Actor.ID, *dto.ID)
			}
		}

		// Право правки полей (заголовок/описание/приоритет/срок/группа и т.п.)
		// имеет только создатель, менеджер группы или владелец (в статусе open).
		// Политика Casbin write сама по себе права правки полей не даёт — она
		// остаётся источником «рабочего» доступа (комментарии/вложения/подзадачи/
		// смена статуса). Пользователь лишь со «рабочим» доступом (assignedOnly)
		// может менять только статус; передача исполнителя выполняется через
		// отдельный эндпоинт Transfer (см. выше), а смена assignee via Update
		// доступна только админу/менеджеру группы (проверено в «тонких правах»).
		// Начальник области (realm supervisor), не являющийся создателем/
		// менеджером/владельцем тикета, получает отдельный режим adminOnlyEdit:
		// ему разрешено править любые поля кроме заголовка и описания.
		if !assignedOnly && !ownerOnly {
			canEdit, editErr := s.canEditFields(ctx, oldTicket, dto.Actor.ID)
			if editErr != nil {
				return editErr
			}
			if !canEdit {
				supervisor, supErr := s.access.IsRealmSupervisor(ctx, dto.Actor.ID, ticketRealm(oldTicket))
				if supErr != nil {
					return fmt.Errorf("failed to check supervisor access: %w", supErr)
				}
				if supervisor {
					adminOnlyEdit = true
				} else {
					assignedOnly = true
				}
			}
		}

		if assignedOnly && !ownerOnly {
			for _, change := range changes {
				switch change.Tag {
				case models.ActionStatusChanged, models.ActionClosed:
					// допустимо: изменение статуса
				case models.ActionGroupChanged, models.ActionGroupAssigned:
					// допустимо только для админа: авторизация проведена в «тонких правах» выше
				case models.ActionAssigned, models.ActionAssignChanged:
					// допустимо только для админа/менеджера группы: авторизация
					// проведена в «тонких правах» выше (исполнитель с work-доступом
					// сюда не попадает — его передача идёт через Transfer)
				case models.ActionSubcategoryChanged:
					// авторизовано prepareUpdateModifier: подкатегорию может
					// менять исполнитель даже при обычном work-доступе.
				case models.ActionDueDateChanged, models.ActionPriorityChanged:
					// разовая подстановка при выборе подкатегории: значения
					// сгенерированы сервером в prepareUpdateModifier. Произвольную
					// правку срока/приоритета исполнитель-не-создатель не получает.
					if !modifierResult.Applied {
						return denyTicketAccess("update", "assigned_only_due_priority", dto.Actor.ID, *dto.ID)
					}
				default:
					return denyTicketAccess("update", "assigned_only_field:"+string(change.Tag), dto.Actor.ID, *dto.ID)
				}
			}
		}

		// Режим правки начальника области: любые поля кроме заголовка/описания.
		// Смена статуса остаётся под canChangeStatus (проверен выше), закрытие/
		// отмена — под строгой проверкой, «замороженные» — под ErrTicketFrozen,
		// менеджер группы (manager_id) — под запретом в «тонких правах».
		if adminOnlyEdit && !ownerOnly {
			for _, change := range changes {
				switch change.Tag {
				case models.ActionTitleChanged, models.ActionDescriptionChanged:
					return denyTicketAccess("update", "admin_title_description", dto.Actor.ID, *dto.ID)
				}
			}
		}

		// Для владельца/автора без write/work-доступа переходы по статусам уже
		// проверены через ownerTransitionAllowed выше; здесь ограничиваем правку
		// не-статусных полей через canEditFields: автор правит всегда, владелец —
		// только пока заявка ещё в статусе open.
		if ownerOnly {
			for _, change := range changes {
				if change.Tag == models.ActionStatusChanged || change.Tag == models.ActionClosed {
					continue
				}
				ownerEdit, editErr := s.canEditFields(ctx, oldTicket, dto.Actor.ID)
				if editErr != nil {
					return editErr
				}
				if !ownerEdit {
					return denyTicketAccess("update", "owner_fields", dto.Actor.ID, *dto.ID)
				}
			}
		}

		if err := s.checkGroupRealm(ctx, oldTicket, dto); err != nil {
			return err
		}

		if dto.HasField("notifierIds") {
			if err := s.validateAndPrepareNotifiers(ctx, dto, oldTicket); err != nil {
				return err
			}
			if ch, ok := notifierIDsChange(oldTicket.Notifiers, dto.NotifierIDs); ok {
				changes = append(changes, ch)
			}
		}

		if err := s.repo.Update(ctx, newTx, dto); err != nil {
			return fmt.Errorf("failed to update ticket. error: %w", err)
		}

		// «Замороженная» заявка (resolved/closed/cancelled) не может быть закреплена:
		// пин на ней не имеет смысла, а снять его из UI нельзя (кнопка скрыта).
		// Поэтому temporary снимаются у всех пользователей в той же транзакции, что
		// и смена статуса. Ошибка откатывает и статус — иначе пин остался бы навсегда.
		if dto.HasField("status") && dto.Status != oldTicket.Status && dto.Status.IsInactive() {
			if err := s.favorites.DeleteTemporaryByTickets(ctx, newTx, []uuid.UUID{*dto.ID}); err != nil {
				return fmt.Errorf("failed to cleanup ticket favorites: %w", err)
			}
		}

		if dto.HasField("notifierIds") {
			if err := s.repo.SyncNotifiers(ctx, newTx, *dto.ID, dto.Actor.ID, dto.NotifierIDs); err != nil {
				return fmt.Errorf("failed to sync ticket notifiers: %w", err)
			}
		}

		if len(changes) > 0 {
			oldMap, newMap := s.logValues(ctx, oldTicket, changes)
			if opts != nil {
				renameLogTags(oldMap, newMap, opts.logTagAlias)
			}

			log := &models.ActivityLogDTO{
				Action:        "updated",
				ChangedBy:     dto.Actor.ID,
				ChangedByName: dto.Actor.Name,
				EntityType:    string(access.ResourceTicket),
				EntityID:      *dto.ID,
				Entity:        oldTicket.Title,
			}
			if err := log.SetOldValues(oldMap); err != nil {
				return fmt.Errorf("set old values: %w", err)
			}
			if err := log.SetNewValues(newMap); err != nil {
				return fmt.Errorf("set new values: %w", err)
			}
			if err := s.logs.Create(ctx, newTx, []*models.ActivityLogDTO{log}); err != nil {
				return fmt.Errorf("store logs: %w", err)
			}
		}

		return nil
	}()
	return changes, err
}
