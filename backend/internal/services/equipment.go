package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// EquipmentService — сервис учёта оборудования (справочник типов и единицы).
type EquipmentService struct {
	repo repository.Equipment
	tm   TransactionManager
	// conf — каталог и лимит загрузок: подписанные акты лежат рядом с вложениями
	// заявок, поэтому берут те же настройки файлового хранилища.
	conf *config.FileServerConfig
	// erpConf — реквизиты ERP-заявки (категория/группа/площадка). Пусто — заявки
	// на передачу техники в 1C:ERP не создаются.
	erpConf config.EquipmentConfig
	// tickets — создатель заявок. Приходит позднее (после сборки TicketService):
	// тикеты не зависят от оборудования, а вот оборудование — от них, поэтому
	// цикл разрывается сеттером. nil допустим: тогда ERP-заявка не создаётся.
	tickets TicketCreator
	// access — проверка «начальник области» (realm supervisor) для списания.
	// Приходит позднее тем же сеттером, что и tickets: оборудование не должно
	// зависеть от сервиса тикетов на этапе сборки. nil — списание запрещено.
	access EquipmentAccessChecker
	// periodicStarter — автостарт периодических задач оборудования после выдачи
	// (тип с autoStartOnFirstAssign → первая pending-задача на дату выдачи + период).
	// Приходит из сервиса периодических задач через тот же поздний сеттер, что и
	// TicketCreator. nil — автостарт отключён.
	periodicStarter PeriodicTaskStarter
	// locations — справочник расположений площадки. Проверяет, что locationId
	// существует и принадлежит выбранной площадке, и резолвит подпись для снимка.
	// Приходит сеттером: конструктор остаётся удобным для тестов.
	locations repository.SiteLocations
	// operationTasks — правила автоматических задач после выдачи/возврата.
	// Подключается сеттером после сборки TicketService. nil — работает только
	// старый fallback из конфигурации (erpConf).
	operationTasks OperationTaskRunner
}

// EquipmentAccessChecker — узкий срез модели доступа: оборудованию нужна одна
// проверка (кто может списывать), а не весь TicketAccessChecker. Реализуется
// TicketAccessService — единым держателем Casbin-политик в домене.
type EquipmentAccessChecker interface {
	IsRealmSupervisor(ctx context.Context, userID uuid.UUID, realm string) (bool, error)
}

// TicketCreator — минимальный интерфейс создания заявки: оборудованию нужен один
// метод, а не весь TicketService. Заявку создаёт сам TicketService — вместе с
// проверкой права на создание, журналом и уведомлениями, поэтому отдельного
// «системного» пути в обход прав не появляется.
type TicketCreator interface {
	Create(ctx context.Context, dto *models.TicketDTO) error
}

// NewEquipmentService создаёт EquipmentService.
func NewEquipmentService(repo repository.Equipment, tm TransactionManager, conf *config.FileServerConfig) *EquipmentService {
	return &EquipmentService{repo: repo, tm: tm, conf: conf}
}

// SetERPConfig задаёт реквизиты заявки в 1C:ERP (категория/группа/площадка).
// Отдельный сеттер, а не параметр конструктора: у реквизитов есть значение по
// умолчанию — «не заданы» (заявка не создаётся), а конструктор остаётся удобным
// для тестов, которым ERP-заявка не нужна.
func (s *EquipmentService) SetERPConfig(conf config.EquipmentConfig) {
	s.erpConf = conf
}

// SetTicketCreator подключает создателя заявок. Вызывается после сборки
// TicketService — так разрывается цикл equipment → tickets.
func (s *EquipmentService) SetTicketCreator(tc TicketCreator) {
	s.tickets = tc
}

// SetAccessChecker подключает проверку «начальник области» для списания. Тем же
// поздним связыванием, что и TicketCreator: сервис доступа — часть кластера
// тикетов, который собирается раньше оборудования, но оборудования сам по себе
// от него не зависит.
func (s *EquipmentService) SetAccessChecker(ac EquipmentAccessChecker) {
	s.access = ac
}

// SetPeriodicStarter подключает автостарт периодических задач после выдачи.
// Тот же поздний принцип, что и у TicketCreator: сервис периодических задач
// зависит от создателя заявок, а не наоборот.
func (s *EquipmentService) SetPeriodicStarter(ps PeriodicTaskStarter) {
	s.periodicStarter = ps
}

// SetOperationTasks подключает правила автоматических задач операций с
// оборудованием. Как и TicketCreator, приходит после сборки сервиса тикетов.
func (s *EquipmentService) SetOperationTasks(r OperationTaskRunner) {
	s.operationTasks = r
}

