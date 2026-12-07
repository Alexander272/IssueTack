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
	ModifierID                                                                    *uuid.UUID
	ModifierName                                                                  *string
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
	if a.ModifierID != nil {
		name := ""
		if a.ModifierName != nil {
			name = *a.ModifierName
		}
		ticket.CategoryModifier = &models.CategoryModifierShort{ID: *a.ModifierID, Name: name}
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
		JOIN %s s ON t.site_id = s.id
		LEFT JOIN %s e ON t.equipment_id = e.id
		LEFT JOIN %s pt ON t.duplicate_of = pt.id`,
		Tables.Tickets, Tables.Users, Tables.Users, Tables.Users, Tables.Users,
		Tables.Groups, Tables.Categories, Tables.CategoryGroups, Tables.CategoryModifiers, Tables.Sites,
		Tables.Equipment, Tables.Tickets,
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
		&ticket.Site.ID, &ticket.Site.Name,
		&assoc.EquipmentID, &assoc.EquipmentName,
		&total,
	); err != nil {
		return nil, 0, err
	}
	assoc.assign(ticket)
	return ticket, total, nil
}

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
			e.id AS equipment_id, e.name AS equipment_name
		FROM %s t
		LEFT JOIN %s u_owner ON t.owner_id = u_owner.id
		JOIN %s u_creator ON t.creator_id = u_creator.id
		LEFT JOIN %s u_assignee ON t.assignee_id = u_assignee.id
		LEFT JOIN %s u_manager ON t.manager_id = u_manager.id
		LEFT JOIN %s g ON t.group_id = g.id
		JOIN %s c ON t.category_id = c.id
		LEFT JOIN %s cg ON c.category_group_id = cg.id
		LEFT JOIN %s cm ON t.category_modifier_id = cm.id
		JOIN %s s ON t.site_id = s.id
		LEFT JOIN %s e ON t.equipment_id = e.id
		LEFT JOIN %s pt ON t.duplicate_of = pt.id
		WHERE t.id = $1;`,
		Tables.Tickets, Tables.Users, Tables.Users, Tables.Users, Tables.Users,
		Tables.Groups, Tables.Categories, Tables.CategoryGroups, Tables.CategoryModifiers, Tables.Sites,
		Tables.Equipment, Tables.Tickets,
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
		&ticket.Site.ID, &ticket.Site.Name,
		&assoc.EquipmentID, &assoc.EquipmentName,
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

func (r *TicketRepo) Create(ctx context.Context, tx Tx, dto *models.TicketDTO) error {
	id := uuid.New()
	dto.ID = &id

	numberQuery := fmt.Sprintf(`INSERT INTO %s (realm_id, last_number) VALUES ($1, 1)
		ON CONFLICT (realm_id) DO UPDATE SET last_number = %s.last_number + 1
		RETURNING last_number`,
		Tables.TicketCounters, Tables.TicketCounters,
	)

	var ticketNumber int
	if err := r.getExec(tx).QueryRow(ctx, numberQuery, dto.RealmID).Scan(&ticketNumber); err != nil {
		return MapError(fmt.Errorf("failed to get next ticket number: %w", err))
	}
	dto.TicketNumber = ticketNumber

	query := fmt.Sprintf(`INSERT INTO %s (id, title, description, status, priority, site_id, category_id,
		category_modifier_id, creator_id, owner_id, group_id, assignee_id, manager_id, due_date, ticket_number, realm_id, owner_muted, equipment_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
		Tables.Tickets,
	)

	var siteID, categoryID any
	if dto.SiteID != uuid.Nil {
		siteID = dto.SiteID
	}
	if dto.CategoryID != uuid.Nil {
		categoryID = dto.CategoryID
	}

	_, err := r.getExec(tx).Exec(
		ctx, query, dto.ID, dto.Title, dto.Description, dto.Status, dto.Priority, siteID, categoryID,
		dto.CategoryModifierID, dto.CreatorID, dto.OwnerID, dto.GroupID, dto.AssigneeID, dto.ManagerID, dto.DueDate, ticketNumber, dto.RealmID, dto.OwnerMuted, dto.EquipmentID,
	)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

func (r *TicketRepo) Update(ctx context.Context, tx Tx, dto *models.TicketDTO) error {
	sets := make([]string, 0, 12)
	args := []any{dto.ID}
	n := 1

	add := func(jsonKey, column string, value any) {
		if !dto.HasField(jsonKey) {
			return
		}
		n++
		sets = append(sets, fmt.Sprintf("%s=$%d", column, n))
		args = append(args, value)
	}

	add("title", "title", dto.Title)
	add("description", "description", dto.Description)
	add("status", "status", dto.Status)
	add("priority", "priority", dto.Priority)
	add("siteId", "site_id", dto.SiteID)
	add("categoryId", "category_id", dto.CategoryID)
	add("categoryModifierId", "category_modifier_id", dto.CategoryModifierID)
	add("groupId", "group_id", dto.GroupID)
	add("assigneeId", "assignee_id", dto.AssigneeID)
	add("managerId", "manager_id", dto.ManagerID)
	add("ownerId", "owner_id", dto.OwnerID)
	add("ownerMuted", "owner_muted", dto.OwnerMuted)
	add("dueDate", "due_date", dto.DueDate)
	add("closedAt", "closed_at", dto.ClosedAt)
	add("resolvedAt", "resolved_at", dto.ResolvedAt)
	add("equipmentId", "equipment_id", dto.EquipmentID)

	if len(sets) == 0 {
		return nil
	}

	query := fmt.Sprintf(`UPDATE %s SET %s, updated_at=NOW() WHERE id=$1`,
		Tables.Tickets, strings.Join(sets, ", "),
	)

	_, err := r.getExec(tx).Exec(ctx, query, args...)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

func (r *TicketRepo) Delete(ctx context.Context, tx Tx, dto *models.DeleteTicketDTO) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE id = $1`, Tables.Tickets)

	_, err := r.getExec(tx).Exec(ctx, query, dto.ID)
	if err != nil {
		return MapError(fmt.Errorf("failed to execute query: %w", err))
	}
	return nil
}

// CloseResolved закрывает «зависшие» resolved-заявки и возвращает их идентификаторы:
// по ним сервис в той же транзакции снимает temporary-пины. Список id нужен именно
// транзакции, а не вызывающему: без него очистку пришлось бы делать отдельным запросом.
func (r *TicketRepo) CloseResolved(ctx context.Context, tx Tx, cutoff time.Time) ([]uuid.UUID, error) {
	query := fmt.Sprintf(`UPDATE %s SET status='closed', closed_at=COALESCE(closed_at, NOW()), updated_at=NOW()
		WHERE status='resolved' AND resolved_at IS NOT NULL AND resolved_at <= $1
		RETURNING id`, Tables.Tickets)

	rows, err := r.getExec(tx).Query(ctx, query, cutoff)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to auto-close resolved tickets: %w", err))
	}
	defer rows.Close()

	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, MapError(fmt.Errorf("scan closed ticket id: %w", err))
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("rows iteration error: %w", err))
	}
	return ids, nil
}

