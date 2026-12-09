package equipment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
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

// aggregateImportQuantities суммирует количество по ключу товара внутри файла.
// Ключ — те же поля, что и в merge_key БД: тип, наименование, вендор, модель,
// площадка и локация (нормализованные). Невалидная строка остаётся в файле и
// разберётся обычным importRow — она назначит отказ по строке.
func aggregateImportQuantities(columns *importColumns, table *importTable, refs *importRefs, mode QuantityMode) map[string]string {
	result := map[string]string{}
	sums := map[string]int64{}
	for _, row := range table.rows {
		if isEmptyImportRow(row) {
			continue
		}
		eqType, ok := refs.types[normalizeImportText(columns.cell(row, importColType))]
		if !ok || !eqType.QuantityTracked {
			continue
		}
		value, err := models.ParseQuantity(columns.cell(row, importColQuantity))
		if err != nil || value < 0 || (value == 0 && mode == QuantityModeIncome) {
			continue
		}
		key := importRowKey(columns, row, refs)
		sums[key] += value
		result[key] = models.FormatQuantity(sums[key])
	}
	return result
}

// importRowKey — ключ товара в рамках файла. Used both for aggregation and for
// skipping repeated rows; unknown type/site falls back to raw text so a bad row
// is still reported by importRow.
func importRowKey(columns *importColumns, row []string, refs *importRefs) string {
	typeKey := normalizeImportText(columns.cell(row, importColType))
	if eqType, ok := refs.types[typeKey]; ok {
		typeKey = eqType.ID.String()
	}
	siteKey := normalizeImportText(columns.cell(row, importColSite))
	if site, ok := refs.sites[siteKey]; ok {
		siteKey = site.ID.String()
	}
	locationKey := normalizeImportText(columns.cell(row, importColLocation))
	if siteID, ok := refs.sites[normalizeImportText(columns.cell(row, importColSite))]; ok {
		if location, ok := refs.locations[siteID.ID][locationKey]; ok {
			locationKey = location.ID.String()
		}
	}
	// Текстовые поля нормализуются так же, как сервис нормализует их перед
	// записью, а затем — как сгенерированная колонка БД (lower+btrim). Иначе
	// NBSP/tab из Excel разведут дубли по разным карточкам.
	return strings.Join([]string{
		typeKey, normKey(normalizeEquipmentText(columns.cell(row, importColName))),
		normKey(normalizeEquipmentText(columns.cell(row, importColVendor))),
		normKey(normalizeEquipmentText(columns.cell(row, importColModel))),
		siteKey, locationKey,
	}, mergeKeySeparator)
}

// importRefs — справочники реалма, разрешённые один раз на весь файл: иначе на
// каждую строку шли бы запросы за типами, площадками и пользователями.
type importRefs struct {
	// types — типы оборудования по нормализованному названию.
	types map[string]*models.EquipmentType
	// sites — площадки по нормализованному названию.
	sites map[string]*models.Site
	// locations — расположения каждой площадки по нормализованному названию.
	// Неизвестное название — отказ строки, а не создание справочника на лету.
	locations map[uuid.UUID]map[string]*models.SiteLocation
	// holders — пользователи реалма для поиска получателя по ФИО/логину.
	holders *importHolderIndex
}

