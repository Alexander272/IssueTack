package equipment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/pkg/error_bot"
	"github.com/google/uuid"
)

// EquipmentOperationTaskService — правила автоматических задач после операций
// с оборудованием (выдача/возврат). Правила живут в БД и правятся из UI, а не в
// некоммитимом config.yaml; при отсутствии правил реалма остаётся старый
// fallback на реквизиты из конфигурации (см. EquipmentService.createERPTicket).
type EquipmentOperationTaskService struct {
	repo    repository.Equipment
	tm      txmanager.Manager
	tickets TicketCreator
}

func NewEquipmentOperationTaskService(repo repository.Equipment, tm txmanager.Manager, tickets TicketCreator) *EquipmentOperationTaskService {
	return &EquipmentOperationTaskService{repo: repo, tm: tm, tickets: tickets}
}

// EquipmentOperationTasks — интерфейс правил автоматических задач после
// операций с оборудованием: CRUD правил (HTTP), запуск по операции после
// коммита выдачи/возврата и фоновые проверки сроков (планировщик). Узкий
// срез OperationTaskRunner ниже остаётся для EquipmentService.
type EquipmentOperationTasks interface {
	RunForOperation(ctx context.Context, op models.EquipmentOperation, equipmentID, realmID uuid.UUID, actor *models.Actor) bool
	GetOperationTasks(ctx context.Context, realmID uuid.UUID, operation *models.EquipmentOperation) ([]*models.EquipmentOperationTask, error)
	GetOperationTaskByID(ctx context.Context, id uuid.UUID, realmID uuid.UUID) (*models.EquipmentOperationTask, error)
	CreateOperationTask(ctx context.Context, dto *models.EquipmentOperationTaskDTO) (*models.EquipmentOperationTask, error)
	UpdateOperationTask(ctx context.Context, dto *models.EquipmentOperationTaskDTO) error
	DeleteOperationTask(ctx context.Context, dto *models.DelEquipmentOperationTaskDTO) error
	ProcessServiceLifeExpiring(ctx context.Context, now time.Time, notifyBefore time.Duration) error
	ProcessReturnDueExpiring(ctx context.Context, now time.Time, notifyBefore time.Duration) error
}

var _ EquipmentOperationTasks = (*EquipmentOperationTaskService)(nil)

// OperationTaskRunner — узкий срез для EquipmentService: после коммита выдачи
// или возврата он спрашивает, есть ли правила для этой операции. Возвращаемое
// значение сообщает, что правила «властвуют» (список прочитан, пусть и пустым
// или с выключенными записями) и fallback на конфиг применять не нужно.
type OperationTaskRunner interface {
	RunForOperation(ctx context.Context, op models.EquipmentOperation, equipmentID, realmID uuid.UUID, actor *models.Actor) bool
}

var _ OperationTaskRunner = (*EquipmentOperationTaskService)(nil)

