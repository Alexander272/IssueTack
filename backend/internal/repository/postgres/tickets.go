package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var sortMapping = map[string]string{
	"dueDate":      "t.due_date",
	"closedAt":     "t.closed_at",
	"priority":     "CASE t.priority WHEN 'urgent' THEN 4 WHEN 'high' THEN 3 WHEN 'medium' THEN 2 WHEN 'low' THEN 1 END",
	"status":       "t.status",
	"ticketNumber": "t.ticket_number",
	"title":        "t.title",
	"owner":        "u_owner.last_name",
	"category":     "c.name",
	"site":         "s.name",
	"assignee":     "COALESCE(u_assignee.last_name, g.name)",
	"createdAt":    "t.created_at",
}

// maxSortKeys — тот же предел, что и во фронтенде: больше трёх ключей на практике
// не нужно, а лишние молча отбрасываются (как и неизвестные поля).
const maxSortKeys = 3

// buildOrderBy собирает ORDER BY из строки вида "priority_desc,dueDate_asc".
// Формат обратно совместим с одиночным ключом ("dueDate_asc").
//
// t.id добавляется всегда: при сортировке по статусу/приоритету равные значения
// иначе идут в произвольном порядке, и offset-пагинация архива может терять или
// дублировать строки между страницами.
func buildOrderBy(sort string) string {
	parts := strings.Split(sort, ",")
	order := make([]string, 0, maxSortKeys)
	seen := make(map[string]struct{}, maxSortKeys)

	for _, part := range parts {
		if len(order) == maxSortKeys {
			break
		}

		field, dir := parseSortKey(strings.TrimSpace(part))
		if field == "" {
			continue
		}
		if _, ok := seen[field]; ok {
			continue
		}
		col, ok := sortMapping[field]
		if !ok {
			continue
		}

		seen[field] = struct{}{}
		order = append(order, col+" "+dir)
	}

	if len(order) == 0 {
		return " ORDER BY t.created_at DESC, t.id ASC"
	}

	return " ORDER BY " + strings.Join(order, ", ") + ", t.id ASC"
}

// parseSortKey разбирает "field_asc"/"field_desc"; без суффикса — ASC.
func parseSortKey(key string) (field, dir string) {
	if rest, ok := strings.CutSuffix(key, "_desc"); ok {
		return rest, "DESC"
	}
	if rest, ok := strings.CutSuffix(key, "_asc"); ok {
		return rest, "ASC"
	}
	return key, "ASC"
}

type TicketRepo struct {
	db *pgxpool.Pool
	Transaction
}

func NewTicketRepo(db *pgxpool.Pool, tr Transaction) *TicketRepo {
	return &TicketRepo{
		db:          db,
		Transaction: tr,
	}
}

type Tickets interface {
	Get(ctx context.Context, req *models.TicketFilter) ([]*models.Ticket, int, error)
	GetByID(ctx context.Context, req *models.GetTicketByIdDTO) (*models.Ticket, error)
	GetRealmIDByTicketID(ctx context.Context, id uuid.UUID) (uuid.UUID, error)
	Create(ctx context.Context, tx Tx, dto *models.TicketDTO) error
	Update(ctx context.Context, tx Tx, dto *models.TicketDTO) error
	Delete(ctx context.Context, tx Tx, dto *models.DeleteTicketDTO) error
	CloseResolved(ctx context.Context, tx Tx, cutoff time.Time) ([]uuid.UUID, error)
	CountNotClosedByGroup(ctx context.Context, groupID uuid.UUID) (int, error)
	CountNotClosedByCategory(ctx context.Context, categoryID uuid.UUID) (int, error)
	GetNotifiers(ctx context.Context, ticketID uuid.UUID) ([]models.UserShort, error)
	GetDuplicateNotifiers(ctx context.Context, ticketID uuid.UUID) ([]models.UserShort, error)
	SyncNotifiers(ctx context.Context, tx Tx, ticketID uuid.UUID, actorID uuid.UUID, userIDs []uuid.UUID) error
	IsNotifier(ctx context.Context, ticketID, userID uuid.UUID) (bool, error)

	// Работа с дублями: все методы меняют состояние в переданной транзакции.
	GetDuplicateChain(ctx context.Context, tx Tx, start uuid.UUID) ([]DuplicateNode, error)
	GetDuplicateDescendants(ctx context.Context, tx Tx, roots []uuid.UUID) ([]uuid.UUID, error)
	LockTickets(ctx context.Context, tx Tx, ids []uuid.UUID) error
	SetDuplicate(ctx context.Context, tx Tx, id, primaryID uuid.UUID, previousStatus models.TicketStatus) error
	ClearDuplicate(ctx context.Context, tx Tx, id uuid.UUID) error
	RepointDuplicates(ctx context.Context, tx Tx, from, to uuid.UUID) error
	RepointOne(ctx context.Context, tx Tx, id, primaryID uuid.UUID) error
	MoveDuplicateNotifiers(ctx context.Context, tx Tx, from, to uuid.UUID) error
	MoveDuplicateNotifier(ctx context.Context, tx Tx, from, to, duplicateID uuid.UUID) error
	DeleteDuplicateNotifiers(ctx context.Context, tx Tx, duplicateID uuid.UUID) error
	AddDuplicateNotifier(ctx context.Context, tx Tx, primaryID, userID, duplicateID, actorID uuid.UUID) error
	HasDuplicateReferences(ctx context.Context, tx Tx, ticketID uuid.UUID) (bool, error)
	GetIDsWithDuplicatePrimaries(ctx context.Context, userIDs []uuid.UUID) ([]uuid.UUID, error)
	// CountDuplicateActivity — счётчики комментариев и вложений для карточек
	// связанных заявок. Один запрос на весь список, без загрузки самих записей.
	CountDuplicateActivity(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]DuplicateActivityCounts, error)
}