// SetLocations подключает справочник расположений площадок. Отдельный сеттер,
// как и у других зависимостей оборудования: конструктор остаётся удобным для
// тестов, которым справочник не нужен.
func (s *EquipmentService) SetLocations(locations repository.SiteLocations) {
	s.locations = locations
}

// resolveLocation проверяет, что расположение существует и принадлежит выбранной
// площадке, и возвращает подпись для снимка журнала. Пустой locationId — «не задано»,
// проверка не нужна. Ошибка справочника — серверная, а не доменная, чтобы её не
// подменяли на «неверный ввод» при сбое БД.
func (s *EquipmentService) resolveLocation(ctx context.Context, siteID, locationID *uuid.UUID) (string, error) {
	if locationID == nil {
		return "", nil
	}
	if s.locations == nil || siteID == nil {
		return "", models.ErrInvalidInput
	}
	name, err := s.locations.GetName(ctx, *siteID, *locationID)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return "", models.ErrInvalidInput
		}
		return "", fmt.Errorf("failed to resolve site location. error: %w", err)
	}
	return name, nil
}

// Equipment — интерфейс работы с оборудованием.
type Equipment interface {
	// GetTypes возвращает список типов оборудования реалма.
	GetTypes(ctx context.Context, req *models.GetEquipmentTypesDTO) ([]*models.EquipmentType, error)
	// GetTypeByID возвращает тип оборудования по идентификатору.
	GetTypeByID(ctx context.Context, req *models.GetEquipmentTypeByIdDTO) (*models.EquipmentType, error)
	// CreateType создаёт тип оборудования.
	CreateType(ctx context.Context, dto *models.EquipmentTypeDTO) error
	// UpdateType обновляет тип оборудования.
	UpdateType(ctx context.Context, dto *models.EquipmentTypeDTO) error
	// DeleteType удаляет тип оборудования.
	DeleteType(ctx context.Context, dto *models.DelEquipmentTypeDTO) error

	// GetShops возвращает справочник магазинов реалма — варианты для поля «Магазин».
	// Новое значение из freeSolo-поля добавляется при сохранении единицы.
	GetShops(ctx context.Context, req *models.GetEquipmentShopsDTO) ([]*models.EquipmentShop, error)

	// Get возвращает список единиц оборудования реалма с фильтрами и пагинацией.
	Get(ctx context.Context, filter *models.EquipmentFilter) ([]*models.Equipment, int, error)
	// GetByID возвращает единицу оборудования.
	GetByID(ctx context.Context, req *models.GetEquipmentByIdDTO) (*models.Equipment, error)
	// GetChildren возвращает состав комплекта (непосредственных потомков).
	GetChildren(ctx context.Context, realmID, parentID uuid.UUID) ([]*models.Equipment, error)
	// GetTree возвращает один уровень дерева оборудования реалма: корни (ParentID
	// == nil) либо детей узла. Второе значение — всего на уровне (для пагинации).
	GetTree(ctx context.Context, dto *models.GetEquipmentTreeDTO) ([]*models.EquipmentTreeNode, int, error)
	// GetStats возвращает счётчики единиц реалма для шапки страницы.
	GetStats(ctx context.Context, realmID uuid.UUID) (*models.EquipmentStats, error)
	// Create создаёт единицу оборудования (для комплекта — сразу с составом).
	Create(ctx context.Context, dto *models.CreateEquipmentDTO) (*models.Equipment, error)
	// Update обновляет единицу оборудования (с проверкой циклов в дереве комплектов).
	Update(ctx context.Context, dto *models.EquipmentDTO) (*models.Equipment, error)
	// Delete удаляет единицу оборудования.
	Delete(ctx context.Context, dto *models.DelEquipmentDTO) error

	// Assign выдаёт единицу (или комплект) держателю, пропагируя на состав.
	Assign(ctx context.Context, dto *models.AssignEquipmentDTO) error
	// Unassign возвращает единицу на хранение (снимает выдачу).
	Unassign(ctx context.Context, dto *models.UnassignEquipmentDTO) error
	// ChangeStatus меняет статус единицы оборудования.
	ChangeStatus(ctx context.Context, dto *models.ChangeStatusDTO) (*models.Equipment, error)
	// AddDefect фиксирует дефект единицы (описание + дата обнаружения) и переводит
	// её в «дефектное».
	AddDefect(ctx context.Context, dto *models.AddDefectDTO) (*models.Equipment, error)
	// WriteOff списывает дефектную единицу (только начальник области).
	WriteOff(ctx context.Context, dto *models.WriteOffEquipmentDTO) (*models.Equipment, error)
	// CreateQuantity создаёт или сливает количественную позицию.
	CreateQuantity(ctx context.Context, dto *models.CreateQuantityEquipmentDTO) (*models.QuantityCreateResult, error)
	// ApplyQuantity создаёт/сливает позицию в заданном режиме (приход/остаток).
	ApplyQuantity(ctx context.Context, dto *models.EquipmentDTO, quantity string, mode QuantityMode) (*models.QuantityCreateResult, error)
	// AddQuantity добавляет количество к существующей позиции.
	AddQuantity(ctx context.Context, dto *models.AddQuantityDTO) (*models.Equipment, error)
	// WriteOffQuantity списывает количество с обязательной причиной.
	WriteOffQuantity(ctx context.Context, dto *models.WriteOffQuantityDTO) (*models.Equipment, error)
	// GetStock возвращает остаток и журнал движений позиции.
	GetStock(ctx context.Context, realmID, id uuid.UUID) (*models.EquipmentStock, error)
	// GetAssignmentHistory возвращает историю выдач единицы.
	GetAssignmentHistory(ctx context.Context, realmID, equipmentID uuid.UUID) ([]*models.EquipmentAssignment, error)
	// GetEvents возвращает журнал событий единицы.
	GetEvents(ctx context.Context, realmID, equipmentID uuid.UUID, limit, offset int) ([]*models.EquipmentEvent, error)

	// GetComposition возвращает текущий состав логического комплекта.
	GetComposition(ctx context.Context, realmID, kitID uuid.UUID) ([]*models.Equipment, error)
	// GetCompositionHistory возвращает историю состава комплекта.
	GetCompositionHistory(ctx context.Context, realmID, kitID uuid.UUID) ([]*models.KitComposition, error)
	// AddComponents добавляет единицы в состав комплекта.
	AddComponents(ctx context.Context, dto *models.KitCompositionOpDTO) error
	// RemoveComponents исключает единицы из состава комплекта.
	RemoveComponents(ctx context.Context, dto *models.KitCompositionOpDTO) error
	// AttachComponents прикрепляет компоненты к физическому хосту (установка).
	AttachComponents(ctx context.Context, dto *models.PhysicalComponentOpDTO) error
	// DetachComponents открепляет компоненты от физического хоста (снятие с установки).
	DetachComponents(ctx context.Context, dto *models.PhysicalComponentOpDTO) error

	// GetKitTemplates возвращает шаблоны комплектов реалма вместе с позициями.
	GetKitTemplates(ctx context.Context, realmID uuid.UUID) ([]*models.EquipmentKitTemplate, error)
	// GetKitTemplateByID возвращает шаблон комплекта по идентификатору.
	GetKitTemplateByID(ctx context.Context, req *models.GetEquipmentKitTemplateByIdDTO) (*models.EquipmentKitTemplate, error)
	// CreateKitTemplate создаёт шаблон комплекта.
	CreateKitTemplate(ctx context.Context, dto *models.EquipmentKitTemplateDTO) error
	// UpdateKitTemplate обновляет шаблон комплекта (состав заменяется целиком).
	UpdateKitTemplate(ctx context.Context, dto *models.EquipmentKitTemplateDTO) error
	// DeleteKitTemplate удаляет шаблон комплекта.
	DeleteKitTemplate(ctx context.Context, dto *models.DelEquipmentKitTemplateDTO) error

	// GetActs возвращает список актов реалма.
	GetActs(ctx context.Context, filter *models.EquipmentActsFilter) ([]*models.EquipmentAct, int, error)
	// GetActByID возвращает акт по идентификатору.
	GetActByID(ctx context.Context, req *models.GetEquipmentActByIDDTO) (*models.EquipmentAct, error)
	// CreateAct формирует акт вручную.
	CreateAct(ctx context.Context, dto *models.EquipmentActDTO) (*models.EquipmentAct, error)
	// GetActDocument собирает docx акта по снимку состава.
	GetActDocument(ctx context.Context, req *models.GetEquipmentActByIDDTO) (*models.EquipmentActDocument, error)
	// SignAct сохраняет подписанный акт и переводит его в статус «подписан».
	SignAct(ctx context.Context, dto *models.SignEquipmentActDTO) error
	// GetActSignedFile отдаёт подписанный файл акта.
	GetActSignedFile(ctx context.Context, req *models.GetEquipmentActByIDDTO) (*models.EquipmentAct, io.ReadCloser, error)
}