// RunForOperation запускает включённые правила операции. Ошибки не пробрасываются
// наверх: операция выдачи/возврата уже закоммичена, и её сбой не должен
// выглядеть как неудавшаяся. Как и у ERP-заявки, сбой уходит в error_bot.BestEffort.
func (s *EquipmentOperationTaskService) RunForOperation(ctx context.Context, op models.EquipmentOperation, equipmentID, realmID uuid.UUID, actor *models.Actor) bool {
	if s.repo == nil {
		return false
	}

	tasks, err := s.repo.GetOperationTasks(ctx, realmID, &op)
	if err != nil {
		error_bot.BestEffort("failed to load equipment operation tasks", err, map[string]string{
			"equipment_id": equipmentID.String(),
			"operation":    string(op),
		})
		// Правила есть источник истины: при сбое чтения не подменяем их конфигом.
		return true
	}
	if len(tasks) == 0 {
		// Ни одного правила — реалм живёт по старой конфигурации.
		return false
	}
	enabled := make([]*models.EquipmentOperationTask, 0, len(tasks))
	for _, task := range tasks {
		if task.Enabled && task.Action == models.EquipmentActionCreateTicket {
			enabled = append(enabled, task)
		}
	}
	if len(enabled) == 0 || s.tickets == nil || actor == nil {
		return true
	}

	// Единицу читаем заново: к моменту вызова операция уже закоммичена, и в
	// описании заявки должен быть новый держатель. Площадка берётся из единицы —
	// не из правила и не из заказчика.
	eq, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: equipmentID, RealmID: realmID})
	if err != nil || eq == nil {
		error_bot.BestEffort("failed to load equipment for operation task", err, map[string]string{
			"equipment_id": equipmentID.String(),
			"operation":    string(op),
		})
		return true
	}

	var siteID uuid.UUID
	if eq.SiteID != nil {
		siteID = *eq.SiteID
	}

	for _, task := range enabled {
		title, description := task.Title, task.Description
		if title == "" || description == "" {
			defaultTitle, defaultDescription := erpTicketContent(erpOperation(op), eq)
			if title == "" {
				title = defaultTitle
			}
			if description == "" {
				description = defaultDescription
			}
		}

		// Пустой/невалидный приоритет правила — пустой у заявки: TicketService
		// подставит дефолт категории.
		priority := models.Priority(task.Priority)
		if !priority.IsValid() {
			priority = ""
		}
		dto := &models.TicketDTO{
			Title:       title,
			Description: description,
			Status:      models.StatusOpen,
			Priority:    priority,
			RealmID:     &eq.RealmID,
			SiteID:      siteID,
			CategoryID:  task.CategoryID,
			CreatorID:   actor.ID,
			// Заказчик и исполнитель — тот, кто провёл операцию: заявка «для себя».
			// Пустой AssigneeID ушёл бы в autoAssign и отдал бы её ответственному
			// группы, а не кладовщику.
			OwnerID:     &actor.ID,
			AssigneeID:  &actor.ID,
			EquipmentID: &eq.ID,
			Actor:       actor,
			DueDate:     operationDueDate(task.DueDays),
		}
		if err := s.createTicket(ctx, dto); err != nil {
			error_bot.BestEffort("failed to create equipment operation ticket", err, map[string]string{
				"equipment_id": equipmentID.String(),
				"operation":    string(op),
				"rule_id":      task.ID.String(),
			})
		}
	}
	return true
}

// GetOperationTasks — список правил реалма, опционально filtered по операции.
func (s *EquipmentOperationTaskService) GetOperationTasks(ctx context.Context, realmID uuid.UUID, operation *models.EquipmentOperation) ([]*models.EquipmentOperationTask, error) {
	return s.repo.GetOperationTasks(ctx, realmID, operation)
}

// GetOperationTaskByID — правило по id.
func (s *EquipmentOperationTaskService) GetOperationTaskByID(ctx context.Context, id uuid.UUID, realmID uuid.UUID) (*models.EquipmentOperationTask, error) {
	return s.repo.GetOperationTaskByID(ctx, nil, id, realmID)
}

// CreateOperationTask создаёт правило после проверки обязательных полей.
func (s *EquipmentOperationTaskService) CreateOperationTask(ctx context.Context, dto *models.EquipmentOperationTaskDTO) (*models.EquipmentOperationTask, error) {
	if err := validateOperationTask(dto); err != nil {
		return nil, err
	}

	var task *models.EquipmentOperationTask
	err := s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		var txErr error
		task, txErr = s.repo.CreateOperationTask(ctx, tx, dto)
		return txErr
	})
	if err != nil {
		return nil, err
	}
	return task, nil
}

// UpdateOperationTask правит правило; id и realm приходят из маршрута/заголовка.
func (s *EquipmentOperationTaskService) UpdateOperationTask(ctx context.Context, dto *models.EquipmentOperationTaskDTO) error {
	if dto.ID == nil || *dto.ID == uuid.Nil {
		return models.ErrNotValid
	}
	if err := validateOperationTask(dto); err != nil {
		return err
	}
	return s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		return s.repo.UpdateOperationTask(ctx, tx, dto)
	})
}

