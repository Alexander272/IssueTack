package licenses

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/transform"
)

// Парсер файла импорта лицензий — тот же приём, что у оборудования
// (equipment_import_file.go): xlsx (первый лист с данными, «сырые» значения
// для серийных дат) или csv (; , \t |, utf-8/windows-1251, BOM), .xls — отказ.
// Колонки распознаются по синонимам заголовков; неизвестные игнорируются.

// Предохранитель от файла в десятки тысяч строк (отчёт держится в памяти).
const licenseImportMaxRows = 5000

// licenseImportDateLayouts — форматы дат выгрузок; первый подходящий решает.
var licenseImportDateLayouts = []string{
	"2006-01-02",
	"02.01.2006",
	"2.1.2006",
	"02/01/2006",
	"2/1/2006",
	"2006/01/02",
	"02-01-2006",
	"2-1-2006",
	"2006-01-02 15:04:05",
	"02.01.2006 15:04:05",
	"20060102",
	"02.01.06",
	"2.1.06",
}

type licenseImportTable struct {
	header  []string
	rows    [][]string
	rawCell func(col, row int) string
	close   func()
}

func readLicenseImportTable(r io.Reader, fileName string) (*licenseImportTable, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("failed to read import file. error: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("%w: файл пуст", models.ErrInvalidInput)
	}
	if isLegacyXLS(data) {
		return nil, fmt.Errorf("%w: формат .xls не поддерживается — сохраните книгу как .xlsx или .csv", models.ErrInvalidInput)
	}
	if isXLSXContent(data, fileName) {
		return readLicenseXLSXTable(data)
	}
	return readLicenseCSVTable(data)
}

func isXLSXContent(data []byte, fileName string) bool {
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return true
	}
	name := strings.ToLower(fileName)
	return strings.HasSuffix(name, ".xlsx") || strings.HasSuffix(name, ".xlsm")
}

func isLegacyXLS(data []byte) bool {
	return bytes.HasPrefix(data, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
}

func readLicenseXLSXTable(data []byte) (*licenseImportTable, error) {
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: не удалось открыть книгу Excel: %v", models.ErrInvalidInput, err)
	}

	var (
		sheet string
		rows  [][]string
	)
	for _, name := range file.GetSheetList() {
		sheetRows, err := file.GetRows(name)
		if err != nil {
			continue
		}
		if len(sheetRows) > 0 {
			sheet, rows = name, sheetRows
			break
		}
	}
	if sheet == "" {
		file.Close()
		return nil, fmt.Errorf("%w: в книге нет ни одного листа с данными", models.ErrInvalidInput)
	}

	table := &licenseImportTable{
		header: rows[0],
		rows:   rows[1:],
		rawCell: func(col, row int) string {
			ref, err := excelize.CoordinatesToCellName(col+1, row+2)
			if err != nil {
				return ""
			}
			value, err := file.GetCellValue(sheet, ref, excelize.Options{RawCellValue: true})
			if err != nil {
				return ""
			}
			return value
		},
		close: func() { file.Close() },
	}
	return table, nil
}

func readLicenseCSVTable(data []byte) (*licenseImportTable, error) {
	text, err := decodeLicenseImportText(data)
	if err != nil {
		return nil, err
	}

	reader := csv.NewReader(strings.NewReader(text))
	reader.Comma = detectLicenseCSVDelimiter(text)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%w: не удалось разобрать csv: %v", models.ErrInvalidInput, err)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("%w: в файле нет ни одной строки", models.ErrInvalidInput)
	}

	return &licenseImportTable{header: records[0], rows: records[1:]}, nil
}

func decodeLicenseImportText(data []byte) (string, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if utf8.Valid(data) {
		return string(data), nil
	}
	decoded, _, err := transform.Bytes(charmap.Windows1251.NewDecoder(), data)
	if err != nil {
		return "", fmt.Errorf("%w: не удалось определить кодировку файла", models.ErrInvalidInput)
	}
	return string(decoded), nil
}

func detectLicenseCSVDelimiter(text string) rune {
	line := text
	if idx := strings.IndexByte(text, '\n'); idx >= 0 {
		line = text[:idx]
	}
	best, bestCount := ';', 0
	for _, candidate := range []rune{';', ',', '\t', '|'} {
		if count := strings.Count(line, string(candidate)); count > bestCount {
			best, bestCount = candidate, count
		}
	}
	return best
}

