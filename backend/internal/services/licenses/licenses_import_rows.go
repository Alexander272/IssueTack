package licenses

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// importRow импортирует одну строку файла: создаёт лицензию обычным сервисом
// и по одному месту на каждого перечисленного держателя. Ошибка создания
// лицензии — failed по строке; ошибки назначений и расхождения счётчика
// «занято» — предупреждения в Note (сама лицензия при этом создана).
func (s *LicenseImportService) importRow(
	ctx context.Context,
	dto *models.LicenseImportDTO,
	columns *licenseImportColumns,
	table *licenseImportTable,
	row []string,
	rowIndex int,
	refs *licenseImportRefs,
) *models.LicenseImportRowResult {
	result := &models.LicenseImportRowResult{
		Row:  rowIndex + 2, // первая строка данных в Excel — строка 2
		Name: columns.cell(row, licColName),
	}
	fail := func(err error) *models.LicenseImportRowResult {
		result.Status = models.LicenseImportRowFailed
		result.Error = licenseImportErrorMessage(err)
		return result
	}

	if result.Name == "" {
		return fail(fmt.Errorf("не указано название лицензии"))
	}

	// Дедуп по ключу: повторный импорт того же файла (или дубль внутри файла)
	// не плодит вторую карточку с тем же ключом. Пустой ключ не дедупится —
	// разные покупки без ключа могут быть разными лицензиями.
	licenseKey := strings.TrimSpace(columns.cell(row, licColKey))
	if licenseKey != "" && refs.keys[licenseKey] {
		return fail(fmt.Errorf("пропущено: лицензия с таким ключом уже существует"))
	}

	totalSeats, err := parseLicenseImportInt(columns.cell(row, licColTotal))
	if err != nil {
		return fail(fmt.Errorf("не удалось разобрать количество мест «%s»", columns.cell(row, licColTotal)))
	}
	usedSeats, err := parseLicenseImportInt(columns.cell(row, licColUsed))
	if err != nil {
		return fail(fmt.Errorf("не удалось разобрать занятые места «%s»", columns.cell(row, licColUsed)))
	}

	autoRenew, err := parseLicenseImportBool(columns.cell(row, licColAutoRenew))
	if err != nil {
		return fail(err)
	}
	var renewalTaskEnabled *bool
	if columns.has(licColRenewal) {
		renewal, err := parseLicenseImportBool(columns.cell(row, licColRenewal))
		if err != nil {
			return fail(err)
		}
		if renewal != nil {
			renewalTaskEnabled = renewal
		}
	}

	purchaseDate, err := columns.date(row, table, rowIndex, licColPurchase)
	if err != nil {
		return fail(err)
	}
	activationDate, err := columns.date(row, table, rowIndex, licColActivation)
	if err != nil {
		return fail(err)
	}
	// Срок в месяцах с активации: сервис сам посчитает ExpiresAt, если задана
	// активация; без неё лицензия остаётся неактивированной (pending).
	var termMonths *int
	if columns.has(licColTerm) {
		termValue, err := parseLicenseImportInt(columns.cell(row, licColTerm))
		if err != nil {
			return fail(fmt.Errorf("не удалось разобрать срок в месяцах «%s»", columns.cell(row, licColTerm)))
		}
		if termValue > 0 {
			termMonths = &termValue
		}
	}
	expiresAt, err := columns.date(row, table, rowIndex, licColExpires)
	if err != nil {
		return fail(err)
	}
	issuedDate, err := columns.date(row, table, rowIndex, licColIssued)
	if err != nil {
		return fail(err)
	}

	var siteID *uuid.UUID
	if siteName := columns.cell(row, licColSite); siteName != "" {
		site, ok := refs.sites[normalizeLicenseImportText(siteName)]
		if !ok {
			return fail(fmt.Errorf("неизвестная площадка «%s»", siteName))
		}
		siteID = &site.ID
	}

	// Категория по названию; недостающую заводит импорт (категории ведёт
	// начальник реалма — у не-supervisor создание упадёт в отказ строки).
	var categoryID *uuid.UUID
	if categoryName := strings.TrimSpace(columns.cell(row, licColCategory)); categoryName != "" {
		key := normalizeLicenseImportText(categoryName)
		if category, ok := refs.categories[key]; ok {
			categoryID = &category.ID
		} else if created, err := s.licenses.CreateCategory(ctx, dto.Actor.ID, &models.LicenseCategoryDTO{
			RealmID: dto.RealmID, Name: categoryName, Actor: dto.Actor,
		}); err == nil {
			refs.categories[key] = created
			categoryID = &created.ID
		} else {
			return fail(fmt.Errorf("неизвестная категория «%s» (создать её может начальник реалма в настройках)", categoryName))
		}
	}

	created, err := s.licenses.Create(ctx, &models.LicenseDTO{
		RealmID:            dto.RealmID,
		Name:               result.Name,
		Vendor:             columns.cell(row, licColVendor),
		ExternalID:         columns.cell(row, licColExternal),
		Version:            columns.cell(row, licColVersion),
		Edition:            columns.cell(row, licColEdition),
		Login:              columns.cell(row, licColLogin),
		Password:           columns.cell(row, licColPassword),
		LicenseKey:         columns.cell(row, licColKey),
		CardKey:            columns.cell(row, licColCardKey),
		TotalSeats:         totalSeats,
		PurchaseDate:       purchaseDate,
		ActivationDate:     activationDate,
		TermMonths:         termMonths,
		ExpiresAt:          expiresAt,
		AutoRenew:          autoRenew != nil && *autoRenew,
		Shop:               columns.cell(row, licColShop),
		OrderNumber:        columns.cell(row, licColOrder),
		SiteID:             siteID,
		CategoryID:         categoryID,
		RenewalTaskEnabled: renewalTaskEnabled,
		Notes:              columns.cell(row, licColNotes),
		CreatedBy:          &dto.Actor.ID,
		Actor:              dto.Actor,
	})
	if err != nil {
		return fail(err)
	}

	result.Status = models.LicenseImportRowCreated
	result.LicenseID = &created.ID
	if licenseKey != "" {
		refs.keys[licenseKey] = true
	}

	notes := []string{}

	// Держатели: по одному месту на каждого перечисленного. Неизвестный
	// сотрудник — свободное ФИО (как у оборудования), а не отказ строки.
	holders := splitLicenseHolders(columns.cell(row, licColHolders))
	var issuedAt *time.Time
	if issuedDate != nil {
		if parsed, err := time.Parse("2006-01-02", *issuedDate); err == nil {
			issuedAt = &parsed
		}
	}
	assigned := 0
	for _, holderName := range holders {
		holder := models.LicenseHolderInput{HolderName: holderName}
		if user, found := refs.holders.find(holderName); found {
			holder.HolderUserID = &user.ID
			holder.HolderName = ""
		} else if unit, found := refs.equipment.find(holderName); found {
			// Имя сервера/устройства: выдача связывается с единицей, а не с «ФИО».
			holder.EquipmentID = &unit.ID
			holder.HolderName = ""
		}
		_, err := s.licenses.Assign(ctx, &models.AssignLicenseDTO{
			LicenseID:  created.ID,
			RealmID:    dto.RealmID,
			Holders:    []models.LicenseHolderInput{holder},
			Seats:      1,
			AssignedAt: issuedAt,
			Actor:      dto.Actor,
		})
		if err != nil {
			notes = append(notes, fmt.Sprintf("не удалось выдать «%s»: %s", holderName, licenseImportErrorMessage(err)))
			continue
		}
		assigned++
	}

	// Счётчик «занято» из файла сверяем с фактически назначенными местами.
	if columns.has(licColUsed) && usedSeats != assigned {
		if len(holders) == 0 && usedSeats > 0 {
			notes = append(notes, fmt.Sprintf("занято мест: %d — не перенесено (держатели не указаны)", usedSeats))
		} else if len(holders) > 0 {
			notes = append(notes, fmt.Sprintf("в файле занято мест: %d, назначено: %d", usedSeats, assigned))
		}
	}

	result.Note = strings.Join(notes, "; ")
	return result
}

