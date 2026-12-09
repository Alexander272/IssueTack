package tickets

import (
	"context"
	"fmt"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/Alexander272/IssueTrack/backend/internal/repository/postgres"
	"github.com/Alexander272/IssueTrack/backend/internal/services/calendar"
	"github.com/Alexander272/IssueTrack/backend/internal/services/catalog"
	"github.com/Alexander272/IssueTrack/backend/internal/services/notifications"
	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"
	"github.com/Alexander272/IssueTrack/backend/internal/services/users"
	"github.com/google/uuid"
)

// PeriodicTaskCompletionHook — уведомление сервиса периодических задач о том,
// что порожденная заявка завершена. Нужно режиму base_mode = completion:
// следующий запуск отсчитывается от даты выполнения, а не от планового расписания,
// поэтому следующий pending создаётся не вместе с заявкой, а по её завершении.
type PeriodicTaskCompletionHook interface {
	OnTicketCompleted(ctx context.Context, ticketID uuid.UUID, completedAt time.Time) error
}

// TicketService — сервис тикетов: реализует бизнес-правила доступа,
// переходов по статусам, автозакрытия и журналирование действий.
type TicketService struct {
	repo            repository.Tickets
	tx              txmanager.Manager
	logs            ActivityLog
	subtasks        Subtasks
	attachments     Attachments
	notifications   notifications.Notifications
	groups          catalog.Groups
	categories      catalog.Categories
	modifiers       catalog.CategoryModifiers
	access          TicketAccessChecker
	users           users.Users
	sites           catalog.Sites
	dueRequests     repository.DueDateRequests
	favorites       FavoriteCleaner
	calendar        calendar.WorkCalendar
	// periodicHook — уведомление периодических задач о завершении заявки
	// (base_mode = completion планирует следующий запуск от даты выполнения).
	periodicHook PeriodicTaskCompletionHook
}

// NewTicketService создаёт новый сервис тикетов на основе переданных зависимостей.
func NewTicketService(deps *TicketDeps) *TicketService {
	return &TicketService{
		repo:          deps.Repo,
		tx:            deps.TxManager,
		logs:          deps.Logs,
		subtasks:      deps.Subtasks,
		attachments:   deps.Attachments,
		notifications: deps.Notifications,
		groups:        deps.Groups,
		categories:    deps.Categories,
		modifiers:     deps.Modifiers,
		access:        deps.Access,
		users:         deps.Users,
		sites:         deps.Sites,
		dueRequests:   deps.DueDateRequests,
		favorites:     deps.Favorites,
		calendar:      deps.Calendar,
	}
}

// SetPeriodicCompletionHook подключает поздним связыванием уведомление о завершении
// заявки. Это единственный сеттер, оставшийся в сервисах: сервис периодических
// задач зависит от TicketCreator (создаёт заявки), а TicketService — от его
// хука, поэтому передать зависимость конструктором нельзя без цикла
// tickets → equipment → tickets. nil допустим: обратной связи нет.
func (s *TicketService) SetPeriodicCompletionHook(h PeriodicTaskCompletionHook) {
	s.periodicHook = h
}

// PeriodicCompletionHook возвращает подключённый hook завершения заявки.
// Нужен wiring-тесту корня: equipment-пакет вынесен, а прямой доступ к
// приватному полю из другого пакета невозможен.
func (s *TicketService) PeriodicCompletionHook() PeriodicTaskCompletionHook {
	return s.periodicHook
}

// Access возвращает сервис проверки доступа к заявкам.
// Нужен wiring-тесту корня после вынесения equipment в отдельный пакет.
func (s *TicketService) Access() *TicketAccessService {
	if s.access == nil {
		return nil
	}
	v, _ := s.access.(*TicketAccessService)
	return v
}

// FavoriteCleaner — узкий срез репозитория избранного, нужный тикетам: снятие
// «закреплённых» (temporary) при заморозке заявки. Тикетам не нужны остальные
// операции избранного, поэтому полный repository.TicketFavorites сюда не тянем.
type FavoriteCleaner interface {
	DeleteTemporaryByTickets(ctx context.Context, tx postgres.Tx, ticketIDs []uuid.UUID) error
}