// Ключи полей лицензии в заголовках файла.
const (
	licColName       = "name"
	licColCategory   = "category"
	licColVendor     = "vendor"
	licColVersion    = "version"
	licColEdition    = "edition"
	licColExternal   = "external"
	licColKey        = "key"
	licColCardKey    = "card_key"
	licColLogin      = "login"
	licColPassword   = "password"
	licColTotal      = "total"
	licColUsed       = "used"
	licColHolders    = "holders"
	licColIssued     = "issued"
	licColShop       = "shop"
	licColOrder      = "order"
	licColSite       = "site"
	licColPurchase   = "purchase"
	licColActivation = "activation"
	licColTerm       = "term"
	licColExpires    = "expires"
	licColAutoRenew  = "auto_renew"
	licColRenewal    = "renewal"
	licColNotes      = "notes"
)

// licHeaderAliases — синонимы заголовков (ключи нормализованы normalizeLicenseImportText).
var licHeaderAliases = map[string]string{
	"наименование": licColName, "наименование лицензии": licColName, "название": licColName,
	"имя": licColName, "лицензия": licColName, "продукт": licColName, "оборудование": licColName,
	"name": licColName, "license": licColName, "product": licColName,

	"категория": licColCategory, "категория лицензии": licColCategory, "category": licColCategory,

	"производитель": licColVendor, "вендор": licColVendor, "vendor": licColVendor,
	"manufacturer": licColVendor, "бренд": licColVendor, "торговая марка": licColVendor,

	"версия": licColVersion, "версия продукта": licColVersion, "version": licColVersion,
	"product version": licColVersion,

	"редакция": licColEdition, "вид лицензии": licColEdition, "редакция вид лицензии": licColEdition,
	"редакция или вид": licColEdition, "система": licColEdition, "edition": licColEdition,
	"type": licColEdition, "тип": licColEdition,

	"идентификатор лицензии": licColExternal, "идентификатор у поставщика": licColExternal,
	"идентификатор": licColExternal, "id лицензии": licColExternal, "license id": licColExternal,
	"external id": licColExternal, "номер лицензии": licColExternal, "подписка id": licColExternal,

	"ключ": licColKey, "ключ лицензии": licColKey, "ключ активации": licColKey,
	"лицензионный ключ": licColKey, "key": licColKey, "license key": licColKey, "activation key": licColKey,
	// Продуктовый ключ, который вводят на компьютере (прежняя Excel-выгрузка).
	"microsoft office ввести на компьютер": licColKey, "ключ продукта": licColKey,
	"продуктовый ключ": licColKey, "ключ для ввода на компьютере": licColKey,

	// Ключ на карточке от поставщика — отдельный секрет (активация на сайте).
	"ключ на карточке который нужно активировать на сайте от поставщика": licColCardKey,
	"ключ на карточке": licColCardKey, "ключ с карточки": licColCardKey, "ключ карточки": licColCardKey,
	"ключ на сайте": licColCardKey, "активация на сайте": licColCardKey,
	"redeem key": licColCardKey, "card key": licColCardKey,

	"логин": licColLogin, "login": licColLogin, "учетная запись": licColLogin, "аккаунт": licColLogin,
	"email": licColLogin, "почта": licColLogin,

	"пароль": licColPassword, "password": licColPassword,

	"всего мест": licColTotal, "количество мест": licColTotal, "кол-во мест": licColTotal,
	"кол во мест": licColTotal, "мест": licColTotal, "seats": licColTotal, "total seats": licColTotal,
	"лицензий": licColTotal, "количество": licColTotal, "кол-во": licColTotal, "кол во": licColTotal,
	"quantity": licColTotal, "amount": licColTotal,

	"занято": licColUsed, "занято мест": licColUsed, "использовано": licColUsed, "used": licColUsed,
	"used seats": licColUsed,

	"пользователи": licColHolders, "держатели": licColHolders, "кто пользуется": licColHolders,
	"пользуется": licColHolders, "кому выдана": licColHolders, "выдан": licColHolders,
	"сотрудник": licColHolders, "сотрудники": licColHolders, "назначено": licColHolders,
	"holder": licColHolders, "holders": licColHolders, "assignees": licColHolders,
	"закреплено за": licColHolders, "владелец": licColHolders,

	"дата выдачи": licColIssued, "дата назначения": licColIssued, "issued": licColIssued,
	"issued date": licColIssued,

	"магазин": licColShop, "поставщик": licColShop, "shop": licColShop, "supplier": licColShop,

	"номер заказа": licColOrder, "заказ": licColOrder, "номер счёта": licColOrder, "номер счета": licColOrder,
	"order": licColOrder, "order number": licColOrder,

	"площадка": licColSite, "объект": licColSite, "site": licColSite, "местонахождение": licColSite,

	"дата покупки": licColPurchase, "дата приобретения": licColPurchase, "дата закупки": licColPurchase,
	"дата поступления": licColPurchase, "purchase": licColPurchase, "purchase date": licColPurchase,

	"дата активации": licColActivation, "активация": licColActivation, "activation": licColActivation,
	"activation date": licColActivation,

	// Срок в месяцах с активации — отдельная колонка, не путать с «срок»
	// ниже (он исторически означает дату окончания). Ключи — в нормализованном
	// виде («срок (мес.)» после normalizeLicenseImportText становится «срок мес.»).
	"срок мес.": licColTerm, "срок мес": licColTerm, "срок в месяцах": licColTerm,
	"срок от активации": licColTerm, "term months": licColTerm, "term": licColTerm,

	"действует до": licColExpires, "срок действия": licColExpires, "дата окончания": licColExpires,
	"окончание": licColExpires, "заканчивается": licColExpires, "expires": licColExpires,
	"expires at": licColExpires, "expiry": licColExpires, "срок": licColExpires,

	"автопродление": licColAutoRenew, "продление автоматически": licColAutoRenew,
	"auto renew": licColAutoRenew, "autorenew": licColAutoRenew,

	"задача на продление": licColRenewal, "создавать задачу": licColRenewal, "renewal task": licColRenewal,

	"примечания": licColNotes, "примечание": licColNotes, "комментарий": licColNotes,
	"заметки": licColNotes, "notes": licColNotes, "comment": licColNotes,
}