func parseLicenseImportInt(text string) (int, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	// Десятичные значения из Excel («25,0») округляем через float.
	cleaned := strings.ReplaceAll(text, " ", "")
	if value, err := strconv.Atoi(cleaned); err == nil {
		if value < 0 {
			return 0, fmt.Errorf("отрицательное количество")
		}
		return value, nil
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(cleaned, ",", "."), 64)
	if err != nil || f < 0 {
		return 0, fmt.Errorf("не число")
	}
	return int(f + 0.5), nil
}

// parseLicenseImportBool разбирает да/нет-ячейку; пустая — nil (значение по умолчанию).
func parseLicenseImportBool(text string) (*bool, error) {
	switch normalizeLicenseImportText(text) {
	case "":
		return nil, nil
	case "да", "yes", "true", "1", "+", "вкл", "включено":
		v := true
		return &v, nil
	case "нет", "no", "false", "0", "-", "выкл", "выключено":
		v := false
		return &v, nil
	default:
		return nil, fmt.Errorf("не удалось разобрать значение «%s» (ожидается да/нет)", strings.TrimSpace(text))
	}
}

// splitLicenseHolders режет ячейку держателей. Основной разделитель — «;»;
// если его в ячейке нет, список мог быть записан через запятую («Иванов И.И.,
// Петров П.П.») — тогда режем по запятой. «|» и перевод строки режут всегда.
// Дополнительно сегмент без разделителей, целиком состоящий из групп
// «Фамилия И.О.»/«Фамилия ИИ» («Кононец В.А. Маркова М.Д. Бабин АВ.»),
// разбивается на людей — в исходных Excel-выгрузках такое встречается.
func splitLicenseHolders(text string) []string {
	separator := func(r rune) bool { return r == ';' || r == '|' || r == '\n' }
	if !strings.Contains(text, ";") {
		separator = func(r rune) bool { return r == ',' || r == '|' || r == '\n' }
	}
	parts := strings.FieldsFunc(text, separator)
	holders := []string{}
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			holders = append(holders, splitRunTogetherHolders(trimmed)...)
		}
	}
	return holders
}