// CountNotClosedByGroup возвращает количество незакрытых заявок в группе.
func (r *TicketRepo) CountNotClosedByGroup(ctx context.Context, groupID uuid.UUID) (int, error) {
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s
		WHERE group_id = $1 AND status NOT IN ('closed', 'cancelled')`, Tables.Tickets)

	var count int
	if err := r.db.QueryRow(ctx, query, groupID).Scan(&count); err != nil {
		return 0, MapError(fmt.Errorf("failed to count not closed tickets by group: %w", err))
	}
	return count, nil
}

// CountNotClosedByCategory возвращает количество незакрытых заявок в категории.
func (r *TicketRepo) CountNotClosedByCategory(ctx context.Context, categoryID uuid.UUID) (int, error) {
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s
		WHERE category_id = $1 AND status NOT IN ('closed', 'cancelled')`, Tables.Tickets)

	var count int
	if err := r.db.QueryRow(ctx, query, categoryID).Scan(&count); err != nil {
		return 0, MapError(fmt.Errorf("failed to count not closed tickets by category: %w", err))
	}
	return count, nil
}

// GetNotifiers возвращает только явный список «Уведомлять» заявки. Наблюдатели
// дублей лежат в отдельной таблице и сюда не попадают: этот список редактируется
// формой и полностью перезаписывается SyncNotifiers.
func (r *TicketRepo) GetNotifiers(ctx context.Context, ticketID uuid.UUID) ([]models.UserShort, error) {
	query := fmt.Sprintf(`SELECT u.id, u.username, u.first_name, u.last_name, u.internal_number
		FROM %s tn
		JOIN %s u ON u.id = tn.user_id
		WHERE tn.ticket_id = $1
		ORDER BY tn.created_at ASC, u.last_name ASC, u.first_name ASC`,
		Tables.TicketNotifiers, Tables.Users,
	)
	return r.queryNotifiers(ctx, query, ticketID)
}