// DeleteOperationTask удаляет правило.
func (s *EquipmentOperationTaskService) DeleteOperationTask(ctx context.Context, dto *models.DelEquipmentOperationTaskDTO) error {
	if dto.ID == uuid.Nil || dto.RealmID == uuid.Nil {
		return models.ErrNotValid
	}
	return s.repo.DeleteOperationTask(ctx, dto)
}

func validateOperationTask(dto *models.EquipmentOperationTaskDTO) error {
	if dto == nil || dto.RealmID == uuid.Nil {
		return models.ErrNotValid
	}
	if dto.Name == "" || !dto.Operation.IsValid() || dto.CategoryID == uuid.Nil {
		return models.ErrNotValid
	}
	if dto.Action == "" {
		// Клиент может не слать действие: пока единственное — создать заявку.
		dto.Action = models.EquipmentActionCreateTicket
	}
	if !dto.Action.IsValid() {
		return models.ErrNotValid
	}
	// Пустой приоритет — легален: TicketService подставит дефолт категории.
	// Невалидная строка — отказ, а не молчаливая замена на medium.
	if dto.Priority != "" && !models.Priority(dto.Priority).IsValid() {
		return models.ErrNotValid
	}
	if dto.DueDays < 0 {
		return models.ErrNotValid
	}
	return nil
}

// operationDueDate — срок выполнения заявки по правилу: DueDays дней от
// создания; 0 — без срока.
func operationDueDate(days int) *time.Time {
	if days <= 0 {
		return nil
	}
	due := time.Now().UTC().AddDate(0, 0, days)
	return &due
}

// createTicket создаёт заявку правила; если актор не вправе ставить срок,
// повторяем без него (как периодические задачи): срок — необязательный
// реквизит, его отсутствие не должно ронять создание всей заявки.
func (s *EquipmentOperationTaskService) createTicket(ctx context.Context, dto *models.TicketDTO) error {
	err := s.tickets.Create(ctx, dto)
	if err == nil || dto.DueDate == nil || !errors.Is(err, models.ErrPermissionDenied) {
		return err
	}
	dto.DueDate = nil
	return s.tickets.Create(ctx, dto)
}

// ProcessServiceLifeExpiring создаёт заявки по правилам service_life_expiring
// для оборудования, у которого приближается окончание срока эксплуатации.
// notifyBefore задаёт общий горизонт поиска; правило срабатывает, когда до
// service_life_until остаётся не больше DaysBefore дней. Дедупликация —
// по equipment_reminder_last_sent (одна заявка на пару оборудование+правило).
func (s *EquipmentOperationTaskService) ProcessServiceLifeExpiring(ctx context.Context, now time.Time, notifyBefore time.Duration) error {
	if s.repo == nil || s.tickets == nil {
		return nil
	}
	if notifyBefore <= 0 {
		notifyBefore = 30 * 24 * time.Hour
	}

	items, err := s.repo.GetExpiringServiceLife(ctx, now.Add(notifyBefore))
	if err != nil {
		return fmt.Errorf("failed to get expiring service life equipment: %w", err)
	}

	rulesByRealm := map[uuid.UUID][]*models.EquipmentOperationTask{}
	for _, item := range items {
		if _, ok := rulesByRealm[item.RealmID]; ok {
			continue
		}
		op := models.EquipmentOperationServiceLifeExpiring
		rules, err := s.repo.GetOperationTasks(ctx, item.RealmID, &op)
		if err != nil {
			error_bot.BestEffort("failed to load service life operation tasks", err, map[string]string{"realm_id": item.RealmID.String()})
			rulesByRealm[item.RealmID] = nil
			continue
		}
		enabled := make([]*models.EquipmentOperationTask, 0, len(rules))
		for _, r := range rules {
			if r.Enabled && r.Action == models.EquipmentActionCreateTicket {
				enabled = append(enabled, r)
			}
		}
		rulesByRealm[item.RealmID] = enabled
	}

	for _, item := range items {
		rules := rulesByRealm[item.RealmID]
		for _, rule := range rules {
			days := rule.DaysBefore
			if days < 0 {
				days = 0
			}
			deadline := now.AddDate(0, 0, days)
			if item.ServiceLifeUntil.After(deadline) {
				continue
			}
			event := fmt.Sprintf("sl_task:%s", rule.ID.String())
			ok, err := s.repo.CanSendEquipmentReminder(ctx, item.EquipmentID, event, 365*24*time.Hour)
			if err != nil {
				error_bot.BestEffort("failed to check service life task dedup", err, map[string]string{"equipment_id": item.EquipmentID.String()})
				continue
			}
			if !ok {
				continue
			}
			if err := s.createServiceLifeTicket(ctx, item, rule); err != nil {
				error_bot.BestEffort("failed to create service life expiry ticket", err, map[string]string{
					"equipment_id": item.EquipmentID.String(),
					"rule_id":      rule.ID.String(),
				})
			}
		}
	}
	return nil
}

