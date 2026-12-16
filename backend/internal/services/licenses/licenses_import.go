package licenses

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// LicenseImportService — импорт лицензий из файла (xlsx или csv).
//
// Импорт только создаёт: заведённые лицензии не трогаются. Ошибка в строке не
// отменяет остальные — отчёт по строкам возвращается с результатом. Лицензии
// и выдачи создаются через обычный сервис лицензий, поэтому действуют все
// его правила (нормализация, лимит мест, ensureshop в общий справочник).
type LicenseImportService struct {
	licenses  Licenses
	sites     repository.Sites
	users     repository.Users
	equipment repository.Equipment
	keys      licenseKeyLister
}

// licenseKeyLister — существующие ключи реалма для дедупа импорта.
type licenseKeyLister interface {
	GetKeys(ctx context.Context, realmID uuid.UUID) ([]string, error)
}

// LicenseImportDeps — зависимости сервиса импорта лицензий.
type LicenseImportDeps struct {
	Licenses Licenses
	Sites    repository.Sites
	Users    repository.Users
	// Equipment — реестр оборудования: имя сервера в списке держателей
	// резолвится в единицу (лицензия на антивирус на сервере и т.п.).
	Equipment repository.Equipment
	// Keys — существующие ключи реалма: повторный импорт того же файла не
	// должен плодить дубликаты с тем же ключом.
	Keys licenseKeyLister
}

// LicenseImport — интерфейс импорта лицензий.
type LicenseImport interface {
	Import(ctx context.Context, dto *models.LicenseImportDTO) (*models.LicenseImportResult, error)
}

var _ LicenseImport = (*LicenseImportService)(nil)

func NewLicenseImportService(deps *LicenseImportDeps) *LicenseImportService {
	return &LicenseImportService{
		licenses:  deps.Licenses,
		sites:     deps.Sites,
		users:     deps.Users,
		equipment: deps.Equipment,
		keys:      deps.Keys,
	}
}

// Import читает файл и создаёт лицензии (и выдачи по списку держателей).
func (s *LicenseImportService) Import(ctx context.Context, dto *models.LicenseImportDTO) (*models.LicenseImportResult, error) {
	table, err := readLicenseImportTable(dto.File, dto.FileName)
	if err != nil {
		return nil, err
	}
	if table.close != nil {
		defer table.close()
	}

	if len(table.rows) > licenseImportMaxRows {
		return nil, fmt.Errorf("%w: в файле %d строк, максимум %d", models.ErrInvalidInput, len(table.rows), licenseImportMaxRows)
	}

	columns, err := mapLicenseImportColumns(table.header)
	if err != nil {
		return nil, err
	}

	refs, err := s.loadRefs(ctx, dto.RealmID)
	if err != nil {
		return nil, err
	}

	result := &models.LicenseImportResult{Rows: []*models.LicenseImportRowResult{}}
	for i, row := range table.rows {
		if isEmptyLicenseImportRow(row) {
			continue
		}
		rowResult := s.importRow(ctx, dto, columns, table, row, i, refs)
		result.Total++
		if rowResult.Status == models.LicenseImportRowCreated {
			result.Created++
		} else {
			result.Failed++
		}
		result.Rows = append(result.Rows, rowResult)
	}
	return result, nil
}

// licenseImportRefs — справочники реалма, разрешённые один раз на весь файл.
type licenseImportRefs struct {
	sites      map[string]*models.Site
	categories map[string]*models.LicenseCategory
	holders    *licenseHolderIndex
	equipment  *licenseEquipmentIndex
	// keys — существующие ключи (обрезанные) + созданные в ходе этого импорта.
	keys map[string]bool
}