// GetDuplicateNotifiers возвращает неявных наблюдателей: авторов и заказчиков
// дублей этой заявки. Один пользователь может быть наблюдателем нескольких
// дублей — в выдаче он остаётся одной строкой.
func (r *TicketRepo) GetDuplicateNotifiers(ctx context.Context, ticketID uuid.UUID) ([]models.UserShort, error) {
	query := fmt.Sprintf(`SELECT u.id, u.username, u.first_name, u.last_name, u.internal_number
		FROM (
			SELECT user_id, MIN(created_at) AS created_at FROM %s
			WHERE primary_ticket_id = $1 GROUP BY user_id
		) dtn
		JOIN %s u ON u.id = dtn.user_id
		ORDER BY dtn.created_at ASC, u.last_name ASC, u.first_name ASC`,
		Tables.TicketDuplicateNotifiers, Tables.Users,
	)
	return r.queryNotifiers(ctx, query, ticketID)
}

func (r *TicketRepo) queryNotifiers(ctx context.Context, query string, args ...any) ([]models.UserShort, error) {
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, MapError(fmt.Errorf("failed to get ticket notifiers: %w", err))
	}
	defer rows.Close()

	notifiers := []models.UserShort{}
	for rows.Next() {
		var u models.UserShort
		if err := rows.Scan(&u.ID, &u.Username, &u.FirstName, &u.LastName, &u.InternalNumber); err != nil {
			return nil, MapError(fmt.Errorf("failed to scan ticket notifier: %w", err))
		}
		notifiers = append(notifiers, u)
	}
	if err := rows.Err(); err != nil {
		return nil, MapError(fmt.Errorf("ticket notifiers rows error: %w", err))
	}
	return notifiers, nil
}

// SyncNotifiers полностью заменяет список «Уведомлять» заявки переданным набором
// пользователей. Пустой список очищает наблюдателей. Дубликаты игнорируются.
func (r *TicketRepo) SyncNotifiers(ctx context.Context, tx Tx, ticketID uuid.UUID, actorID uuid.UUID, userIDs []uuid.UUID) error {
	exec := r.getExec(tx)

	delQuery := fmt.Sprintf(`DELETE FROM %s WHERE ticket_id = $1`, Tables.TicketNotifiers)
	if _, err := exec.Exec(ctx, delQuery, ticketID); err != nil {
		return MapError(fmt.Errorf("failed to clear ticket notifiers: %w", err))
	}
	if len(userIDs) == 0 {
		return nil
	}

	// Дедупликация и отсев nil-uuid на стороне приложения, чтобы не плодить
	// лишние конфликты/ошибки в БД.
	seen := make(map[uuid.UUID]struct{}, len(userIDs))
	uniq := make([]uuid.UUID, 0, len(userIDs))
	for _, id := range userIDs {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return nil
	}

	query := fmt.Sprintf(`INSERT INTO %s (ticket_id, user_id, added_by)
		SELECT $1, uid, $2 FROM UNNEST($3::uuid[]) AS uid
		ON CONFLICT (ticket_id, user_id) DO NOTHING`, Tables.TicketNotifiers)

	if _, err := exec.Exec(ctx, query, ticketID, actorID, uniq); err != nil {
		return MapError(fmt.Errorf("failed to insert ticket notifiers: %w", err))
	}
	return nil
}

// IsNotifier сообщает, состоит ли пользователь в списке «Уведомлять» заявки
// (включая наблюдателей дублей этой заявки).
func (r *TicketRepo) IsNotifier(ctx context.Context, ticketID, userID uuid.UUID) (bool, error) {
	query := fmt.Sprintf(`SELECT EXISTS(
			SELECT 1 FROM %s WHERE ticket_id = $1 AND user_id = $2
			UNION ALL
			SELECT 1 FROM %s WHERE primary_ticket_id = $1 AND user_id = $2)`,
		Tables.TicketNotifiers, Tables.TicketDuplicateNotifiers)

	var exists bool
	if err := r.db.QueryRow(ctx, query, ticketID, userID).Scan(&exists); err != nil {
		return false, MapError(fmt.Errorf("failed to check ticket notifier: %w", err))
	}
	return exists, nil
}
