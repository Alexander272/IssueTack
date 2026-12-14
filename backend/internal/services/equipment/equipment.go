package equipment

import (
	"context"
	"errors"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/services/txmanager"

	"github.com/Alexander272/IssueTrack/backend/internal/config"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// EquipmentService — сервис учёта оборудования (справочник типов и единицы).
type EquipmentService struct {
	repo repository.Equipment
	tm   txmanager.Manager
	// conf — каталог и лимит загрузок: подписанные акты лежат рядом с вложениями
	// заявок, поэтому берут те же настройки файлового хранилища.
	conf *config.FileServerConfig
	// erpConf — реквизиты ERP-заявки (категория/группа/площадка). Пусто — заявки
	// на передачу техники в 1C:ERP не создаются.
	erpConf config.EquipmentConfig
	// tickets — создатель заявок. TicketService собирается раньше оборудования,
	// поэтому зависимость приходит конструктором. nil допустим: тогда ERP-заявка
	// не создаётся.
	tickets TicketCreator
	// access — проверка «начальник области» (realm supervisor) для списания.
	// nil — списание запрещено.
	access EquipmentAccessChecker
	// periodicStarter — автостарт периодических задач оборудования после выдачи
	// (тип с autoStartOnFirstAssign → первая pending-задача на дату выдачи + период).
	// nil — автостарт отключён.
	periodicStarter PeriodicTaskStarter
	// locations — справочник расположений площадки. Проверяет, что locationId
	// существует и принадлежит выбранной площадке, и резолвит подпись для снимка.
	locations repository.SiteLocations
	// operationTasks — правила автоматических задач после выдачи/возврата.
	// nil — работает только старый fallback из конфигурации (erpConf).
	operationTasks OperationTaskRunner
	// attachments — вложения единицы (фото, документы): чистка при удалении.
	// nil допустим (тесты без файлового хранилища) — тогда вложений не чистим.
	attachments EquipmentAttachments
}

// EquipmentDeps — зависимости сервиса оборудования. Все они известны на этапе
// сборки: TicketService, сервис доступа и сервисы автоматических задач создаются
// раньше, поэтому позднее связывание сеттерами больше не требуется.
type EquipmentDeps struct {
	Repo            repository.Equipment
	TxManager       txmanager.Manager
	Conf            *config.FileServerConfig
	ERPConfig       config.EquipmentConfig
	Tickets         TicketCreator
	Access          EquipmentAccessChecker
	PeriodicStarter PeriodicTaskStarter
	OperationTasks  OperationTaskRunner
	Locations       repository.SiteLocations
	Attachments     EquipmentAttachments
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

// EquipmentAttachments — узкий срез сервиса вложений для очистки при удалении
// единицы (как у тикетов): строки в транзакции DeleteByEntity, файлы —
// RemoveEntityDir строго после коммита. Реализуется AttachmentService.
type EquipmentAttachments interface {
	DeleteByEntity(ctx context.Context, tx repository.Tx, entityType string, entityID uuid.UUID) error
	RemoveEntityDir(entityType string, entityID uuid.UUID)
}

// NewEquipmentService создаёт EquipmentService.
func NewEquipmentService(deps *EquipmentDeps) *EquipmentService {
	return &EquipmentService{
		repo:            deps.Repo,
		tm:              deps.TxManager,
		conf:            deps.Conf,
		erpConf:         deps.ERPConfig,
		tickets:         deps.Tickets,
		access:          deps.Access,
		periodicStarter: deps.PeriodicStarter,
		operationTasks:  deps.OperationTasks,
		locations:       deps.Locations,
		attachments:     deps.Attachments,
	}
}

func (s *EquipmentService) Tickets() TicketCreator               { return s.tickets }
func (s *EquipmentService) Access() EquipmentAccessChecker       { return s.access }
func (s *EquipmentService) PeriodicStarter() PeriodicTaskStarter { return s.periodicStarter }
func (s *EquipmentService) OperationTasks() OperationTaskRunner  { return s.operationTasks }
func (s *EquipmentService) Locations() repository.SiteLocations  { return s.locations }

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