// DuplicateActivityCounts — то, что полезно видеть в карточке связанной заявки:
// дубли всегда закрыты, поэтому вместо статуса показываем объём обсуждения.
type DuplicateActivityCounts struct {
	Comments    int
	Attachments int
}

// DuplicateNode — узел цепочки дублей: id, ссылка на основную и статус.
type DuplicateNode struct {
	ID          uuid.UUID
	DuplicateOf *uuid.UUID
	Status      models.TicketStatus
}

type nullableTicketAssoc struct {
	OwnerID, AssigneeID, ManagerID                                                *uuid.UUID
	OwnerUsername, OwnerFirstName, OwnerLastName, OwnerInternalNumber             *string
	AssigneeUsername, AssigneeFirstName, AssigneeLastName, AssigneeInternalNumber *string
	ManagerUsername, ManagerFirstName, ManagerLastName, ManagerInternalNumber     *string
	GroupID                                                                       *uuid.UUID
	GroupName                                                                     *string
	EquipmentID                                                                   *uuid.UUID
	EquipmentName                                                                 *string
	LicenseID                                                                     *uuid.UUID
	LicenseName                                                                   *string
	ModifierID                                                                    *uuid.UUID
	ModifierName                                                                  *string
	// Площадка nullable (tickets.site_id FK ON DELETE SET NULL; заявки без
	// площадки легасны — например задачи на продление лицензии без площадки).
	SiteID   *uuid.UUID
	SiteName *string
}

func (a *nullableTicketAssoc) assign(ticket *models.Ticket) {
	if a.OwnerID != nil {
		ticket.Owner = &models.UserShort{
			ID: *a.OwnerID, Username: *a.OwnerUsername,
			FirstName: *a.OwnerFirstName, LastName: *a.OwnerLastName,
			InternalNumber: *a.OwnerInternalNumber,
		}
	}
	if a.AssigneeID != nil {
		ticket.Assignee = &models.UserShort{
			ID: *a.AssigneeID, Username: *a.AssigneeUsername,
			FirstName: *a.AssigneeFirstName, LastName: *a.AssigneeLastName,
			InternalNumber: *a.AssigneeInternalNumber,
		}
	}
	if a.ManagerID != nil {
		ticket.Manager = &models.UserShort{
			ID: *a.ManagerID, Username: *a.ManagerUsername,
			FirstName: *a.ManagerFirstName, LastName: *a.ManagerLastName,
			InternalNumber: *a.ManagerInternalNumber,
		}
	}
	if a.GroupID != nil {
		ticket.Group = &models.GroupShort{ID: *a.GroupID, Name: *a.GroupName}
	}
	if a.EquipmentID != nil {
		ticket.Equipment = &models.EquipmentShort{ID: *a.EquipmentID, Name: *a.EquipmentName}
	}
	if a.LicenseID != nil {
		name := ""
		if a.LicenseName != nil {
			name = *a.LicenseName
		}
		ticket.License = &models.LicenseShort{ID: *a.LicenseID, Name: name}
	}
	if a.ModifierID != nil {
		name := ""
		if a.ModifierName != nil {
			name = *a.ModifierName
		}
		ticket.CategoryModifier = &models.CategoryModifierShort{ID: *a.ModifierID, Name: name}
	}
	if a.SiteID != nil {
		name := ""
		if a.SiteName != nil {
			name = *a.SiteName
		}
		ticket.Site = &models.SiteShort{ID: *a.SiteID, Name: name}
	}
}