func (s *LicenseImportService) loadRefs(ctx context.Context, realmID uuid.UUID) (*licenseImportRefs, error) {
	refs := &licenseImportRefs{
		sites:      map[string]*models.Site{},
		categories: map[string]*models.LicenseCategory{},
		holders:    newLicenseHolderIndex(),
		equipment:  newLicenseEquipmentIndex(),
		keys:       map[string]bool{},
	}

	categories, err := s.licenses.GetCategories(ctx, realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get license categories. error: %w", err)
	}
	for _, item := range categories {
		key := normalizeLicenseImportText(item.Name)
		if key != "" {
			if _, exists := refs.categories[key]; !exists {
				refs.categories[key] = item
			}
		}
	}

	if s.keys != nil {
		existing, err := s.keys.GetKeys(ctx, realmID)
		if err != nil {
			return nil, fmt.Errorf("failed to get license keys. error: %w", err)
		}
		for _, key := range existing {
			if trimmed := strings.TrimSpace(key); trimmed != "" {
				refs.keys[trimmed] = true
			}
		}
	}

	sites, err := s.sites.Get(ctx, &models.GetSitesDTO{IncludeHidden: true})
	if err != nil {
		return nil, fmt.Errorf("failed to get sites. error: %w", err)
	}
	for _, item := range sites {
		key := normalizeLicenseImportText(item.Name)
		if key == "" {
			continue
		}
		if _, exists := refs.sites[key]; !exists {
			refs.sites[key] = item
		}
	}

	users, err := s.users.GetAll(ctx, &realmID)
	if err != nil {
		return nil, fmt.Errorf("failed to get users. error: %w", err)
	}
	for _, item := range users {
		refs.holders.add(item)
	}

	// Оборудование реалма — для имён серверов/устройств в списке держателей:
	// лицензия на сервере должна связаться с единицей, а не стать «ФИО».
	if s.equipment != nil {
		units, _, err := s.equipment.Get(ctx, &models.EquipmentFilter{RealmID: realmID, IncludeWrittenOff: true})
		if err != nil {
			return nil, fmt.Errorf("failed to get equipment. error: %w", err)
		}
		for _, item := range units {
			refs.equipment.add(item)
		}
	}

	return refs, nil
}

// licenseEquipmentIndex — поиск единицы по названию, инвентарному и
// серийному номерам (ключи нормализованы, как у пользователей).
type licenseEquipmentIndex struct {
	byKey map[string]*models.Equipment
}

func newLicenseEquipmentIndex() *licenseEquipmentIndex {
	return &licenseEquipmentIndex{byKey: map[string]*models.Equipment{}}
}

func (i *licenseEquipmentIndex) add(unit *models.Equipment) {
	if unit.Status == models.EquipmentStatusWrittenOff {
		return
	}
	keys := []string{
		normalizeLicenseImportText(unit.Name),
		normalizeLicenseImportText(stringValue(unit.InventoryNumber)),
		normalizeLicenseImportText(stringValue(unit.SerialNumber)),
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		if _, exists := i.byKey[key]; !exists {
			i.byKey[key] = unit
		}
	}
}

func (i *licenseEquipmentIndex) find(name string) (*models.Equipment, bool) {
	normalized := normalizeLicenseImportText(name)
	if unit, ok := i.byKey[normalized]; ok {
		return unit, true
	}
	// Составной сегмент выгрузки («Ноутбук ASUS … (инвентарный) (s/n …)»): ищем
	// токены, точно совпадающие с ключами единиц (инвентарный/серийный — обычно
	// один токен с дефисами). Побеждает только единственная единица; токены
	// разных единиц — неоднозначность, как у ФИО, и сегмент уходит в свободное имя.
	var found *models.Equipment
	for _, token := range strings.Fields(normalized) {
		unit, ok := i.byKey[token]
		if !ok {
			continue
		}
		if found != nil && found.ID != unit.ID {
			return nil, false
		}
		found = unit
	}
	return found, found != nil
}

func stringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// licenseHolderIndex — поиск держателя среди пользователей реалма по ФИО,
// логину или почте (как в импорте оборудования: неоднозначность = свободное ФИО),
// а также по инициалам «Фамилия И.И.» — так людей часто пишут в выгрузках.
type licenseHolderIndex struct {
	byKey map[string][]*models.UserData
	users []*models.UserData
}

func newLicenseHolderIndex() *licenseHolderIndex {
	return &licenseHolderIndex{byKey: map[string][]*models.UserData{}}
}

func (i *licenseHolderIndex) add(user *models.UserData) {
	i.users = append(i.users, user)
	for _, key := range licenseHolderKeys(user) {
		if key == "" {
			continue
		}
		i.byKey[key] = append(i.byKey[key], user)
	}
}

