package equipment

import (
	"context"
	"fmt"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
)

// EquipmentImportService — импорт единиц оборудования из файла (xlsx или csv).
//
// Импорт только создаёт: уже заведённые единицы не трогаются. Ошибка в строке
// не отменяет импорт остальных — в отчёте видно, что именно не получилось и
// почему, поэтому файл можно поправить и загрузить заново.
//
// Единицы создаются через обычный сервис оборудования, поэтому действуют все
// его правила: нормализация полей, вывод статуса из держателя, генерация
// инвентарного номера, добавление магазина в справочник подсказок.
type EquipmentImportService struct {
	// equipment — создание единиц (тот же сервис, что и у формы).
	equipment Equipment
	// sites — справочник площадок: в файле площадка приходит названием.
	sites repository.Sites
	// locations — расположения площадок: в файле приходят названием и
	// разрешаются только внутри уже найденной площадки.
	locations repository.SiteLocations
	// users — пользователи реалма: в файле получатель приходит ФИО.
	users repository.Users
}

// EquipmentImportDeps — зависимости сервиса импорта оборудования.
type EquipmentImportDeps struct {
	Equipment Equipment
	Sites     repository.Sites
	Users     repository.Users
	Locations repository.SiteLocations
}

// EquipmentImport — интерфейс импорта единиц оборудования из файла.
type EquipmentImport interface {
	Import(ctx context.Context, dto *models.EquipmentImportDTO) (*models.EquipmentImportResult, error)
}

var _ EquipmentImport = (*EquipmentImportService)(nil)

// NewEquipmentImportService создаёт сервис импорта оборудования.
func NewEquipmentImportService(deps *EquipmentImportDeps) *EquipmentImportService {
	return &EquipmentImportService{
		equipment: deps.Equipment,
		sites:     deps.Sites,
		users:     deps.Users,
		locations: deps.Locations,
	}
}

func (s *EquipmentImportService) Locations() repository.SiteLocations { return s.locations }

// Import читает файл и создаёт единицы оборудования.
func (s *EquipmentImportService) Import(ctx context.Context, dto *models.EquipmentImportDTO) (*models.EquipmentImportResult, error) {
	mode := QuantityModeSet
	switch dto.QuantityMode {
	case "":
	case string(QuantityModeIncome):
		mode = QuantityModeIncome
	case string(QuantityModeSet):
	default:
		return nil, fmt.Errorf("%w: неизвестный режим импорта количества", models.ErrInvalidInput)
	}
	table, err := readImportTable(dto.File, dto.FileName)
	if err != nil {
		return nil, err
	}
	if table.close != nil {
		defer table.close()
	}

	if len(table.rows) > importMaxRows {
		return nil, fmt.Errorf("%w: в файле %d строк, максимум %d", models.ErrInvalidInput, len(table.rows), importMaxRows)
	}

	columns, err := mapImportColumns(table.header)
	if err != nil {
		return nil, err
	}

	refs, err := s.loadRefs(ctx, dto.RealmID)
	if err != nil {
		return nil, err
	}

	result := &models.EquipmentImportResult{Rows: []*models.EquipmentImportRowResult{}}
	// Строки одного товара внутри файла складываются до вставки: импорт
	// количественной позиции — одна операция на товар, а не на строку.
	quantities := aggregateImportQuantities(columns, table, refs, mode)
	processed := map[string]bool{}
	for i, row := range table.rows {
		if isEmptyImportRow(row) {
			continue
		}
		key := importRowKey(columns, row, refs)
		if _, isQuantity := quantities[key]; isQuantity {
			if processed[key] {
				// Повтор строки с тем же ключом: количество уже учтено в первом вызове.
				continue
			}
			processed[key] = true
		}

		rowResult := s.importRow(ctx, dto, columns, table, row, i, refs, quantities[key])
		result.Total++
		if rowResult.Status == models.EquipmentImportRowCreated {
			result.Created++
		} else {
			result.Failed++
		}
		result.Rows = append(result.Rows, rowResult)
	}
	return result, nil
}
