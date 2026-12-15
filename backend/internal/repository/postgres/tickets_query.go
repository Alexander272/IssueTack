package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

func (r *TicketRepo) Get(ctx context.Context, req *models.TicketFilter) ([]*models.Ticket, int, error) {
	w := &whereBuilder{}
	w.sites(req.SiteIDs)
	w.statuses(req.Status, req.Statuses)
	w.duplicates(req.Duplicates)
	eq(w, "t.owner_id", req.OwnerID)
	eq(w, "t.assignee_id", req.AssigneeID)
	w.groups(req.GroupIDs, req.IncludeUngroupedAssignedTo)
	eq(w, "t.creator_id", req.CreatorID)
	w.creatorOrOwner(req.CreatedOrOwnedBy)
	w.readableBy(req.ReadableBy)
	eq(w, "t.ticket_number", req.Number)
	eq(w, "t.realm_id", req.RealmID)
	w.search(req.Search)
	w.dueDate(req.DueDateFrom, req.DueDateTo)
	w.closedAt(req.ClosedAtFrom, req.ClosedAtTo)
	w.priorities(req.Priorities)
	eq(w, "t.equipment_id", req.EquipmentID)
	eq(w, "t.license_id", req.LicenseID)
	// Избранные пользователя не режутся по статусам вкладки: звезда ставится на любой
	// статус (включая закрытые), пин — только на активные (проверка в сервисе
	// избранного). Archived при этом остаётся — он включает пагинацию архива.
	if req.FavoritesByUser == nil {
		w.statusMode(req.Archived, req.ArchiveWithResolved, req.AllStatuses)
	}
	w.myWork(req.MyWork)
	w.favorites(req.FavoritesByUser, req.FavoriteType)

	query := ticketSelectBase()
	if len(w.clauses) > 0 {
		query += " WHERE " + strings.Join(w.clauses, " AND ")
	}

	sort := ""
	if req.Sort != nil {
		sort = *req.Sort
	}
	query += buildOrderBy(sort)

	if req.Archived != nil && *req.Archived {
		limit := req.Limit
		if limit <= 0 {
			limit = 20
		}
		w.idx++
		query += fmt.Sprintf(" LIMIT $%d", w.idx)
		w.args = append(w.args, limit)

		offset := req.Offset
		if offset < 0 {
			offset = 0
		}
		w.idx++
		query += fmt.Sprintf(" OFFSET $%d", w.idx)
		w.args = append(w.args, offset)
	}

	rows, err := r.db.Query(ctx, query, w.args...)
	if err != nil {
		return nil, 0, MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	defer rows.Close()

	data := []*models.Ticket{}
	total := 0
	for rows.Next() {
		ticket, rowTotal, err := scanTicketRow(rows)
		if err != nil {
			return nil, 0, MapError(fmt.Errorf("scan row error: %w", err))
		}
		total = rowTotal
		data = append(data, ticket)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return data, total, nil
}

func (r *TicketRepo) GetByID(ctx context.Context, req *models.GetTicketByIdDTO) (*models.Ticket, error) {
	query := fmt.Sprintf(`SELECT 
			t.id, t.title, t.description, t.status, t.priority, t.ticket_number, t.realm_id, t.due_date, t.closed_at, t.resolved_at, t.owner_muted, t.created_at, t.updated_at, t.duplicate_of, pt.ticket_number, t.previous_status,
			-- Данные владельца
			u_owner.id, u_owner.username AS owner_username, u_owner.first_name AS owner_first_name, u_owner.last_name AS owner_last_name, u_owner.internal_number AS owner_internal_number,
			-- Данные создателя
			u_creator.id, u_creator.username AS creator_username, u_creator.first_name AS creator_first_name, u_creator.last_name AS creator_last_name, u_creator.internal_number AS creator_internal_number,
			-- Данные исполнителя (может быть null)
			u_assignee.id, u_assignee.username AS assignee_username, u_assignee.first_name AS assignee_first_name, u_assignee.last_name AS assignee_last_name, u_assignee.internal_number AS assignee_internal_number,
			-- Данные менеджера (может быть null)
			u_manager.id, u_manager.username AS manager_username, u_manager.first_name AS manager_first_name, u_manager.last_name AS manager_last_name, u_manager.internal_number AS manager_internal_number,
			-- Данные группы
			g.id, g.name,
			-- Данные категории
			c.id, c.name, cg.name AS category_group_name,
			-- Данные подкатегории
			cm.id AS modifier_id, cm.name AS modifier_name,
			-- Данные площадки
			s.id, s.name,
			e.id AS equipment_id, e.name AS equipment_name,
			lic.id AS license_id, lic.name AS license_name
		FROM %s t
		LEFT JOIN %s u_owner ON t.owner_id = u_owner.id
		JOIN %s u_creator ON t.creator_id = u_creator.id
		LEFT JOIN %s u_assignee ON t.assignee_id = u_assignee.id
		LEFT JOIN %s u_manager ON t.manager_id = u_manager.id
		LEFT JOIN %s g ON t.group_id = g.id
		JOIN %s c ON t.category_id = c.id
		LEFT JOIN %s cg ON c.category_group_id = cg.id
		LEFT JOIN %s cm ON t.category_modifier_id = cm.id
		LEFT JOIN %s s ON t.site_id = s.id
		LEFT JOIN %s e ON t.equipment_id = e.id
		LEFT JOIN %s lic ON t.license_id = lic.id
		LEFT JOIN %s pt ON t.duplicate_of = pt.id
		WHERE t.id = $1;`,
		Tables.Tickets, Tables.Users, Tables.Users, Tables.Users, Tables.Users,
		Tables.Groups, Tables.Categories, Tables.CategoryGroups, Tables.CategoryModifiers, Tables.Sites,
		Tables.Equipment, Tables.Licenses, Tables.Tickets,
	)

	ticket := &models.Ticket{
		Site:     &models.SiteShort{},
		Category: &models.CategoryShort{},
		Creator:  models.UserShort{},
	}

	assoc := nullableTicketAssoc{}
	if err := r.db.QueryRow(ctx, query, req.ID).Scan(
		&ticket.ID, &ticket.Title, &ticket.Description, &ticket.Status, &ticket.Priority,
		&ticket.TicketNumber, &ticket.RealmID,
		&ticket.DueDate, &ticket.ClosedAt, &ticket.ResolvedAt, &ticket.OwnerMuted, &ticket.CreatedAt, &ticket.UpdatedAt,
		&ticket.DuplicateOf, &ticket.DuplicateOfNumber, &ticket.PreviousStatus,
		&assoc.OwnerID, &assoc.OwnerUsername, &assoc.OwnerFirstName, &assoc.OwnerLastName, &assoc.OwnerInternalNumber,
		&ticket.Creator.ID, &ticket.Creator.Username, &ticket.Creator.FirstName, &ticket.Creator.LastName, &ticket.Creator.InternalNumber,
		&assoc.AssigneeID, &assoc.AssigneeUsername, &assoc.AssigneeFirstName, &assoc.AssigneeLastName, &assoc.AssigneeInternalNumber,
		&assoc.ManagerID, &assoc.ManagerUsername, &assoc.ManagerFirstName, &assoc.ManagerLastName, &assoc.ManagerInternalNumber,
		&assoc.GroupID, &assoc.GroupName,
		&ticket.Category.ID, &ticket.Category.Name, &ticket.Category.CategoryGroupName,
		&assoc.ModifierID, &assoc.ModifierName,
		&assoc.SiteID, &assoc.SiteName,
		&assoc.EquipmentID, &assoc.EquipmentName,
		&assoc.LicenseID, &assoc.LicenseName,
	); err != nil {
		return nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}

	assoc.assign(ticket)

	notifiers, err := r.GetNotifiers(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	ticket.Notifiers = notifiers

	// Неявные наблюдатели дублей приходят отдельным полем: они не должны
	// попадать в форму «Уведомлять» и перезаписываться при SyncNotifiers.
	duplicateNotifiers, err := r.GetDuplicateNotifiers(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	ticket.DuplicateNotifiers = duplicateNotifiers

	return ticket, nil
}

// GetRealmIDByTicketID возвращает реалм заявки без проверки доступа.
// Используется deep-link страницей плагина, где канал ещё не известен:
// реалм нужен, чтобы выполнить последующую проверку прав в TicketService.GetByID.
func (r *TicketRepo) GetRealmIDByTicketID(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	query := fmt.Sprintf(`SELECT realm_id FROM %s WHERE id = $1;`, Tables.Tickets)

	var realmID uuid.UUID
	if err := r.db.QueryRow(ctx, query, id).Scan(&realmID); err != nil {
		return uuid.Nil, MapError(fmt.Errorf("failed to execute query: %w", err))
	}

	return realmID, nil
}