func (s *EquipmentOperationTaskService) createServiceLifeTicket(ctx context.Context, item *models.EquipmentServiceLifeExpiry, rule *models.EquipmentOperationTask) error {
	actorID := uuid.Nil
	if item.CreatedBy != nil {
		actorID = *item.CreatedBy
	}
	if actorID == uuid.Nil {
		return fmt.Errorf("equipment %s has no creator for service life task", item.EquipmentID)
	}

	title := rule.Title
	description := rule.Description
	if title == "" {
		title = fmt.Sprintf("Окончание срока эксплуатации: %s", item.Name)
	}
	if description == "" {
		inv := ""
		if item.InventoryNumber != nil && *item.InventoryNumber != "" {
			inv = fmt.Sprintf(" (инв. № %s)", *item.InventoryNumber)
		}
		description = fmt.Sprintf("У оборудования «%s»%s приближается окончание срока эксплуатации (%s).", item.Name, inv, item.ServiceLifeUntil.Format("02.01.2006"))
	}

	priority := models.Priority(rule.Priority)
	if !priority.IsValid() {
		priority = ""
	}

	var siteID uuid.UUID
	if item.SiteID != nil {
		siteID = *item.SiteID
	}

	dto := &models.TicketDTO{
		Title:       title,
		Description: description,
		Status:      models.StatusOpen,
		Priority:    priority,
		RealmID:     &item.RealmID,
		SiteID:      siteID,
		CategoryID:  rule.CategoryID,
		CreatorID:   actorID,
		OwnerID:     &actorID,
		AssigneeID:  &actorID,
		EquipmentID: &item.EquipmentID,
		Actor:       &models.Actor{ID: actorID},
		DueDate:     operationDueDate(rule.DueDays),
	}
	if err := s.createTicket(ctx, dto); err != nil {
		return err
	}
	return nil
}