// TicketDeps — зависимости, необходимые для создания TicketService.
type TicketDeps struct {
	Repo            repository.Tickets
	TxManager       txmanager.Manager
	Logs            ActivityLog
	Subtasks        Subtasks
	Attachments     Attachments
	Notifications   notifications.Notifications
	Groups          catalog.Groups
	Categories      catalog.Categories
	Modifiers       catalog.CategoryModifiers
	Access          TicketAccessChecker
	Users           users.Users
	Sites           catalog.Sites
	DueDateRequests repository.DueDateRequests
	Favorites       FavoriteCleaner
	Calendar        calendar.WorkCalendar
}

// Tickets — интерфейс сервиса тикетов: описывает чтение, создание,
// обновление и удаление тикетов, а также автоматическое закрытие.
type Tickets interface {
	// Get возвращает список тикетов с учётом прав актора и общее количество.
	Get(ctx context.Context, req *models.TicketFilter) ([]*models.Ticket, int, error)
	// GetByID возвращает тикет по идентификатору вместе с подзадачами, вложениями и флагами доступа.
	GetByID(ctx context.Context, req *models.GetTicketByIdDTO) (*models.Ticket, error)
	// GetSummary возвращает «сырой» тикет по идентификатору — без подзадач, вложений,
	// флагов доступа и без проверки прав. Используется внутренними сервисами, которым
	// нужен сам тикет (статус, исполнитель, группа и т.п.), а не полный портрет с правами.
	GetSummary(ctx context.Context, id uuid.UUID) (*models.Ticket, error)
	// GetRealmIDByTicketID возвращает реалм заявки без проверки прав и без загрузки
	// самой заявки. Нужен там, где канал ещё неизвестен: реалм определяется по тикету,
	// чтобы затем выполнить полную проверку прав в GetByID.
	GetRealmIDByTicketID(ctx context.Context, id uuid.UUID) (uuid.UUID, error)
	// Create создаёт новый тикет.
	Create(ctx context.Context, dto *models.TicketDTO) error
	// PreviewModifierByKeywords возвращает подкатегорию, которую сервер выбрал бы
	// при создании заявки с такими заголовком/описанием. Правила те же, что в Create.
	PreviewModifierByKeywords(ctx context.Context, dto *models.ModifierPreviewDTO) (*models.CategoryModifierShort, error)
	// Update изменяет поля тикета с соблюдением правил доступа и переходов по статусам.
	Update(ctx context.Context, dto *models.TicketDTO) error
	// Take назначает пользователя исполнителем заявки и переводит её в статус
	// in_progress («взять в работу»). Доступно, если заявка активна и «забираема»:
	// исполнителя нет, либо исполнитель — другой пользователь и статус открыт.
	Take(ctx context.Context, dto *models.TakeTicketDTO) error
	// Transfer передаёт заявку от текущего исполнителя другому участнику той же
	// группы. Статус не меняется.
	Transfer(ctx context.Context, dto *models.TransferTicketDTO) error
	// Delete удаляет тикет.
	Delete(ctx context.Context, dto *models.DeleteTicketDTO) error
	// LinkDuplicate помечает заявку дублем основной, закрывая её и сохраняя
	// прежний статус. Повторный вызов перенаправляет дубль на другую основную.
	LinkDuplicate(ctx context.Context, dto *models.LinkDuplicateDTO) (*models.DuplicateLinkResult, error)
	// UnlinkDuplicate снимает пометку дубля и возвращает заявку в прежний статус.
	UnlinkDuplicate(ctx context.Context, dto *models.UnlinkDuplicateDTO) (*models.DuplicateLinkResult, error)
	// GetDuplicates возвращает дубли, привязанные к основной заявке, с фильтрацией
	// по read-доступу актора.
	GetDuplicates(ctx context.Context, dto *models.GetDuplicatesDTO) ([]*models.DuplicateRef, error)
	// UploadAttachment сохраняет вложение и рассылает уведомление о новом вложении
	// подписанным и исполнителю (для standalone-вложений без комментария; вложения,
	// привязанные к комментарию, уведомлением не дублируют TicketCommented).
	UploadAttachment(ctx context.Context, tx postgres.Tx, dto *models.UploadAttachmentDTO) (*models.Attachment, error)
	// AutoCloseResolved закрывает resolved-тикеты по истечении задержки и возвращает их количество.
	AutoCloseResolved(ctx context.Context, delay time.Duration) (int64, error)
	// CreateDueDateRequest создаёт запрос исполнителем на перенос срока заявки.
	CreateDueDateRequest(ctx context.Context, dto *models.CreateDueDateRequestDTO) (*models.DueDateRequest, error)
	// GetDueDateRequest возвращает активный (pending) запрос тикета на перенос срока.
	GetDueDateRequest(ctx context.Context, dto *models.GetDueDateRequestDTO) (*models.DueDateRequest, error)
	// DecideDueDateRequest принимает решение менеджера по запросу на перенос срока.
	DecideDueDateRequest(ctx context.Context, dto *models.DecideDueDateRequestDTO) (*models.DueDateRequest, error)
}