// ticketSelectBase — общий SELECT с джойнами для постраничной выборки заявок
// (список заявок и drill-down статистики): единый набор колонок, включая
// COUNT(*) OVER() AS total_count для тотала страницы.
func ticketSelectBase() string {
	return fmt.Sprintf(`SELECT 
			t.id, t.title, t.description, t.status, t.priority, t.ticket_number, t.realm_id, t.due_date, t.closed_at, t.resolved_at, t.owner_muted, t.created_at, t.updated_at, t.duplicate_of, pt.ticket_number, t.previous_status,
			u_creator.id, u_creator.username AS creator_username, u_creator.first_name AS creator_first_name, u_creator.last_name AS creator_last_name, u_creator.internal_number AS creator_internal_number,
			u_owner.id, u_owner.username AS owner_username, u_owner.first_name AS owner_first_name, u_owner.last_name AS owner_last_name, u_owner.internal_number AS owner_internal_number,
			u_assignee.id, u_assignee.username AS assignee_username, u_assignee.first_name AS assignee_first_name, u_assignee.last_name AS assignee_last_name, u_assignee.internal_number AS assignee_internal_number,
			u_manager.id, u_manager.username AS manager_username, u_manager.first_name AS manager_first_name, u_manager.last_name AS manager_last_name, u_manager.internal_number AS manager_internal_number,
			g.id, g.name,
			c.id, c.name, cg.name AS category_group_name,
			cm.id AS modifier_id, cm.name AS modifier_name,
			s.id, s.name,
			e.id AS equipment_id, e.name AS equipment_name,
			lic.id AS license_id, lic.name AS license_name,
			COUNT(*) OVER() AS total_count
		FROM %s t
		JOIN %s u_creator ON t.creator_id = u_creator.id
		LEFT JOIN %s u_owner ON t.owner_id = u_owner.id
		LEFT JOIN %s u_assignee ON t.assignee_id = u_assignee.id
		LEFT JOIN %s u_manager ON t.manager_id = u_manager.id
		LEFT JOIN %s g ON t.group_id = g.id
		JOIN %s c ON t.category_id = c.id
		LEFT JOIN %s cg ON c.category_group_id = cg.id
		LEFT JOIN %s cm ON t.category_modifier_id = cm.id
		LEFT JOIN %s s ON t.site_id = s.id
		LEFT JOIN %s e ON t.equipment_id = e.id
		LEFT JOIN %s lic ON t.license_id = lic.id
		LEFT JOIN %s pt ON t.duplicate_of = pt.id`,
		Tables.Tickets, Tables.Users, Tables.Users, Tables.Users, Tables.Users,
		Tables.Groups, Tables.Categories, Tables.CategoryGroups, Tables.CategoryModifiers, Tables.Sites,
		Tables.Equipment, Tables.Licenses, Tables.Tickets,
	)
}

// scanTicketRow читает одну строку выдачи ticketSelectBase: заявку и total_count.
func scanTicketRow(row rowScanner) (*models.Ticket, int, error) {
	assoc := nullableTicketAssoc{}
	ticket := &models.Ticket{
		Site:     &models.SiteShort{},
		Category: &models.CategoryShort{},
		Creator:  models.UserShort{},
	}
	var total int
	if err := row.Scan(
		&ticket.ID, &ticket.Title, &ticket.Description,
		&ticket.Status, &ticket.Priority,
		&ticket.TicketNumber, &ticket.RealmID,
		&ticket.DueDate, &ticket.ClosedAt, &ticket.ResolvedAt, &ticket.OwnerMuted, &ticket.CreatedAt, &ticket.UpdatedAt,
		&ticket.DuplicateOf, &ticket.DuplicateOfNumber, &ticket.PreviousStatus,
		&ticket.Creator.ID, &ticket.Creator.Username, &ticket.Creator.FirstName, &ticket.Creator.LastName, &ticket.Creator.InternalNumber,
		&assoc.OwnerID, &assoc.OwnerUsername, &assoc.OwnerFirstName, &assoc.OwnerLastName, &assoc.OwnerInternalNumber,
		&assoc.AssigneeID, &assoc.AssigneeUsername, &assoc.AssigneeFirstName, &assoc.AssigneeLastName, &assoc.AssigneeInternalNumber,
		&assoc.ManagerID, &assoc.ManagerUsername, &assoc.ManagerFirstName, &assoc.ManagerLastName, &assoc.ManagerInternalNumber,
		&assoc.GroupID, &assoc.GroupName,
		&ticket.Category.ID, &ticket.Category.Name, &ticket.Category.CategoryGroupName,
		&assoc.ModifierID, &assoc.ModifierName,
		&assoc.SiteID, &assoc.SiteName,
		&assoc.EquipmentID, &assoc.EquipmentName,
		&assoc.LicenseID, &assoc.LicenseName,
		&total,
	); err != nil {
		return nil, 0, err
	}
	assoc.assign(ticket)
	return ticket, total, nil
}
