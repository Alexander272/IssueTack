package equipment

import (
	"context"
	"fmt"
	"io"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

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
	// CreateBatch создаёт пачку одинаковых единиц по серийным номерам или количеству.
	CreateBatch(ctx context.Context, dto *models.EquipmentBatchCreateDTO) (*models.EquipmentBatchCreateResult, error)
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