// Get возвращает список тикетов и общее количество с учётом прав актора:
// при отсутствии повышенных прав список ограничивается его группами
// и тикетами, где он является создателем или исполнителем.
func (s *TicketService) Get(ctx context.Context, req *models.TicketFilter) ([]*models.Ticket, int, error) {
	realmStr := ""
	if req.RealmID != nil {
		realmStr = req.RealmID.String()
	}

	// Для страницы «Избранное» отдаём только избранные пользователя без ограничений по
	// группам/режиму: пользователь уже имеет read-доступ к своим избранным заявкам.
	if req.FavoritesByUser != nil {
		data, total, err := s.repo.Get(ctx, req)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to get tickets. error: %w", err)
		}
		if err := s.attachSubtasks(ctx, data); err != nil {
			return nil, 0, fmt.Errorf("failed to attach subtasks. error: %w", err)
		}
		s.hideInaccessibleDuplicateRefs(ctx, data, req.Actor.ID)
		return data, total, nil
	}

	canViewAll, err := s.access.IsRealmSupervisor(ctx, req.Actor.ID, realmStr)
	if err != nil {
		return nil, 0, fmt.Errorf("realm supervisor check failed: %w", err)
	}

	// «Мои задачи» (mode=assigned): лично назначенные ИЛИ задачи групп пользователя.
	// Работает и для рядовых пользователей, и для супервайзеров: супервайзер видит
	// в «Задачах» свои назначения и задачи групп, где состоит (а не все заявки реалма).
	// Здесь же resolved уходит в архив: список исполнителя — рабочий, и решённые
	// заявки (до подтверждения/авто-закрытия могут висеть неделями) его не засоряют.
	if req.Mode != nil && *req.Mode == "assigned" {
		req.ArchiveWithResolved = true
		member, err := s.groups.GetMemberGroups(ctx, req.Actor.ID, nil)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to get member groups: %w", err)
		}
		groupIDs := member
		if !canViewAll {
			managed, err := s.groups.GetManagedGroups(ctx, req.Actor.ID, nil)
			if err != nil {
				return nil, 0, fmt.Errorf("failed to get managed groups: %w", err)
			}
			groupIDs = unionGroupIDs(managed, member)
		}
		req.MyWork = &models.MyWorkFilter{UserID: req.Actor.ID, GroupIDs: groupIDs}
		// Явный авторский скоуп (CreatedOrOwnedBy) не получает группового fallback'а:
		// он уже сужает заявки по автору/заказчику/наблюдателю (плагин «Мои заявки»,
		// PluginListMine ставит его напрямую без mode). Добавление группового scope
		// дало бы AND со строкой (creator OR owner OR notifier) и отсеяло бы заявки
		// авторов, созданных в группах, где их самого нет (например, через категорию).
		// Режимы created/created_or_owned/readable задают эти скоупы в ветках ниже,
		// поэтому чинить нужно только «plain»-обзор без mode.
	} else if req.CreatedOrOwnedBy == nil && !canViewAll {
		managed, err := s.groups.GetManagedGroups(ctx, req.Actor.ID, nil)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to get managed groups: %w", err)
		}
		member, err := s.groups.GetMemberGroups(ctx, req.Actor.ID, nil)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to get member groups: %w", err)
		}

		// «Созданные вами заявки» (mode=created): только заявки, где пользователь автор,
		// без ограничения группой — иначе теряются внегрупповые заявки автора.
		if req.Mode != nil && *req.Mode == "created" {
			req.CreatorID = &req.Actor.ID
		} else if req.Mode != nil && *req.Mode == "created_or_owned" {
			// «Автор ИЛИ заказчик» (mode=created_or_owned, Mattermost-плагин):
			// тикеты, где пользователь автор ИЛИ заказчик (owner), без ограничения группой.
			req.CreatedOrOwnedBy = &req.Actor.ID
		} else if req.Mode != nil && *req.Mode == "readable" {
			// Поиск заявки по номеру (mode=readable, Mattermost-бот): заявки, доступные
			// на чтение по атрибутам — автор, заказчик, исполнитель ИЛИ группа тикета.
			// Обычный списочный scope ниже отсекал бы создателя вне группы тикета,
			// и бот отвечал «заявка не найдена» на собственную заявку автора.
			req.ReadableBy = &models.MyWorkFilter{
				UserID:   req.Actor.ID,
				GroupIDs: unionGroupIDs(managed, member),
			}
		} else {
			// Обзор без mode: все заявки групп пользователя + внегрупповые, назначенные ему.
			if groups := unionGroupIDs(managed, member); len(groups) > 0 {
				req.GroupIDs = groups
			}
			req.IncludeUngroupedAssignedTo = &req.Actor.ID
		}
	}

	data, total, err := s.repo.Get(ctx, req)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get tickets. error: %w", err)
	}
	if err := s.attachSubtasks(ctx, data); err != nil {
		return nil, 0, fmt.Errorf("failed to attach subtasks: %w", err)
	}
	s.hideInaccessibleDuplicateRefs(ctx, data, req.Actor.ID)
	return data, total, nil
}

