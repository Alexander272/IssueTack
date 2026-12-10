package models

import (
	"time"

	"github.com/google/uuid"
)

// DuplicateRef — компактная карточка связанной заявки на основной. Статус не
// отдаётся намеренно: дубли всегда закрыты, он ничего не говорит пользователю.
// Вместо этого показываем объём обсуждения — комментарии и вложения.
type DuplicateRef struct {
	ID               uuid.UUID `json:"id"`
	TicketNumber     *int      `json:"ticketNumber,omitempty"`
	Title            string    `json:"title"`
	CreatorName      string    `json:"creatorName"`
	AssigneeName     string    `json:"assigneeName"`
	CommentsCount    int       `json:"commentsCount"`
	AttachmentsCount int       `json:"attachmentsCount"`
	CreatedAt        time.Time `json:"createdAt"`
	// CanUnlink считается отдельно для каждого дубля: право отвязать чужую
	// заявку с основной не совпадает с правом отвязать саму её.
	CanUnlink bool `json:"canUnlink"`
}

// AccessCheckDTO — вход проверки доступа к тикету. Реалм намеренно не принимается:
// TicketRepo.GetByID грузит тикет по id без фильтра по реалму, поэтому реалм для
// решения о доступе берётся из самого тикета (TicketAccessService.CheckAccessOnTicket).
// Раньше здесь был Realm из клиентского заголовка, и это позволяло supervisor'у одного
// реалма получить доступ к тикету другого (см. middleware.CheckPermissions).
type AccessCheckDTO struct {
	TicketID uuid.UUID
	UserID   uuid.UUID
	Action   string
}

type FieldChange struct {
	Tag    ActivityType
	OldVal string
	NewVal string
}