// Get возвращает список единиц оборудования реалма с фильтрами и пагинацией.
func (s *EquipmentService) Get(ctx context.Context, filter *models.EquipmentFilter) ([]*models.Equipment, int, error) {
	data, total, err := s.repo.Get(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get equipment. error: %w", err)
	}
	return data, total, nil
}

// GetByID возвращает единицу оборудования.
func (s *EquipmentService) GetByID(ctx context.Context, req *models.GetEquipmentByIdDTO) (*models.Equipment, error) {
	data, err := s.repo.GetByID(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment by id. error: %w", err)
	}
	return data, nil
}

// GetChildren возвращает состав комплекта (непосредственных потомков).
func (s *EquipmentService) GetChildren(ctx context.Context, realmID, parentID uuid.UUID) ([]*models.Equipment, error) {
	data, err := s.repo.GetChildren(ctx, realmID, parentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment children. error: %w", err)
	}
	return data, nil
}

// GetTree возвращает один уровень дерева оборудования реалма.
func (s *EquipmentService) GetTree(ctx context.Context, dto *models.GetEquipmentTreeDTO) ([]*models.EquipmentTreeNode, int, error) {
	data, total, err := s.repo.GetTree(ctx, dto)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get equipment tree. error: %w", err)
	}
	return data, total, nil
}