// loadRefs загружает справочники, нужные импорту.
func (s *EquipmentImportService) loadRefs(ctx context.Context, realmID uuid.UUID) (*importRefs, error) {
	refs := &importRefs{
		types:     map[string]*models.EquipmentType{},
		sites:     map[string]*models.Site{},
		locations: map[uuid.UUID]map[string]*models.SiteLocation{},
		holders:   newImportHolderIndex(),
	}

	types, err := s.equipment.GetTypes(ctx, &models.GetEquipmentTypesDTO{RealmID: realmID})
	if err != nil {
		return nil, fmt.Errorf("failed to get equipment types. error: %w", err)
	}
	for _, item := range types {
		key := normalizeImportText(item.Name)
		if key == "" {
			continue
		}
		if _, exists := refs.types[key]; !exists {
			refs.types[key] = item
		}
	}

	sites, err := s.sites.Get(ctx, &models.GetSitesDTO{IncludeHidden: true})
	if err != nil {
		return nil, fmt.Errorf("failed to get sites. error: %w", err)
	}
	for _, item := range sites {
		key := normalizeImportText(item.Name)
		if key == "" {
			continue
		}
		if _, exists := refs.sites[key]; !exists {
			refs.sites[key] = item
		}
	}

	// Расположения загружаются один раз на все площадки файла: в строке их
	// десятки, а справочник меняется редко.
	if s.locations != nil {
		for _, site := range sites {
			items, err := s.locations.GetBySite(ctx, site.ID, false)
			if err != nil {
				return nil, fmt.Errorf("failed to get site locations. error: %w", err)
			}
			byName := map[string]*models.SiteLocation{}
			for _, item := range items {
				key := normalizeImportText(item.Name)
				if key == "" {
					continue
				}
				if _, exists := byName[key]; !exists {
					byName[key] = item
				}
			}
			refs.locations[site.ID] = byName
		}
	}

	users, err := s.users.GetAll(ctx, &realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get users. error: %w", err)
	}
	for _, item := range users {
		refs.holders.add(item)
	}

	return refs, nil
}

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
	status, err := importStatus(columns.cell(row, importColStatus), holderUserID != nil || holderName != nil)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	if status == models.EquipmentStatusInStock && (holderUserID != nil || holderName != nil) {
		notes = append(notes, "указан получатель — единица числится в эксплуатации")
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

// importStatus переводит статус из файла в статус единицы.
//
// in_stock/in_use — выводимые из держателя, поэтому в файле их быть не
// должно: «в эксплуатации» без получателя противоречит правилу «выданная
// единица имеет держателя» — это отказ по строке.
func importStatus(raw string, hasHolder bool) (models.EquipmentStatus, error) {
	switch normalizeImportText(raw) {
	case "", "на складе", "склад", "в наличии", "in_stock", "stock":
		return models.EquipmentStatusInStock, nil
	case "в эксплуатации", "выдан", "на руках", "in_use":
		if !hasHolder {
			return "", fmt.Errorf("указан статус «в эксплуатации», но получатель не задан")
		}
		return models.EquipmentStatusInUse, nil
	case "ремонт", "в ремонте", "repair":
		return models.EquipmentStatusRepair, nil
	case "дефект", "дефектное", "неисправно", "defective":
		return models.EquipmentStatusDefective, nil
	case "резерв", "зарезервировано", "reserved":
		return models.EquipmentStatusReserved, nil
	case "списано", "списано с учета", "written_off":
		return models.EquipmentStatusWrittenOff, nil
	default:
		return "", fmt.Errorf("неизвестный статус «%s»", raw)
	}
}

// importErrorMessage переводит ошибку в текст для отчёта: доменная ошибка
// знает своё человеческое сообщение, остальное — как есть.
func importErrorMessage(err error) string {
	var domainErr *models.DomainError
	if errors.As(err, &domainErr) {
		return domainErr.Message()
	}
	return err.Error()
}

// optionalImportText превращает пустую строку в nil: пустое поле — это
// «не задано», а не пустое значение.
func optionalImportText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// importHolderIndex — поиск получателя среди пользователей реалма по ФИО,
// логину или почте. Ключи нормализованы, поэтому «Иванов  Иван» и «иванов
// иван» — один ключ.
type importHolderIndex struct {
	byKey map[string][]*models.UserData
}

// newImportHolderIndex создаёт пустой индекс получателей.
func newImportHolderIndex() *importHolderIndex {
	return &importHolderIndex{byKey: map[string][]*models.UserData{}}
}

// add добавляет пользователя в индекс под всеми его ключами.
func (i *importHolderIndex) add(user *models.UserData) {
	for _, key := range importHolderKeys(user) {
		if key == "" {
			continue
		}
		i.byKey[key] = append(i.byKey[key], user)
	}
}

// find ищет получателя по значению из файла.
//
// Активные пользователи предпочтительнее: однофамилец отключённый не должен
// перехватывать выдачу у живого сотрудника. Неоднозначность (несколько
// совпадений) считается «не нашли»: имя записывается свободным значением,
// а не приписывается случайному сотруднику.
func (i *importHolderIndex) find(name string) (*models.UserData, bool) {
	candidates := i.byKey[normalizeImportText(name)]
	if len(candidates) == 0 {
		return nil, false
	}
	active := make([]*models.UserData, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.IsActive {
			active = append(active, candidate)
		}
	}
	if len(active) > 0 {
		candidates = active
	}
	if len(candidates) != 1 {
		return nil, false
	}
	return candidates[0], true
}

// importHolderKeys — ключи пользователя: логин, ФИО в обоих порядках и почта.
func importHolderKeys(user *models.UserData) []string {
	first := strings.TrimSpace(user.FirstName)
	last := strings.TrimSpace(user.LastName)
	return []string{
		normalizeImportText(user.Username),
		normalizeImportText(last + " " + first),
		normalizeImportText(first + " " + last),
		normalizeImportText(user.Email),
	}
}

// date разбирает дату в колонке: пустая ячейка — дата не задана.
func (c *importColumns) date(row []string, table *importTable, rowIndex int, key string) (*string, error) {
	idx, ok := c.byKey[key]
	if !ok {
		return nil, nil
	}
	text := ""
	if idx < len(row) {
		text = strings.TrimSpace(row[idx])
	}
	if text == "" {
		return nil, nil
	}
	raw := ""
	if table.rawCell != nil {
		raw = table.rawCell(idx, rowIndex)
	}
	value, ok := parseImportDate(text, raw)
	if !ok {
		return nil, fmt.Errorf("не удалось разобрать дату «%s»", text)
	}
	return &value, nil
}

// specs собирает характеристики единицы из колонок, которые не стали полями:
// характеристики — свободный словарь, поэтому лишняя колонка не теряется.
func (c *importColumns) specs(row []string) json.RawMessage {
	specs := map[string]string{}
	for i, idx := range c.specColumns {
		if idx >= len(row) {
			continue
		}
		value := strings.TrimSpace(row[idx])
		if value == "" {
			continue
		}
		header := c.specHeaders[i]
		if header == "" {
			continue
		}
		specs[header] = value
	}
	if len(specs) == 0 {
		return json.RawMessage("{}")
	}
	data, err := json.Marshal(specs)
	if err != nil {
		return json.RawMessage("{}")
	}
	return data
}