func (dto *TicketDTO) GetChanges(old *Ticket) []*FieldChange {
	var changes []*FieldChange

	toStr := func(v any) string {
		return FormatFieldValue(v)
	}

	if dto.HasField("title") && dto.Title != old.Title {
		changes = append(changes, &FieldChange{ActionTitleChanged, old.Title, dto.Title})
	}
	if dto.HasField("description") && dto.Description != old.Description {
		changes = append(changes, &FieldChange{ActionDescriptionChanged, old.Description, dto.Description})
	}

	if dto.HasField("status") && dto.Status != old.Status {
		changes = append(changes, &FieldChange{ActionStatusChanged, toStr(old.Status), toStr(dto.Status)})
	}
	if dto.HasField("priority") && dto.Priority != old.Priority {
		changes = append(changes, &FieldChange{ActionPriorityChanged, toStr(old.Priority), toStr(dto.Priority)})
	}

	if dto.HasField("dueDate") {
		if dto.DueDate != nil && (old.DueDate == nil || !dto.DueDate.Equal(*old.DueDate)) {
			changes = append(changes, &FieldChange{ActionDueDateChanged, toStr(old.DueDate), toStr(dto.DueDate)})
		} else if dto.DueDate == nil && old.DueDate != nil {
			changes = append(changes, &FieldChange{ActionDueDateChanged, toStr(old.DueDate), "none"})
		}
	}
	if dto.HasField("closedAt") {
		if dto.ClosedAt != nil && (old.ClosedAt == nil || !dto.ClosedAt.Equal(*old.ClosedAt)) {
			changes = append(changes, &FieldChange{ActionClosed, toStr(old.ClosedAt), toStr(dto.ClosedAt)})
		} else if dto.ClosedAt == nil && old.ClosedAt != nil {
			changes = append(changes, &FieldChange{ActionClosed, toStr(old.ClosedAt), "none"})
		}
	}

	if dto.HasField("siteId") {
		if old.Site != nil && dto.SiteID != old.Site.ID {
			changes = append(changes, &FieldChange{ActionSiteChanged, old.Site.ID.String(), dto.SiteID.String()})
		} else if old.Site == nil {
			changes = append(changes, &FieldChange{ActionSiteChanged, "none", dto.SiteID.String()})
		}
	}
	if dto.HasField("categoryId") {
		if old.Category != nil && dto.CategoryID != old.Category.ID {
			changes = append(changes, &FieldChange{ActionCategoryChanged, old.Category.ID.String(), dto.CategoryID.String()})
		} else if old.Category == nil {
			changes = append(changes, &FieldChange{ActionCategoryChanged, "none", dto.CategoryID.String()})
		}
	}
	if dto.HasField("categoryModifierId") {
		oldVal, newVal := "none", "none"
		if old.CategoryModifier != nil {
			oldVal = old.CategoryModifier.ID.String()
		}
		if dto.CategoryModifierID != nil {
			newVal = dto.CategoryModifierID.String()
		}
		if oldVal != newVal {
			changes = append(changes, &FieldChange{ActionSubcategoryChanged, oldVal, newVal})
		}
	}

	if dto.HasField("groupId") {
		if dto.GroupID != nil && (old.Group == nil || *dto.GroupID != old.Group.ID) {
			oldVal := "none"
			if old.Group != nil {
				oldVal = old.Group.ID.String()
				changes = append(changes, &FieldChange{ActionGroupChanged, oldVal, dto.GroupID.String()})
			} else {
				changes = append(changes, &FieldChange{ActionGroupAssigned, oldVal, dto.GroupID.String()})
			}
		} else if dto.GroupID == nil && old.Group != nil {
			changes = append(changes, &FieldChange{ActionGroupChanged, old.Group.ID.String(), "none"})
		}
	}

	if dto.HasField("managerId") {
		if dto.ManagerID != nil && (old.Manager == nil || *dto.ManagerID != old.Manager.ID) {
			oldVal := "none"
			if old.Manager != nil {
				oldVal = old.Manager.ID.String()
			}
			changes = append(changes, &FieldChange{ActionManagerChanged, oldVal, dto.ManagerID.String()})
		} else if dto.ManagerID == nil && old.Manager != nil {
			changes = append(changes, &FieldChange{ActionManagerChanged, old.Manager.ID.String(), "none"})
		}
	}

	if dto.HasField("assigneeId") {
		if dto.AssigneeID != nil && (old.Assignee == nil || *dto.AssigneeID != old.Assignee.ID) {
			oldVal := "none"
			if old.Assignee != nil {
				oldVal = old.Assignee.ID.String()
				changes = append(changes, &FieldChange{ActionAssignChanged, oldVal, dto.AssigneeID.String()})
			} else {
				changes = append(changes, &FieldChange{ActionAssigned, oldVal, dto.AssigneeID.String()})
			}
		} else if dto.AssigneeID == nil && old.Assignee != nil {
			changes = append(changes, &FieldChange{ActionAssignChanged, old.Assignee.ID.String(), "none"})
		}
	}
	if dto.HasField("ownerId") {
		if dto.OwnerID != nil && (old.Owner == nil || *dto.OwnerID != old.Owner.ID) {
			oldVal := "none"
			if old.Owner != nil {
				oldVal = old.Owner.ID.String()
			}
			changes = append(changes, &FieldChange{ActionOwnerChanged, oldVal, dto.OwnerID.String()})
		} else if dto.OwnerID == nil && old.Owner != nil {
			changes = append(changes, &FieldChange{ActionOwnerChanged, old.Owner.ID.String(), "none"})
		}
	}
	if dto.HasField("ownerMuted") && dto.OwnerMuted != old.OwnerMuted {
		changes = append(changes, &FieldChange{ActionOwnerMutedChanged, FormatFieldValue(old.OwnerMuted), FormatFieldValue(dto.OwnerMuted)})
	}
	if dto.HasField("equipmentId") {
		oldVal := "none"
		if old.Equipment != nil {
			oldVal = old.Equipment.ID.String()
		}
		newVal := "none"
		if dto.EquipmentID != nil {
			newVal = dto.EquipmentID.String()
		}
		if oldVal != newVal {
			changes = append(changes, &FieldChange{ActionEquipmentChanged, oldVal, newVal})
		}
	}

	return changes
}
