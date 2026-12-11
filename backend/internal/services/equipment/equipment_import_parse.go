package equipment

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/goccy/go-json"
)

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

// importStatus переводит статус из файла в статус единицы.
//
// in_stock/in_use — выводимые из держателя/размещения, поэтому в файле их
// быть не должно: «в эксплуатации» принимается при получателе (выдана
// человеку) или при площадке (установлена на месте без держателя — у
// такого оборудования держателя может не быть вовсе). Без обоих — отказ
// по строке: ставить in_use не на что опереть.
func importStatus(raw string, hasHolder, hasPlace bool) (models.EquipmentStatus, error) {
	switch normalizeImportText(raw) {
	case "", "на складе", "склад", "в наличии", "in_stock", "stock":
		return models.EquipmentStatusInStock, nil
	case "в эксплуатации", "выдан", "на руках", "in_use":
		if !hasHolder && !hasPlace {
			return "", fmt.Errorf("указан статус «в эксплуатации», но не указан ни получатель, ни площадка")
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
