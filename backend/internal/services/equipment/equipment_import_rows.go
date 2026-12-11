package equipment

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// importRow импортирует одну строку файла. Любая проблема строки — это отказ по
// строке, а не отказ всего импорта: остальные строки импортируются.
func (s *EquipmentImportService) importRow(
	ctx context.Context,
	dto *models.EquipmentImportDTO,
	columns *importColumns,
	table *importTable,
	row []string,
	rowIndex int,
	refs *importRefs,
	quantity string,
) *models.EquipmentImportRowResult {
	result := &models.EquipmentImportRowResult{
		Row:    rowIndex + 2, // +1 — заголовок, +1 — нумерация с единицы
		Status: models.EquipmentImportRowFailed,
	}
	result.Name = columns.cell(row, importColName)
	if result.Name == "" {
		result.Error = "не указано наименование"
		return result
	}

	notes := []string{}

	// Тип. Неизвестный тип — отказ по строке: создать тип «на лету» нельзя,
	// у типа есть вид (устройство/комплектующее/расходник/периферия), а из
	// названия он не выводится.
	typeName := columns.cell(row, importColType)
	if typeName == "" {
		result.Error = "не указан тип оборудования"
		return result
	}
	eqType, ok := refs.types[normalizeImportText(typeName)]
	if !ok {
		result.Error = fmt.Sprintf("тип «%s» не найден в справочнике", typeName)
		return result
	}

	// Площадка: в файле она названием, в базе — ссылкой. Не найдена — отказ:
	// молча создавать площадки из файла нельзя, это справочник другой ветки.
	var siteID *uuid.UUID
	if siteName := columns.cell(row, importColSite); siteName != "" {
		site, ok := refs.sites[normalizeImportText(siteName)]
		if !ok {
			result.Error = fmt.Sprintf("площадка «%s» не найдена", siteName)
			return result
		}
		siteID = &site.ID
	}

	// Получатель. Если сотрудник нашёлся — ссылка на пользователя; если нет —
	// свободное значение: человек существует, но в системе его нет.
	var holderUserID *uuid.UUID
	var holderName *string
	result.Holder = columns.cell(row, importColHolder)
	if result.Holder != "" {
		if user, found := refs.holders.find(result.Holder); found {
			holderUserID = &user.ID
			result.HolderFound = true
		} else {
			holderName = &result.Holder
			notes = append(notes, "получатель не найден среди пользователей — записан свободным значением")
		}
	}

	// Статус. «На складе»/«в эксплуатации» — не состояние, а следствие
	// выдачи, поэтому вручную их не задать: статус выводится из держателя.
	status, err := importStatus(columns.cell(row, importColStatus), holderUserID != nil || holderName != nil, siteID != nil)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	if status == models.EquipmentStatusInStock && (holderUserID != nil || holderName != nil) {
		notes = append(notes, "указан получатель — единица числится в эксплуатации")
	}
	if status == models.EquipmentStatusInUse && holderUserID == nil && holderName == nil {
		notes = append(notes, "статус «в эксплуатации» без получателя — единица числится установленной на площадке")
	}

	purchaseDate, err := columns.date(row, table, rowIndex, importColPurchase)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	commissionedAt, err := columns.date(row, table, rowIndex, importColCommissioned)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	warrantyUntil, err := columns.date(row, table, rowIndex, importColWarranty)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	serviceLifeUntil, err := columns.date(row, table, rowIndex, importColServiceLife)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	issuedStr, err := columns.date(row, table, rowIndex, importColIssued)
	if err != nil {
		result.Error = err.Error()
		return result
	}

	locationName := columns.cell(row, importColLocation)
	// Единица должна быть физически учтена: держатель, площадка или локация.
	// Проверяем до вставки, чтобы пользователь получил внятную причину, а не
	// ошибку CHECK-ограничения из базы.
	if holderUserID == nil && holderName == nil && siteID == nil && locationName == "" {
		result.Error = "не указан получатель, площадка или локация — единицу негде учесть"
		return result
	}

	// Локация — справочник площадки: неизвестное название не создаётся на лету,
	// а без площадки нельзя понять, к какому справочнику она относится.
	var locationID *uuid.UUID
	if locationName != "" {
		if siteID == nil {
			result.Error = "указана локация без площадки — нельзя определить, какому справочнику она принадлежит"
			return result
		}
		location, ok := refs.locations[*siteID][normalizeImportText(locationName)]
		if !ok {
			result.Error = fmt.Sprintf("локация «%s» не найдена на площадке «%s»", locationName, columns.cell(row, importColSite))
			return result
		}
		locationID = &location.ID
	}

	// Количественные позиции не выдаются: держатель из файла игнорируется,
	// а обязателен остаток. Режим прихода/установки остатка выбирает пользователь
	// в диалоге импорта; по умолчанию повтор файла не удваивает количество.
	if eqType.QuantityTracked {
		if siteID == nil && locationID == nil {
			result.Error = "не указана площадка или локация — количественную позицию негде учесть"
			return result
		}
		mode := QuantityModeSet
		if dto.QuantityMode == string(QuantityModeIncome) {
			mode = QuantityModeIncome
		}
		if quantity == "" {
			quantity = columns.cell(row, importColQuantity)
		}
		if _, err := parseQuantity(quantity, mode == QuantityModeSet); err != nil {
			result.Error = "не указано корректное количество"
			return result
		}
		createDTO := &models.EquipmentDTO{
			RealmID: dto.RealmID, TypeID: &eqType.ID, Name: result.Name,
			Vendor: columns.cell(row, importColVendor), Model: columns.cell(row, importColModel),
			SiteID: siteID, LocationID: locationID, Status: models.EquipmentStatusInStock,
			PurchaseDate: purchaseDate, CommissionedAt: commissionedAt,
			WarrantyUntil: warrantyUntil, Notes: columns.cell(row, importColNotes),
			Specs: columns.specs(row), Actor: dto.Actor,
		}
		if dto.Actor != nil && dto.Actor.ID != uuid.Nil {
			createDTO.CreatedBy = &dto.Actor.ID
		}
		created, err := s.equipment.ApplyQuantity(ctx, createDTO, quantity, mode)
		if err != nil {
			result.Error = importErrorMessage(err)
			return result
		}
		result.Status = models.EquipmentImportRowCreated
		result.EquipmentID = &created.Equipment.ID
		result.QuantityBefore = created.QuantityBefore
		result.QuantityAfter = created.Equipment.Quantity
		result.Note = "количество: " + created.QuantityBefore + " → " + created.Equipment.Quantity + " " + string(created.Equipment.Unit)
		return result
	}

	createDTO := &models.CreateEquipmentDTO{}
	createDTO.RealmID = dto.RealmID
	createDTO.TypeID = &eqType.ID
	createDTO.Name = result.Name
	createDTO.Vendor = columns.cell(row, importColVendor)
	createDTO.Model = columns.cell(row, importColModel)
	createDTO.SerialNumber = optionalImportText(columns.cell(row, importColSerial))
	createDTO.InventoryNumber = optionalImportText(columns.cell(row, importColInventory))
	createDTO.Shop = optionalImportText(columns.cell(row, importColShop))
	createDTO.OrderNumber = optionalImportText(columns.cell(row, importColOrder))
	createDTO.Status = status
	createDTO.SiteID = siteID
	createDTO.HolderUserID = holderUserID
	createDTO.HolderName = holderName
	createDTO.LocationID = locationID
	createDTO.PurchaseDate = purchaseDate
	createDTO.CommissionedAt = commissionedAt
	createDTO.WarrantyUntil = warrantyUntil
	createDTO.ServiceLifeUntil = serviceLifeUntil
	createDTO.Notes = columns.cell(row, importColNotes)
	createDTO.Specs = columns.specs(row)
	if dto.Actor != nil && dto.Actor.ID != uuid.Nil {
		createDTO.CreatedBy = &dto.Actor.ID
		createDTO.Actor = dto.Actor
	}

	created, err := s.equipment.Create(ctx, createDTO)
	if err != nil {
		result.Error = importErrorMessage(err)
		return result
	}

	// Единица числится в эксплуатации (получен): выдача — отдельная операция,
	// но только когда в файле явно указана дата выдачи. Пустая дата означает,
	// что факта выдачи как события нет: нечего писать в историю и не за что
	// запускать автоматические задачи (в т.ч. заявку в 1C:ERP). Дату «сейчас»
	// подставлять нельзя — это выдуманный факт.
	if created.Status == models.EquipmentStatusInUse && issuedStr != nil && *issuedStr != "" {
		issuedAt, issuedErr := time.Parse(time.DateOnly, *issuedStr)
		if issuedErr != nil {
			result.Error = "не удалось разобрать дату выдачи"
			return result
		}
		if err := s.equipment.Assign(ctx, &models.AssignEquipmentDTO{
			ID:         created.ID,
			RealmID:    dto.RealmID,
			UserID:     holderUserID,
			HolderName: holderName,
			SiteID:     siteID,
			LocationID: locationID,
			Comment:    "Импорт",
			SkipAct:    true,
			// Импорт создаёт единицу уже с держателем; отдельная операция выдачи
			// тут не проводится, поэтому автоматические задачи не запускаем.
			SkipOperationTasks: true,
			AssignedAt:         &issuedAt,
			Actor:              createDTO.Actor,
		}); err != nil {
			result.Error = importErrorMessage(err)
			return result
		}
	}

	result.Status = models.EquipmentImportRowCreated
	result.EquipmentID = &created.ID
	result.InventoryNumber = created.InventoryNumber
	result.Note = strings.Join(notes, "; ")
	return result
}