// GetStats возвращает счётчики единиц реалма для шапки страницы.
func (s *EquipmentService) GetStats(ctx context.Context, realmID uuid.UUID) (*models.EquipmentStats, error) {
	data, err := s.repo.GetStats(ctx, realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment stats. error: %w", err)
	}
	return data, nil
}

// Create создаёт единицу оборудования. Вставка и событие журнала «создано» идут
// одной транзакцией: журнал — часть операции, а не пост-обработка. Для комплекта
// можно сразу передать стартовый состав — он открывается в той же транзакции,
// поэтому «комплект без состава» при частичном сбое не остаётся.
func (s *EquipmentService) Create(ctx context.Context, dto *models.CreateEquipmentDTO) (*models.Equipment, error) {
	eq, err := s.prepareCreate(ctx, dto)
	if err != nil {
		return nil, err
	}

	var data *models.Equipment
	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		created, err := s.createInTx(ctx, tx, eq, dto.Components)
		if err != nil {
			return err
		}
		data = created
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

// prepareCreate готовит единицу к вставке: подчищает опциональные поля, выводит
// статус из держателя, проверяет тип, состав и родителя.
//
// Работает с копией DTO: тело запроса принадлежит вызывающему, и сервисные
// правки (нормализованные строки, выведенный статус, сгенерированный номер)
// не должны в него попадать — иначе повторное использование того же DTO вело бы
// себя иначе, чем ожидает вызывающий.
func (s *EquipmentService) prepareCreate(ctx context.Context, dto *models.CreateEquipmentDTO) (*models.EquipmentDTO, error) {
	eq := dto.EquipmentDTO
	normalizeEquipmentDTO(&eq)
	applyEquipmentDateCalculation(&eq)
	deriveHolderStatus(&eq)
	// Ввод в эксплуатацию на месте без личного держателя: дата ввода + место
	// означают размещение, а не склад.
	if eq.Status == models.EquipmentStatusInStock && eq.HolderUserID == nil && (eq.HolderName == nil || *eq.HolderName == "") &&
		eq.CommissionedAt != nil && *eq.CommissionedAt != "" && (eq.SiteID != nil || eq.LocationID != nil) {
		eq.Status = models.EquipmentStatusInUse
	}

	// Расположение — ссылка на справочник площадки: existence и принадлежность
	// проверяет сервис, БД проверяет только существование FK.
	if _, err := s.resolveLocation(ctx, eq.SiteID, eq.LocationID); err != nil {
		return nil, err
	}

	// У комплекта типа нет: присланный игнорируем. Единице тип обязателен —
	// колонка nullable только потому, что одно поле обслуживает оба случая.
	if eq.IsKit {
		eq.TypeID = nil
	} else if eq.TypeID == nil {
		return nil, models.ErrInvalidInput
	}
	// Количественные типы создаются только через CreateQuantity: обычная
	// единица получила бы quantity_tracked=false и обошла бы ключ слития.
	if eq.TypeID != nil {
		typeItem, err := s.repo.GetTypeByID(ctx, &models.GetEquipmentTypeByIdDTO{ID: *eq.TypeID, RealmID: eq.RealmID})
		if err != nil {
			return nil, fmt.Errorf("failed to get equipment type. error: %w", err)
		}
		if typeItem.QuantityTracked {
			return nil, models.ErrEquipmentQuantityMode
		}
	}

	if len(dto.Components) > 0 && !eq.IsKit {
		return nil, models.ErrEquipmentNotKit
	}

	if err := s.ensureParentCanBePart(ctx, &eq); err != nil {
		return nil, err
	}
	if err := s.ensureParentCanHost(ctx, &eq); err != nil {
		return nil, err
	}
	return &eq, nil
}

// createInTx вставляет единицу и пишет событие журнала «создано» в одной
// транзакции. Стартовый состав комплекта открывается тут же — «комплект без
// состава» при частичном сбое не остаётся.
func (s *EquipmentService) createInTx(ctx context.Context, tx repository.Tx, eq *models.EquipmentDTO, components []models.ComponentOpItem) (*models.Equipment, error) {
	if eq.InventoryNumber == nil {
		number, err := s.nextInventoryNumber(ctx, tx, eq.RealmID, inventorySeries(eq.IsKit))
		if err != nil {
			return nil, err
		}
		eq.InventoryNumber = &number
	}

	created, err := s.repo.Create(ctx, tx, eq)
	if err != nil {
		return nil, fmt.Errorf("failed to create equipment. error: %w", err)
	}

	if err := s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
		EquipmentID: created.ID, EventType: models.EquipmentEventCreated, OperationID: uuid.New(),
		NewValue: equipmentCreatedJSON(created), UserID: actorID(eq.Actor),
	}); err != nil {
		return nil, err
	}

	if err := s.createCommissioningPlacementIfNeeded(ctx, tx, created, eq.Actor); err != nil {
		return nil, err
	}

	if len(components) == 0 {
		return created, nil
	}
	if err := s.openComponents(ctx, tx, &models.OpenComponentsDTO{
		RealmID: eq.RealmID, KitID: created.ID, Components: components,
		Reason: "Создание комплекта", Actor: eq.Actor,
	}); err != nil {
		return nil, err
	}
	return created, nil
}