// ProcessReturnDueExpiring создаёт заявки по правилам return_due_expiring для
// открытых выдач, у которых приближается срок возврата. notifyBefore — общий
// горизонт поиска; правило срабатывает, когда до return_due_at остаётся не
// больше DaysBefore дней. Дедупликация — по equipment_reminder_last_sent, ключ
// включает id выдачи: возврат и повторная выдача с новым сроком снова создадут
// заявку, а повторный прогон cron по той же выдаче — нет.
func (s *EquipmentOperationTaskService) ProcessReturnDueExpiring(ctx context.Context, now time.Time, notifyBefore time.Duration) error {
	if s.repo == nil || s.tickets == nil {
		return nil
	}
	if notifyBefore <= 0 {
		notifyBefore = 30 * 24 * time.Hour
	}

	items, err := s.repo.GetReturnDueExpiring(ctx, now.Add(notifyBefore))
	if err != nil {
		return fmt.Errorf("failed to get expiring equipment returns: %w", err)
	}

	rulesByRealm := map[uuid.UUID][]*models.EquipmentOperationTask{}
	for _, item := range items {
		if _, ok := rulesByRealm[item.RealmID]; ok {
			continue
		}
		op := models.EquipmentOperationReturnDueExpiring
		rules, err := s.repo.GetOperationTasks(ctx, item.RealmID, &op)
		if err != nil {
			error_bot.BestEffort("failed to load return due operation tasks", err, map[string]string{"realm_id": item.RealmID.String()})
			rulesByRealm[item.RealmID] = nil
			continue
		}
		enabled := make([]*models.EquipmentOperationTask, 0, len(rules))
		for _, r := range rules {
			if r.Enabled && r.Action == models.EquipmentActionCreateTicket {
				enabled = append(enabled, r)
			}
		}
		rulesByRealm[item.RealmID] = enabled
	}

	for _, item := range items {
		rules := rulesByRealm[item.RealmID]
		for _, rule := range rules {
			days := rule.DaysBefore
			if days < 0 {
				days = 0
			}
			deadline := now.AddDate(0, 0, days)
			if item.ReturnDueAt.After(deadline) {
				continue
			}
			event := fmt.Sprintf("rd_task:%s:%s", rule.ID.String(), item.AssignmentID.String())
			ok, err := s.repo.CanSendEquipmentReminder(ctx, item.EquipmentID, event, 365*24*time.Hour)
			if err != nil {
				error_bot.BestEffort("failed to check return due task dedup", err, map[string]string{"equipment_id": item.EquipmentID.String()})
				continue
			}
			if !ok {
				continue
			}
			if err := s.createReturnDueTicket(ctx, item, rule); err != nil {
				error_bot.BestEffort("failed to create return due expiry ticket", err, map[string]string{
					"equipment_id": item.EquipmentID.String(),
					"rule_id":      rule.ID.String(),
				})
			}
		}
	}
	return nil
}

func (s *EquipmentOperationTaskService) createReturnDueTicket(ctx context.Context, item *models.EquipmentDueReturn, rule *models.EquipmentOperationTask) error {
	// Автор заявки — тот, кто оформил выдачу. Если его в данных нет (например,
	// старая строка), берём автора единицы: без актора TicketService.Create
	// откажет, а задача должна отработать.
	actorID := item.IssuedBy
	if actorID == uuid.Nil && item.CreatedBy != nil {
		actorID = *item.CreatedBy
	}
	if actorID == uuid.Nil {
		return fmt.Errorf("equipment %s has no actor for return due task", item.EquipmentID)
	}

	title := rule.Title
	description := rule.Description
	if title == "" {
		title = fmt.Sprintf("Срок возврата оборудования: %s", item.Name)
	}
	if description == "" {
		inv := ""
		if item.InventoryNumber != nil && *item.InventoryNumber != "" {
			inv = fmt.Sprintf(" (инв. № %s)", *item.InventoryNumber)
		}
		holder := item.HolderName
		if holder == "" {
			holder = "не указан"
		}
		if item.SiteName != "" {
			holder = fmt.Sprintf("%s, %s", holder, item.SiteName)
		}
		description = fmt.Sprintf("У оборудования «%s»%s %s истекает срок возврата. Закреплено за: %s.",
			item.Name, inv, item.ReturnDueAt.Format("02.01.2006"), holder)
	}

	priority := models.Priority(rule.Priority)
	if !priority.IsValid() {
		priority = ""
	}

	var siteID uuid.UUID
	if item.SiteID != nil {
		siteID = *item.SiteID
	}

	dto := &models.TicketDTO{
		Title:       title,
		Description: description,
		Status:      models.StatusOpen,
		Priority:    priority,
		RealmID:     &item.RealmID,
		SiteID:      siteID,
		CategoryID:  rule.CategoryID,
		CreatorID:   actorID,
		OwnerID:     &actorID,
		AssigneeID:  &actorID,
		EquipmentID: &item.EquipmentID,
		Actor:       &models.Actor{ID: actorID},
		DueDate:     operationDueDate(rule.DueDays),
	}
	return s.createTicket(ctx, dto)
}