// duplicatePrimaryReadable проверяет read-доступ к основной заявке дубля.
// Номер основной приходит из SQL-джойна вместе с самим дублем, то есть минуя
// проверку доступа: участник группы дубля мог увидеть номер чужой основной.
// При любой ошибке загрузки/проверки доступ считается отсутствующим — скрыть
// ссылку безопаснее, чем раскрыть её.
func (s *TicketService) duplicatePrimaryReadable(ctx context.Context, primaryID, userID uuid.UUID) bool {
	primary, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: primaryID})
	if err != nil {
		return false
	}
	return s.access.CheckAccessOnTicket(ctx, primary, userID, string(access.Read)) == nil
}

// hideInaccessibleDuplicateRef убирает из ответа ссылку и номер основной,
// если актору не разрешено её читать. Оба поля зачищаются вместе: иначе
// фронт показал бы переход «№—» на закрытую для пользователя заявку.
func (s *TicketService) hideInaccessibleDuplicateRef(ctx context.Context, ticket *models.Ticket, userID uuid.UUID) {
	if ticket == nil || ticket.DuplicateOf == nil {
		return
	}
	if !s.duplicatePrimaryReadable(ctx, *ticket.DuplicateOf, userID) {
		ticket.DuplicateOf, ticket.DuplicateOfNumber = nil, nil
	}
}

// hideInaccessibleDuplicateRefs — тот же гейт для списка. Основные заявки
// кешируются по id: несколько дублей одной основной не должны порождать
// по три запроса на каждую строку страницы.
func (s *TicketService) hideInaccessibleDuplicateRefs(ctx context.Context, tickets []*models.Ticket, userID uuid.UUID) {
	readable := make(map[uuid.UUID]bool)
	for _, ticket := range tickets {
		if ticket == nil || ticket.DuplicateOf == nil {
			continue
		}
		primaryID := *ticket.DuplicateOf
		allowed, checked := readable[primaryID]
		if !checked {
			allowed = s.duplicatePrimaryReadable(ctx, primaryID, userID)
			readable[primaryID] = allowed
		}
		if !allowed {
			ticket.DuplicateOf, ticket.DuplicateOfNumber = nil, nil
		}
	}
}

// unionGroupIDs объединяет два списка групп без дубликатов (порядок: managed, затем member).
func unionGroupIDs(managed, member []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(managed)+len(member))
	out := make([]uuid.UUID, 0, len(managed)+len(member))
	for _, gid := range managed {
		if _, ok := seen[gid]; !ok {
			seen[gid] = struct{}{}
			out = append(out, gid)
		}
	}
	for _, gid := range member {
		if _, ok := seen[gid]; !ok {
			seen[gid] = struct{}{}
			out = append(out, gid)
		}
	}
	return out
}