// Update обновляет единицу оборудования. Смена родителя проверяется на цикл:
// новый родитель не может быть потомком (или самим) обновляемой единицы.
// Изменение площадки или локации отдельной записью попадает в журнал как
// «перемещено» — иначе перемещение было бы видно только в выдаче/возврате.
func (s *EquipmentService) Update(ctx context.Context, dto *models.EquipmentDTO) (*models.Equipment, error) {
	eq, previous, err := s.prepareUpdate(ctx, dto)
	if err != nil {
		return nil, err
	}

	var data *models.Equipment
	err = s.tm.WithinTransaction(ctx, func(tx repository.Tx) error {
		updated, err := s.updateInTx(ctx, tx, eq, previous)
		if err != nil {
			return err
		}
		data = updated
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

// prepareUpdate готовит единицу к правке и возвращает её состояние до правки:
// оно нужно и для статуса, и чтобы отличить перемещение от обычного сохранения
// формы (она присылает все поля целиком).
//
// Работает с копией DTO — по тем же причинам, что и prepareCreate.
func (s *EquipmentService) prepareUpdate(ctx context.Context, dto *models.EquipmentDTO) (*models.EquipmentDTO, *models.Equipment, error) {
	if dto.ID == nil {
		return nil, nil, models.ErrInvalidInput
	}

	eq := *dto
	normalizeEquipmentDTO(&eq)
	applyEquipmentDateCalculation(&eq)

	// Новое расположение проверяем относительно новой площадки из формы — старая
	// площадка здесь не авторитетна.
	if _, err := s.resolveLocation(ctx, eq.SiteID, eq.LocationID); err != nil {
		return nil, nil, err
	}

	// Состояние до правки читаем раньше держателя-статуса: сохранённый ручной
	// статус важнее присланного из тела.
	previous, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: *eq.ID, RealmID: eq.RealmID})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get equipment. error: %w", err)
	}

	// is_kit репозиторий правкой не меняет: флаг ставится только при создании.
	// Поэтому и тип берём от сохранённого состояния, а не из тела — иначе комплект
	// без isKit в запросе получил бы чужой type_id, а обычная единица с
	// isKit=true, наоборот, осталась бы без типа.
	eq.IsKit = previous.IsKit

	// Количественная позиция — не физическая единица: тип менять нельзя (иначе
	// денормализованный quantity_tracked разойдётся со справочником), дер-
	// жателя и номеров у неё нет, а статус управляется остатком. Ключевые поля
	// (название, вендор, модель, место) менять можно, но только если результат
	// не совпадёт с другой позицией — автослитие двух существующих карточек не
	// делается.
	if previous.QuantityTracked {
		if eq.TypeID == nil || *eq.TypeID != *previous.TypeID {
			return nil, nil, models.ErrEquipmentQuantityMode
		}
		normalizeQuantityDTO(&eq)
		eq.HolderUserID, eq.HolderName = nil, nil
		eq.SerialNumber, eq.InventoryNumber = nil, nil
		eq.Status = previous.Status
		conflict, err := s.repo.FindByMergeKey(ctx, nil, eq.RealmID, *eq.ID, mergeKey(&eq))
		if err != nil {
			return nil, nil, err
		}
		if conflict != nil {
			return nil, nil, models.ErrEquipmentQuantityDuplicate
		}
		if err := s.ensureParentCanBePart(ctx, &eq); err != nil {
			return nil, nil, err
		}
		if err := s.ensureParentCanHost(ctx, &eq); err != nil {
			return nil, nil, err
		}
		return &eq, previous, nil
	}

	// Выдачу/возврат статус выводится из держателя (in_stock/in_use), а ручные
	// значения (дефект, списание, ремонт, резерв) правкой не меняются: форма их
	// не присылает, а API не должен позволять переписать статус в обход UI. Так
	// что если сохранённый статус — ручной, берём его, а не присланный.
	eq.Status = previous.Status
	deriveHolderStatus(&eq)
	// Ввод в эксплуатацию на месте без личного держателя: если открытой выдачи
	// ещё нет, дата ввода + место означают размещение. При наличии открытой выдачи
	// (в т.ч. складской после возврата) статус не продвигаем — это защита от
	// повторной комиссии при обычном редактировании.
	if eq.Status == models.EquipmentStatusInStock && eq.HolderUserID == nil && (eq.HolderName == nil || *eq.HolderName == "") &&
		eq.CommissionedAt != nil && *eq.CommissionedAt != "" && (eq.SiteID != nil || eq.LocationID != nil) {
		if _, err := s.repo.GetOpenAssignment(ctx, *eq.ID); errors.Is(err, models.ErrNotFound) {
			eq.Status = models.EquipmentStatusInUse
		} else if err != nil {
			return nil, nil, fmt.Errorf("failed to get open assignment. error: %w", err)
		}
	}

	// У комплекта типа нет — правка формы не должна его ему навязывать.
	if eq.IsKit {
		eq.TypeID = nil
	} else if eq.TypeID == nil {
		return nil, nil, models.ErrInvalidInput
	}

	if err := s.ensureParentCanBePart(ctx, &eq); err != nil {
		return nil, nil, err
	}
	if err := s.ensureParentCanHost(ctx, &eq); err != nil {
		return nil, nil, err
	}

	if eq.ParentID != nil {
		if *eq.ParentID == *eq.ID {
			return nil, nil, models.ErrEquipmentCycle
		}
		ancestors, err := s.repo.GetAncestors(ctx, eq.RealmID, *eq.ParentID)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to get equipment ancestors. error: %w", err)
		}
		for _, ancestor := range ancestors {
			if ancestor == *eq.ID {
				return nil, nil, models.ErrEquipmentCycle
			}
		}
	}

	return &eq, previous, nil
}