// licenseHolderPersonRun — один человек в склеенной строке: фамилия (кириллица
// или латиница, дефис допустим в обеих частях) и инициалы с точками
// («В.А.») или без («АВ»). Зеркалит фронтовый splitFreeNameIntoPeople —
// тот нужен уже импортированным данным, этот — новым импортам.
var licenseHolderPersonRun = regexp.MustCompile(
	`[А-ЯЁA-Z][а-яёa-z]+(?:-[А-ЯЁA-Z][а-яёa-z]+)*\s+(?:[А-ЯЁA-Z]\.?\s*){1,2}|[А-ЯЁA-Z][а-яёa-z]+(?:-[А-ЯЁA-Z][а-яёa-z]+)*\s+[А-ЯЁA-Z]{1,2}\.?`)

// splitRunTogetherHolders разбивает сегмент на отдельных людей, только если
// сегмент ЦЕЛИКОМ состоит из таких групп (минимум две): иначе возвращает его
// как есть — оборудование, подразделения со скобками и полные ФИО с
// отчеством не должны резаться эвристикой.
func splitRunTogetherHolders(part string) []string {
	matches := licenseHolderPersonRun.FindAllString(part, -1)
	if len(matches) < 2 {
		return []string{part}
	}
	normalize := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	trimmed := make([]string, len(matches))
	for i, m := range matches {
		trimmed[i] = strings.TrimSpace(m)
	}
	if normalize(strings.Join(trimmed, " ")) != normalize(part) {
		return []string{part}
	}
	return trimmed
}

func licenseImportErrorMessage(err error) string {
	var domainErr *models.DomainError
	if errors.As(err, &domainErr) {
		return domainErr.Message()
	}
	return err.Error()
}