func (i *licenseHolderIndex) find(name string) (*models.UserData, bool) {
	if user, ok := pickUniqueHolder(i.byKey[normalizeLicenseImportText(name)]); ok {
		return user, true
	}
	if user, ok := i.findBySurnameFirst(name); ok {
		return user, true
	}
	return i.findByInitials(name)
}

// findBySurnameFirst ищет по первым двум длинным токенам («Фамилия Имя …»
// или «Имя Фамилия …»): в ручных списках рядом с отчеством или инициалами
// пишут и полные ФИО — отчество в UserData не хранится, поэтому хвост
// (третий токен) игнорируется, а пара «фамилия+имя» уникальна сама по себе.
func (i *licenseHolderIndex) findBySurnameFirst(name string) (*models.UserData, bool) {
	tokens := strings.Fields(normalizeLicenseImportText(name))
	if len(tokens) < 2 {
		return nil, false
	}
	long := func(token string) bool { return utf8.RuneCountInString(token) > 1 && !strings.Contains(token, ".") }
	if !long(tokens[0]) || !long(tokens[1]) {
		return nil, false
	}
	candidates := []*models.UserData{}
	for _, user := range i.users {
		last := normalizeLicenseImportText(user.LastName)
		first := normalizeLicenseImportText(user.FirstName)
		if (last == tokens[0] && first == tokens[1]) || (last == tokens[1] && first == tokens[0]) {
			candidates = append(candidates, user)
		}
	}
	return pickUniqueHolder(candidates)
}

// findByInitials ищет по формату «Фамилия И.И.» (и обратному «И.И. Фамилия»):
// фамилия — единственный токен длиннее одной буквы, остальные — инициалы.
// В UserData нет отчества, поэтому сверяемся только по фамилии и первой
// букве имени; неоднозначность снова трактуется как «не нашли».
func (i *licenseHolderIndex) findByInitials(name string) (*models.UserData, bool) {
	surname, initials := parseLicenseInitials(name)
	if surname == "" || len(initials) == 0 {
		return nil, false
	}
	candidates := []*models.UserData{}
	for _, user := range i.users {
		if normalizeLicenseImportText(user.LastName) != surname {
			continue
		}
		first := normalizeLicenseImportText(user.FirstName)
		if first == "" {
			continue
		}
		if string([]rune(first)[0]) != initials[0] {
			continue
		}
		candidates = append(candidates, user)
	}
	return pickUniqueHolder(candidates)
}

// parseLicenseInitials разбирает «Фамилия И.И.»/«И.И. Фамилия»/«Иванов ИИ»
// (инициалы без точек — токен из двух букв) на фамилию и буквы инициалов.
// Токен с точками («и.и.») даёт каждый свой инициал.
func parseLicenseInitials(name string) (string, []string) {
	surname := ""
	initials := []string{}
	for _, raw := range strings.Fields(normalizeLicenseImportText(name)) {
		compact := strings.ReplaceAll(raw, ".", "")
		switch {
		case strings.Contains(raw, "."):
			for _, r := range compact {
				initials = append(initials, string(r))
			}
		case len([]rune(compact)) == 1:
			initials = append(initials, compact)
		case len([]rune(compact)) == 2:
			// Компактные инициалы без точек («Иванов ИИ»): две буквы — два
			// инициала. Фамилий из двух букв в наших данных не бывает.
			for _, r := range compact {
				initials = append(initials, string(r))
			}
		case surname == "":
			surname = compact
		default:
			// Второе длинное слово — фамилия не одна: формат не «Инициалы»,
			// отдаём пусто, и поиск по прямым ключам уже не помог.
			return "", nil
		}
	}
	return surname, initials
}

func pickUniqueHolder(candidates []*models.UserData) (*models.UserData, bool) {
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

func licenseHolderKeys(user *models.UserData) []string {
	first := strings.TrimSpace(user.FirstName)
	last := strings.TrimSpace(user.LastName)
	return []string{
		normalizeLicenseImportText(user.Username),
		normalizeLicenseImportText(last + " " + first),
		normalizeLicenseImportText(first + " " + last),
		normalizeLicenseImportText(user.Email),
	}
}