// updateInTx сохраняет единицу и пишет событие журнала «перемещено», если
// изменилось место (площадка/локация). Перемещение отдельной записью — иначе оно
// было бы видно только в выдаче/возврате.
func (s *EquipmentService) updateInTx(ctx context.Context, tx repository.Tx, eq *models.EquipmentDTO, previous *models.Equipment) (*models.Equipment, error) {
	// Количественной позиции не нужен инвентарный номер: она не физическая
	// единица и не выдаётся: правка полей не должна генерировать номер заново.
	if eq.InventoryNumber == nil && !previous.QuantityTracked {
		// Серию берём из состояния до правки: `is_kit` репозиторий не
		// перезаписывает, то есть комплект комплектом и остаётся, а форма
		// могла не прислать флаг.
		number, err := s.nextInventoryNumber(ctx, tx, eq.RealmID, inventorySeries(previous.IsKit))
		if err != nil {
			return nil, err
		}
		eq.InventoryNumber = &number
	}

	updated, err := s.repo.Update(ctx, tx, eq)
	if err != nil {
		return nil, fmt.Errorf("failed to update equipment. error: %w", err)
	}

	if !previous.QuantityTracked {
		if err := s.createCommissioningPlacementIfNeeded(ctx, tx, updated, eq.Actor); err != nil {
			return nil, err
		}
	}

	if !equipmentRelocated(previous, updated) {
		return updated, nil
	}
	if err := s.repo.CreateEvent(ctx, tx, &models.EquipmentEvent{
		EquipmentID: updated.ID, EventType: models.EquipmentEventMoved, OperationID: uuid.New(),
		OldValue: relocationJSON(previous),
		NewValue: relocationJSON(updated),
		UserID:   actorID(eq.Actor),
	}); err != nil {
		return nil, err
	}
	return updated, nil
}