// licIgnoredHeaders — служебные колонки выгрузки: не поля лицензии.
var licIgnoredHeaders = map[string]bool{
	"номер": true, "номер строки": true, "п п": true, "строка": true,
	"row": true, "index": true, "порядковый номер": true, "порядок": true,
}

type licenseImportColumns struct {
	byKey map[string]int
}

func mapLicenseImportColumns(header []string) (*licenseImportColumns, error) {
	columns := &licenseImportColumns{byKey: map[string]int{}}

	for i, title := range header {
		key := normalizeLicenseImportText(title)
		if key == "" || licIgnoredHeaders[key] {
			continue
		}
		field, ok := licHeaderAliases[key]
		if !ok {
			continue // неизвестная колонка игнорируется, а не становится полем
		}
		if _, exists := columns.byKey[field]; !exists {
			columns.byKey[field] = i
		}
	}

	if _, ok := columns.byKey[licColName]; !ok {
		return nil, fmt.Errorf("%w: в файле нет колонки «Название»", models.ErrInvalidInput)
	}
	return columns, nil
}

func (c *licenseImportColumns) cell(row []string, key string) string {
	idx, ok := c.byKey[key]
	if !ok || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

func (c *licenseImportColumns) has(key string) bool {
	_, ok := c.byKey[key]
	return ok
}

// date разбирает дату колонки: пустая ячейка — дата не задана.
func (c *licenseImportColumns) date(row []string, table *licenseImportTable, rowIndex int, key string) (*string, error) {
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
	value, ok := parseLicenseImportDate(text, raw)
	if !ok {
		return nil, fmt.Errorf("не удалось разобрать дату «%s»", text)
	}
	return &value, nil
}

func normalizeLicenseImportText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "ё", "е")
	s = strings.ReplaceAll(s, "№", " ")
	s = strings.ReplaceAll(s, "/", " ")
	s = strings.ReplaceAll(s, "(", " ")
	s = strings.ReplaceAll(s, ")", " ")
	s = strings.ReplaceAll(s, ",", " ")
	return strings.Join(strings.Fields(s), " ")
}

func parseLicenseImportDate(text, raw string) (string, bool) {
	text = strings.TrimSpace(text)
	for _, layout := range licenseImportDateLayouts {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed.Format("2006-01-02"), true
		}
	}
	serial, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return "", false
	}
	parsed, err := excelize.ExcelDateToTime(serial, false)
	if err != nil {
		return "", false
	}
	if parsed.Year() < 1970 || parsed.Year() > 2100 {
		return "", false
	}
	return parsed.Format("2006-01-02"), true
}

func isEmptyLicenseImportRow(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}