// attachSubtasks загружает подзадачи для всех заявок листинга одним запросом
// и раскладывает их по тикетам. Фронт листинга (TaskRow/TaskCard) рисует
// прогресс-бар и счётчик подзадач из task.subtasks. В детали (GetByID) подзадачи
// приходят отдельно через s.subtasks.GetByTicketID — там этот вызов не нужен.
func (s *TicketService) attachSubtasks(ctx context.Context, data []*models.Ticket) error {
	if len(data) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(data))
	for i, t := range data {
		ids[i] = t.ID
	}
	byTicket, err := s.subtasks.GetByTicketIDs(ctx, ids)
	if err != nil {
		return fmt.Errorf("failed to get subtasks for tickets: %w", err)
	}
	for _, t := range data {
		t.Subtasks = byTicket[t.ID]
	}
	return nil
}

// GetSummary возвращает «сырой» тикет по идентификатору для внутренних сервисов
// (без подзадач, вложений, флагов доступа и проверки прав). Используется там, где
// нужен сам агрегат, а не полный портрет с правами: проверка статуса/исполнителя,
// сбор сведений для уведомлений и т.п.
func (s *TicketService) GetSummary(ctx context.Context, id uuid.UUID) (*models.Ticket, error) {
	data, err := s.repo.GetByID(ctx, &models.GetTicketByIdDTO{ID: id})
	if err != nil {
		return nil, fmt.Errorf("failed to get ticket summary: %w", err)
	}
	return data, nil
}

// GetRealmIDByTicketID возвращает реалм заявки. Проверки прав здесь намеренно нет:
// вызывающий код использует результат только для того, чтобы построить
// GetTicketByIdDTO с корректным реалмом, а доступ проверяется уже в GetByID.
func (s *TicketService) GetRealmIDByTicketID(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	realmID, err := s.repo.GetRealmIDByTicketID(ctx, id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("failed to get ticket realm: %w", err)
	}
	return realmID, nil
}

// addWorkingDays возвращает конец N-го рабочего дня после base. При отсутствии
// внедрённого календаря используется фолбэк Mon–Fri в локальной таймзоне сервера.
func (s *TicketService) addWorkingDays(base time.Time, days int) time.Time {
	if s.calendar != nil {
		return s.calendar.AddWorkingDays(base, days)
	}
	return calendar.AddWorkingDaysMonFri(base, days, time.Local)
}

// GetByID возвращает тикет по идентификатору с проверкой права чтения,
// дополняя его подзадачами, вложениями и флагами доступа.
//
// Тикет грузится до проверки доступа, а не после: атрибутная модель (создатель,
// исполнитель, членство в группе) требует самого тикета, поэтому загрузка
// предшествует гейту. Так заодно уходит двойное чтение — раньше CheckAccess
// внутри себя грузил тикет, и следом его снова читал этот же метод.
func (s *TicketService) GetByID(ctx context.Context, req *models.GetTicketByIdDTO) (*models.Ticket, error) {
	data, err := s.repo.GetByID(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get ticket by id. error: %w", err)
	}

	if err := s.access.CheckAccessOnTicket(ctx, data, req.Actor.ID, string(access.Read)); err != nil {
		return nil, err
	}
	s.hideInaccessibleDuplicateRef(ctx, data, req.Actor.ID)

	subtasks, err := s.subtasks.GetByTicketID(ctx, data.ID, req.Actor.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to get subtasks: %w", err)
	}
	data.Subtasks = subtasks

	attachments, err := s.attachments.GetByEntity(ctx, &models.EntityAccessDTO{
		EntityType: string(access.ResourceTicket),
		EntityID:   data.ID,
		ActorID:    req.Actor.ID,
		Realm:      req.RealmID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get attachments: %w", err)
	}
	data.Attachments = attachments

	flags, err := s.GetAccessFlags(ctx, data, req.Actor.ID)
	if err == nil {
		data.Access = flags
	}

	return data, nil
}