// Delete удаляет единицу оборудования. Потомки (если были) автоматически
// отсоединяются от комплекта (parent_id = NULL).
func (s *EquipmentService) Delete(ctx context.Context, dto *models.DelEquipmentDTO) error {
	if err := s.repo.Delete(ctx, dto); err != nil {
		return fmt.Errorf("failed to delete equipment. error: %w", err)
	}
	return nil
}

// ensureParentCanBePart проверяет, что единица, у которой задан родитель
// (физический состав, parent_id), относится к типу, допустимому в составе:
// комплектующему или расходнику. Комплекту parent_id не нужен — состав ведётся
// через kit_compositions, поэтому комплект в чужой физический состав не кладётся.
func (s *EquipmentService) ensureParentCanBePart(ctx context.Context, dto *models.EquipmentDTO) error {
	if dto.ParentID == nil {
		return nil
	}
	// Типа нет только у комплекта — он в физический состав не входит.
	if dto.IsKit || dto.TypeID == nil {
		return models.ErrEquipmentParentNotPart
	}
	eqType, err := s.repo.GetTypeByID(ctx, &models.GetEquipmentTypeByIdDTO{ID: *dto.TypeID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get equipment type. error: %w", err)
	}
	if !eqType.Kind.CanBePart() {
		return models.ErrEquipmentParentNotPart
	}
	return nil
}

// ensureParentCanHost проверяет, что единица, которой назначают родителя
// (физический состав, parent_id), способна содержать состав: только устройство
// или периферия. В комплектующее или расходник физически ничего вложить нельзя,
// а комплект ведёт состав логически — через kit_compositions, не через parent_id.
func (s *EquipmentService) ensureParentCanHost(ctx context.Context, dto *models.EquipmentDTO) error {
	if dto.ParentID == nil {
		return nil
	}
	parent, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: *dto.ParentID, RealmID: dto.RealmID})
	if err != nil {
		return fmt.Errorf("failed to get parent equipment. error: %w", err)
	}
	if parent.TypeKind.CanBePart() || parent.IsKit {
		return models.ErrEquipmentParentCannotHost
	}
	return nil
}

// normalizeEquipmentDTO подчищает опциональные строки: пустые -> NULL (иначе
// partial unique-индексы и CHECK работали бы с ”) и specs без значения -> {}.
func normalizeEquipmentDTO(dto *models.EquipmentDTO) {
	emptyToNil := func(v *string) *string {
		if v != nil && *v == "" {
			return nil
		}
		return v
	}
	dto.SerialNumber = emptyToNil(dto.SerialNumber)
	dto.InventoryNumber = emptyToNil(dto.InventoryNumber)
	dto.HolderName = emptyToNil(dto.HolderName)
}

// inventorySeries выбирает серию автоинвентарного номера: комплект нумеруется
// отдельно от единиц (с префиксом «KIT-»), чтобы значения двух серий не путались.
func inventorySeries(isKit bool) models.EquipmentInventorySeries {
	if isKit {
		return models.InventorySeriesKit
	}
	return models.InventorySeriesUnit
}

// nextInventoryNumber выдаёт свободный инвентарный номер серии в реалме. Счётчик
// монотонный, но ручной ввод (или перенос из старой системы) мог занять будущее
// значение, поэтому кандидат проверяется на занятость и счётчик листается дальше.
// Проверка — обычный SELECT, а не попытка вставки: упавший statement абортит
// транзакцию, и повторить в ней вставку уже нельзя. Лимит попыток — предохранитель
// от зацикливания, на практике не достигается.
func (s *EquipmentService) nextInventoryNumber(ctx context.Context, tx repository.Tx, realmID uuid.UUID, series models.EquipmentInventorySeries) (string, error) {
	const maxAttempts = 50

	for i := 0; i < maxAttempts; i++ {
		seq, err := s.repo.NextInventoryNumber(ctx, tx, realmID, series)
		if err != nil {
			return "", fmt.Errorf("failed to get inventory number counter. error: %w", err)
		}
		number := models.InventoryNumber(series, seq)
		taken, err := s.repo.InventoryNumberExists(ctx, tx, realmID, number)
		if err != nil {
			return "", fmt.Errorf("failed to check inventory number. error: %w", err)
		}
		if !taken {
			return number, nil
		}
	}
	return "", fmt.Errorf("failed to generate inventory number for realm %s: no free value in %d attempts", realmID, maxAttempts)
}

// applyEquipmentDateCalculation вычисляет warranty_until/service_life_until из
// длительности (значение + единица: years/months). Гарантия отсчитывается от даты
// покупки, срок эксплуатации — от ввода в эксплуатацию, а если его нет — от даты
// покупки. При нулевой длительности присланная дата сохраняется как есть
// (legacy/ручной ввод/очистка).
func applyEquipmentDateCalculation(dto *models.EquipmentDTO) {
	normalizeDuration := func(value int, unit string) (int, string) {
		if value < 0 {
			value = 0
		}
		if unit != "months" {
			unit = "years"
		}
		return value, unit
	}
	calc := func(value int, unit string, base *string) *string {
		if value <= 0 {
			return nil
		}
		if base == nil || *base == "" {
			return nil
		}
		t, err := time.Parse("2006-01-02", *base)
		if err != nil {
			return nil
		}
		years, months := 0, 0
		if unit == "months" {
			months = value
		} else {
			years = value
		}
		until := t.AddDate(years, months, 0).Format("2006-01-02")
		return &until
	}

	dto.WarrantyDurationValue, dto.WarrantyDurationUnit = normalizeDuration(dto.WarrantyDurationValue, dto.WarrantyDurationUnit)
	if dto.WarrantyDurationValue > 0 {
		dto.WarrantyUntil = calc(dto.WarrantyDurationValue, dto.WarrantyDurationUnit, dto.PurchaseDate)
	} else if dto.WarrantyUntil != nil && *dto.WarrantyUntil == "" {
		dto.WarrantyUntil = nil
	}

	dto.ServiceLifeDurationValue, dto.ServiceLifeDurationUnit = normalizeDuration(dto.ServiceLifeDurationValue, dto.ServiceLifeDurationUnit)
	serviceBase := dto.CommissionedAt
	if serviceBase == nil || *serviceBase == "" {
		serviceBase = dto.PurchaseDate
	}
	if dto.ServiceLifeDurationValue > 0 {
		dto.ServiceLifeUntil = calc(dto.ServiceLifeDurationValue, dto.ServiceLifeDurationUnit, serviceBase)
	} else if dto.ServiceLifeUntil != nil && *dto.ServiceLifeUntil == "" {
		dto.ServiceLifeUntil = nil
	}
}

// deriveHolderStatus выводит пару «на складе»/«в эксплуатации» из держателя и
// вызывается после normalizeEquipmentDTO (пустой holderName должен стать nil).
//
// Эти два статуса — следствие выдачи/размещения: Assign/Unassign проставляют их
// вместе с держателем (SetHolderAndStatus). Форма присылает статус и держателя
// независимо, и без вывода получалась единица «в эксплуатации» без держателя/места.
//
// in_use без персонального держателя, но с площадкой/локацией — допустимое
// состояние «размещено/введено в эксплуатацию на месте» (сервер, коммутатор и т.п.).
// in_stock с площадкой/локацией остаётся складом на площадке.
//
// Остальные статусы (ремонт, дефект, резерв, списание) задаются отдельными
// операциями и от держателя не зависят.
func deriveHolderStatus(dto *models.EquipmentDTO) {
	if dto.Status != models.EquipmentStatusInStock && dto.Status != models.EquipmentStatusInUse {
		return
	}
	if dto.HolderUserID != nil || (dto.HolderName != nil && *dto.HolderName != "") {
		dto.Status = models.EquipmentStatusInUse
		return
	}
	if dto.Status == models.EquipmentStatusInUse && (dto.SiteID != nil || dto.LocationID != nil) {
		return
	}
	dto.Status = models.EquipmentStatusInStock
}

// collectSubtree собирает единицу и весь её состав: физических потомков
// (parent_id) и, для комплектов, текущих логических участников (kit_compositions).
func (s *EquipmentService) collectSubtree(ctx context.Context, realmID, rootID uuid.UUID) ([]*models.Equipment, error) {
	seen := map[uuid.UUID]bool{}
	result := []*models.Equipment{}
	queue := []uuid.UUID{rootID}

	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] {
			continue
		}
		seen[id] = true

		item, err := s.repo.GetByID(ctx, &models.GetEquipmentByIdDTO{ID: id, RealmID: realmID})
		if err != nil {
			return nil, err
		}
		result = append(result, item)

		children, err := s.repo.GetChildren(ctx, realmID, id)
		if err != nil {
			return nil, err
		}
		for _, c := range children {
			queue = append(queue, c.ID)
		}
		if item.IsKit {
			members, err := s.repo.GetOpenComposition(ctx, id)
			if err != nil {
				return nil, err
			}
			for _, m := range members {
				queue = append(queue, m.ID)
			}
		}
	}
	return result, nil
}

func actorID(a *models.Actor) *uuid.UUID {
	if a == nil || a.ID == uuid.Nil {
		return nil
	}
	id := a.ID
	return &id
}
