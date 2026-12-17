package licenses

import (
	"context"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// fakeTxManager выполняет функцию без транзакции, но откатывает состояние
// фейк-репозитория при ошибке — как настоящая транзакция.
type fakeTxManager struct{ repo *fakeLicenseRepo }

func (f *fakeTxManager) WithinTransaction(_ context.Context, fn func(tx repository.Tx) error) error {
	restore := f.repo.snapshot()
	if err := fn(nil); err != nil {
		restore()
		return err
	}
	return nil
}

type fakeLicenseRepo struct {
	licenses       map[uuid.UUID]*models.License
	categories     map[uuid.UUID]*models.LicenseCategory
	assignments    map[uuid.UUID]*models.LicenseAssignment
	settings       map[uuid.UUID]*models.LicenseTaskSettings
	renewals       []*models.LicenseRenewalTask
	keyHistory     []*models.LicenseKeyHistory
	ticketStatuses map[uuid.UUID]string
	expiring       []*models.LicenseExpiring
}

func newFakeLicenseRepo() *fakeLicenseRepo {
	return &fakeLicenseRepo{
		licenses:       map[uuid.UUID]*models.License{},
		categories:     map[uuid.UUID]*models.LicenseCategory{},
		assignments:    map[uuid.UUID]*models.LicenseAssignment{},
		settings:       map[uuid.UUID]*models.LicenseTaskSettings{},
		ticketStatuses: map[uuid.UUID]string{},
	}
}

func (f *fakeLicenseRepo) snapshot() func() {
	licenses := make(map[uuid.UUID]*models.License, len(f.licenses))
	for k, v := range f.licenses {
		cp := *v
		licenses[k] = &cp
	}
	assignments := make(map[uuid.UUID]*models.LicenseAssignment, len(f.assignments))
	for k, v := range f.assignments {
		cp := *v
		assignments[k] = &cp
	}
	settings := make(map[uuid.UUID]*models.LicenseTaskSettings, len(f.settings))
	for k, v := range f.settings {
		cp := *v
		settings[k] = &cp
	}
	renewals := make([]*models.LicenseRenewalTask, len(f.renewals))
	for i, v := range f.renewals {
		cp := *v
		renewals[i] = &cp
	}
	statuses := make(map[uuid.UUID]string, len(f.ticketStatuses))
	for k, v := range f.ticketStatuses {
		statuses[k] = v
	}
	history := make([]*models.LicenseKeyHistory, len(f.keyHistory))
	for i, v := range f.keyHistory {
		cp := *v
		history[i] = &cp
	}
	categories := make(map[uuid.UUID]*models.LicenseCategory, len(f.categories))
	for k, v := range f.categories {
		cp := *v
		categories[k] = &cp
	}
	return func() {
		f.licenses, f.assignments, f.settings, f.renewals, f.ticketStatuses, f.keyHistory, f.categories = licenses, assignments, settings, renewals, statuses, history, categories
	}
}

func (f *fakeLicenseRepo) usedSeats(licenseID uuid.UUID) int {
	total := 0
	for _, a := range f.assignments {
		if a.LicenseID == licenseID && a.ReturnedAt == nil {
			total += a.Seats
		}
	}
	return total
}

func (f *fakeLicenseRepo) withUsed(l *models.License) *models.License {
	cp := *l
	cp.UsedSeats = f.usedSeats(l.ID)
	if l.CategoryID != nil {
		if cat, ok := f.categories[*l.CategoryID]; ok {
			cp.CategoryName = cat.Name
		}
	}
	return &cp
}

func (f *fakeLicenseRepo) GetCategories(_ context.Context, realmID uuid.UUID) ([]*models.LicenseCategory, error) {
	data := []*models.LicenseCategory{}
	for _, c := range f.categories {
		if c.RealmID == realmID {
			cp := *c
			data = append(data, &cp)
		}
	}
	return data, nil
}

func (f *fakeLicenseRepo) GetCategoryAccessScope(_ context.Context, _ uuid.UUID, _ uuid.UUID) ([]uuid.UUID, error) {
	return []uuid.UUID{}, nil
}
func (f *fakeLicenseRepo) CanAccessLicenseCategory(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ uuid.UUID, _ bool) (bool, error) {
	return true, nil
}
func (f *fakeLicenseRepo) ListCategoryAccess(_ context.Context, _ uuid.UUID) ([]*models.LicenseCategoryAccess, error) {
	return []*models.LicenseCategoryAccess{}, nil
}
func (f *fakeLicenseRepo) UpsertCategoryAccess(_ context.Context, dto *models.LicenseCategoryAccessDTO) (*models.LicenseCategoryAccess, error) {
	return &models.LicenseCategoryAccess{ID: uuid.New(), RealmID: dto.RealmID, CategoryID: dto.CategoryID, SubjectType: dto.SubjectType, SubjectID: dto.SubjectID, CanRead: dto.CanRead, CanWrite: dto.CanWrite}, nil
}
func (f *fakeLicenseRepo) DeleteCategoryAccess(_ context.Context, _ uuid.UUID) error { return nil }
func (f *fakeLicenseRepo) DeleteCategoryAccessBySubject(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ uuid.UUID, _ string) error {
	return nil
}

func (f *fakeLicenseRepo) GetCategoryByID(_ context.Context, realmID, id uuid.UUID) (*models.LicenseCategory, error) {
	c, ok := f.categories[id]
	if !ok || c.RealmID != realmID {
		return nil, models.ErrNotFound
	}
	cp := *c
	return &cp, nil
}

func (f *fakeLicenseRepo) CreateCategory(_ context.Context, dto *models.LicenseCategoryDTO) (*models.LicenseCategory, error) {
	c := &models.LicenseCategory{ID: uuid.New(), RealmID: dto.RealmID, Name: strings.TrimSpace(dto.Name), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	f.categories[c.ID] = c
	cp := *c
	return &cp, nil
}

func (f *fakeLicenseRepo) UpdateCategory(_ context.Context, dto *models.LicenseCategoryDTO) (*models.LicenseCategory, error) {
	c, ok := f.categories[*dto.ID]
	if !ok || c.RealmID != dto.RealmID {
		return nil, models.ErrNotFound
	}
	c.Name = strings.TrimSpace(dto.Name)
	cp := *c
	return &cp, nil
}

func (f *fakeLicenseRepo) DeleteCategory(_ context.Context, realmID, id uuid.UUID) error {
	c, ok := f.categories[id]
	if !ok || c.RealmID != realmID {
		return models.ErrNotFound
	}
	delete(f.categories, id)
	for _, l := range f.licenses {
		if l.CategoryID != nil && *l.CategoryID == id {
			l.CategoryID = nil
			l.CategoryName = ""
		}
	}
	return nil
}

func (f *fakeLicenseRepo) Get(_ context.Context, filter *models.LicenseFilter) ([]*models.License, int, error) {
	data := []*models.License{}
	for _, l := range f.licenses {
		if l.RealmID == filter.RealmID {
			data = append(data, f.withUsed(l))
		}
	}
	return data, len(data), nil
}

func (f *fakeLicenseRepo) GetByID(_ context.Context, req *models.GetLicenseByIdDTO) (*models.License, error) {
	l, ok := f.licenses[req.ID]
	if !ok || l.RealmID != req.RealmID {
		return nil, models.ErrNotFound
	}
	return f.withUsed(l), nil
}

func (f *fakeLicenseRepo) Create(_ context.Context, _ repository.Tx, dto *models.LicenseDTO) (*models.License, error) {
	id := uuid.New()
	enabled := true
	if dto.RenewalTaskEnabled != nil {
		enabled = *dto.RenewalTaskEnabled
	}
	l := &models.License{
		ID: id, RealmID: dto.RealmID, Name: dto.Name, Vendor: dto.Vendor,
		ExternalID: dto.ExternalID, Version: dto.Version, Edition: dto.Edition,
		Login: dto.Login, Password: dto.Password, LicenseKey: dto.LicenseKey, CardKey: dto.CardKey,
		TotalSeats: dto.TotalSeats, PurchaseDate: dto.PurchaseDate, ActivationDate: dto.ActivationDate, TermMonths: dto.TermMonths, ExpiresAt: dto.ExpiresAt,
		AutoRenew: dto.AutoRenew, Shop: dto.Shop, OrderNumber: dto.OrderNumber,
		SiteID: dto.SiteID, CategoryID: dto.CategoryID, RenewalTaskEnabled: enabled, Notes: dto.Notes, CreatedBy: dto.CreatedBy,
	}
	f.licenses[id] = l
	return f.withUsed(l), nil
}

func (f *fakeLicenseRepo) Update(_ context.Context, _ repository.Tx, dto *models.LicenseDTO) (*models.License, error) {
	l, ok := f.licenses[*dto.ID]
	if !ok || l.RealmID != dto.RealmID {
		return nil, models.ErrNotFound
	}
	enabled := l.RenewalTaskEnabled
	if dto.RenewalTaskEnabled != nil {
		enabled = *dto.RenewalTaskEnabled
	}
	l.Name, l.Vendor, l.LicenseKey, l.CardKey, l.TotalSeats = dto.Name, dto.Vendor, dto.LicenseKey, dto.CardKey, dto.TotalSeats
	l.ExternalID, l.Version, l.Edition, l.Login, l.Password = dto.ExternalID, dto.Version, dto.Edition, dto.Login, dto.Password
	l.PurchaseDate, l.ActivationDate, l.TermMonths, l.ExpiresAt, l.AutoRenew = dto.PurchaseDate, dto.ActivationDate, dto.TermMonths, dto.ExpiresAt, dto.AutoRenew
	l.Shop, l.OrderNumber, l.SiteID, l.RenewalTaskEnabled, l.Notes = dto.Shop, dto.OrderNumber, dto.SiteID, enabled, dto.Notes
	l.CategoryID = dto.CategoryID
	return f.withUsed(l), nil
}

func (f *fakeLicenseRepo) Delete(_ context.Context, dto *models.DelLicenseDTO) error {
	delete(f.licenses, dto.ID)
	return nil
}

func (f *fakeLicenseRepo) GetStats(context.Context, *models.LicenseFilter) (*models.LicenseStats, error) {
	return &models.LicenseStats{Total: len(f.licenses)}, nil
}

func (f *fakeLicenseRepo) GetHolders(_ context.Context, _ *models.LicenseFilter) (*models.LicenseHolders, error) {
	users := []*models.LicenseHolderUser{}
	equipments := []*models.LicenseHolderEquipment{}
	seenUsers := map[uuid.UUID]bool{}
	seenEquipments := map[uuid.UUID]bool{}
	for _, a := range f.assignments {
		if a.ReturnedAt != nil {
			continue
		}
		if a.HolderUserID != nil && !seenUsers[*a.HolderUserID] {
			seenUsers[*a.HolderUserID] = true
			users = append(users, &models.LicenseHolderUser{ID: *a.HolderUserID})
		}
		if a.EquipmentID != nil && !seenEquipments[*a.EquipmentID] {
			seenEquipments[*a.EquipmentID] = true
			equipments = append(equipments, &models.LicenseHolderEquipment{ID: *a.EquipmentID})
		}
	}
	return &models.LicenseHolders{Users: users, Equipments: equipments}, nil
}

func (f *fakeLicenseRepo) Assign(_ context.Context, _ repository.Tx, dto *models.AssignLicenseDTO) (*models.LicenseAssignment, error) {
	l, ok := f.licenses[dto.LicenseID]
	if !ok {
		return nil, models.ErrNotFound
	}
	if l.TotalSeats > 0 && f.usedSeats(l.ID)+dto.Seats > l.TotalSeats {
		return nil, models.ErrLicenseSeatsExceeded
	}
	at := time.Now().UTC()
	if dto.AssignedAt != nil {
		at = *dto.AssignedAt
	}
	var by *uuid.UUID
	if dto.Actor != nil {
		by = &dto.Actor.ID
	}
	a := &models.LicenseAssignment{
		ID: uuid.New(), RealmID: dto.RealmID, LicenseID: dto.LicenseID,
		HolderUserID: dto.HolderUserID, HolderName: dto.HolderName, EquipmentID: dto.EquipmentID,
		SiteID: dto.SiteID, Seats: dto.Seats, AssignedAt: at, AssignedBy: by, Comment: dto.Comment,
	}
	f.assignments[a.ID] = a
	cp := *a
	return &cp, nil
}

func (f *fakeLicenseRepo) LinkHolder(_ context.Context, _ repository.Tx, realmID, assignmentID uuid.UUID, holderUserID, equipmentID *uuid.UUID) error {
	a, ok := f.assignments[assignmentID]
	if !ok || a.RealmID != realmID || a.ReturnedAt != nil {
		return models.ErrNotFound
	}
	if holderUserID != nil {
		a.HolderUserID = holderUserID
	}
	if equipmentID != nil {
		a.EquipmentID = equipmentID
	}
	a.HolderName = ""
	return nil
}

func (f *fakeLicenseRepo) SplitAssignment(_ context.Context, _ repository.Tx, realmID, licenseID, assignmentID uuid.UUID, actorID *uuid.UUID, parts []models.LicenseHolderInput) ([]*models.LicenseAssignment, error) {
	orig, ok := f.assignments[assignmentID]
	if !ok || orig.RealmID != realmID || orig.LicenseID != licenseID {
		return nil, models.ErrNotFound
	}
	if orig.ReturnedAt != nil {
		return nil, models.ErrLicenseAssignmentClosed
	}
	lic := f.licenses[licenseID]
	if lic.TotalSeats > 0 && f.usedSeats(licenseID)-orig.Seats+len(parts) > lic.TotalSeats {
		return nil, models.ErrLicenseSeatsExceeded
	}
	delete(f.assignments, assignmentID)
	created := []*models.LicenseAssignment{}
	for _, part := range parts {
		a := &models.LicenseAssignment{
			ID: uuid.New(), RealmID: realmID, LicenseID: licenseID,
			HolderUserID: part.HolderUserID, HolderName: part.HolderName, EquipmentID: part.EquipmentID,
			SiteID: orig.SiteID, Seats: 1, AssignedAt: orig.AssignedAt, AssignedBy: actorID, Comment: orig.Comment,
		}
		f.assignments[a.ID] = a
		cp := *a
		created = append(created, &cp)
	}
	return created, nil
}

func (f *fakeLicenseRepo) ReturnAssignment(_ context.Context, _ repository.Tx, dto *models.ReturnLicenseDTO) error {
	a, ok := f.assignments[dto.AssignmentID]
	if !ok || a.RealmID != dto.RealmID {
		return models.ErrNotFound
	}
	if a.ReturnedAt != nil {
		return models.ErrLicenseAssignmentClosed
	}
	at := time.Now().UTC()
	if dto.ReturnedAt != nil {
		at = *dto.ReturnedAt
	}
	a.ReturnedAt = &at
	return nil
}

func (f *fakeLicenseRepo) GetAssignments(_ context.Context, realmID, licenseID uuid.UUID) ([]*models.LicenseAssignment, error) {
	data := []*models.LicenseAssignment{}
	for _, a := range f.assignments {
		if a.LicenseID == licenseID && a.RealmID == realmID {
			cp := *a
			data = append(data, &cp)
		}
	}
	return data, nil
}

func (f *fakeLicenseRepo) GetAssignmentLicenseID(_ context.Context, realmID, assignmentID uuid.UUID) (uuid.UUID, error) {
	a, ok := f.assignments[assignmentID]
	if !ok || a.RealmID != realmID {
		return uuid.Nil, models.ErrNotFound
	}
	return a.LicenseID, nil
}

func (f *fakeLicenseRepo) GetAssignmentByID(_ context.Context, realmID, assignmentID uuid.UUID) (*models.LicenseAssignment, error) {
	a, ok := f.assignments[assignmentID]
	if !ok || a.RealmID != realmID {
		return nil, models.ErrNotFound
	}
	cp := *a
	return &cp, nil
}

func (f *fakeLicenseRepo) TransferAssignment(_ context.Context, _ repository.Tx, dto *models.TransferLicenseDTO) (*models.LicenseAssignment, error) {
	old, ok := f.assignments[dto.AssignmentID]
	if !ok || old.RealmID != dto.RealmID {
		return nil, models.ErrNotFound
	}
	if old.ReturnedAt != nil {
		return nil, models.ErrLicenseAssignmentClosed
	}
	license := f.licenses[old.LicenseID]
	newSeats := dto.Seats
	if newSeats <= 0 {
		newSeats = old.Seats
	}
	if license != nil && license.TotalSeats > 0 && f.usedSeats(license.ID)-old.Seats+newSeats > license.TotalSeats {
		return nil, models.ErrLicenseSeatsExceeded
	}
	at := time.Now().UTC()
	if dto.TransferredAt != nil {
		at = *dto.TransferredAt
	}
	old.ReturnedAt = &at
	siteID := dto.SiteID
	if siteID == nil {
		siteID = old.SiteID
	}
	var by *uuid.UUID
	if dto.Actor != nil {
		by = &dto.Actor.ID
	}
	label := old.HolderFullName
	if label == "" {
		label = old.HolderName
	}
	if label == "" {
		label = old.EquipmentName
	}
	a := &models.LicenseAssignment{
		ID: uuid.New(), RealmID: dto.RealmID, LicenseID: old.LicenseID,
		HolderUserID: dto.HolderUserID, HolderName: dto.HolderName, EquipmentID: dto.EquipmentID,
		SiteID: siteID, Seats: newSeats, AssignedAt: at, AssignedBy: by, Comment: dto.Comment,
		TransferredFromID: &old.ID, TransferredFromHolderName: label,
	}
	f.assignments[a.ID] = a
	cp := *a
	return &cp, nil
}

func (f *fakeLicenseRepo) CreateKeyHistory(_ context.Context, _ repository.Tx, h *models.LicenseKeyHistory) error {
	if h.ID == uuid.Nil {
		h.ID = uuid.New()
	}
	cp := *h
	f.keyHistory = append(f.keyHistory, &cp)
	return nil
}

func (f *fakeLicenseRepo) GetKeyHistory(_ context.Context, realmID, licenseID uuid.UUID) ([]*models.LicenseKeyHistory, error) {
	data := []*models.LicenseKeyHistory{}
	for _, h := range f.keyHistory {
		if h.LicenseID == licenseID && h.RealmID == realmID {
			cp := *h
			data = append(data, &cp)
		}
	}
	return data, nil
}

func (f *fakeLicenseRepo) GetKeys(_ context.Context, realmID uuid.UUID) ([]string, error) {
	seen := map[string]bool{}
	keys := []string{}
	for _, l := range f.licenses {
		key := strings.TrimSpace(l.LicenseKey)
		if l.RealmID == realmID && key != "" && !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	return keys, nil
}

func (f *fakeLicenseRepo) GetVendors(_ context.Context, realmID uuid.UUID) ([]string, error) {
	seen := map[string]bool{}
	data := []string{}
	for _, l := range f.licenses {
		if l.RealmID == realmID && l.Vendor != "" && !seen[l.Vendor] {
			seen[l.Vendor] = true
			data = append(data, l.Vendor)
		}
	}
	return data, nil
}

func (f *fakeLicenseRepo) GetVersions(_ context.Context, realmID uuid.UUID) ([]string, error) {
	seen := map[string]bool{}
	data := []string{}
	for _, l := range f.licenses {
		if l.RealmID == realmID && l.Version != "" && !seen[l.Version] {
			seen[l.Version] = true
			data = append(data, l.Version)
		}
	}
	return data, nil
}

func (f *fakeLicenseRepo) GetShops(_ context.Context, realmID uuid.UUID) ([]string, error) {
	seen := map[string]bool{}
	data := []string{}
	for _, l := range f.licenses {
		if l.RealmID == realmID && l.Shop != "" && !seen[l.Shop] {
			seen[l.Shop] = true
			data = append(data, l.Shop)
		}
	}
	return data, nil
}

func (f *fakeLicenseRepo) GetTaskSettings(_ context.Context, realmID uuid.UUID) (*models.LicenseTaskSettings, error) {
	s, ok := f.settings[realmID]
	if !ok {
		return nil, nil
	}
	cp := *s
	return &cp, nil
}

func (f *fakeLicenseRepo) UpsertTaskSettings(_ context.Context, _ repository.Tx, settings *models.LicenseTaskSettings) error {
	cp := *settings
	cp.Configured = true
	f.settings[settings.RealmID] = &cp
	return nil
}

func (f *fakeLicenseRepo) GetExpiringLicenses(context.Context) ([]*models.LicenseExpiring, error) {
	return f.expiring, nil
}

func (f *fakeLicenseRepo) HasAutoRenewalTask(_ context.Context, licenseID uuid.UUID, expiresAt string) (bool, error) {
	for _, t := range f.renewals {
		if t.LicenseID == licenseID && t.Source == models.LicenseRenewalAuto && t.ExpiresAt == expiresAt {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeLicenseRepo) HasOpenRenewalTask(_ context.Context, licenseID uuid.UUID) (bool, error) {
	for _, t := range f.renewals {
		if t.LicenseID != licenseID || t.TicketID == nil {
			continue
		}
		status := f.ticketStatuses[*t.TicketID]
		if status == "" {
			status = "open"
		}
		if status != "closed" && status != "cancelled" {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeLicenseRepo) CreateRenewalTask(_ context.Context, _ repository.Tx, task *models.LicenseRenewalTask) (bool, error) {
	if task.ID == uuid.Nil {
		task.ID = uuid.New()
	}
	if task.Source == models.LicenseRenewalAuto {
		for _, t := range f.renewals {
			if t.LicenseID == task.LicenseID && t.Source == models.LicenseRenewalAuto && t.ExpiresAt == task.ExpiresAt {
				return false, nil
			}
		}
	}
	cp := *task
	f.renewals = append(f.renewals, &cp)
	return true, nil
}

func (f *fakeLicenseRepo) SetRenewalTaskTicket(_ context.Context, _ repository.Tx, id, ticketID uuid.UUID) error {
	for _, t := range f.renewals {
		if t.ID == id {
			t.TicketID = &ticketID
		}
	}
	if f.ticketStatuses[ticketID] == "" {
		f.ticketStatuses[ticketID] = "open"
	}
	return nil
}

func (f *fakeLicenseRepo) DeleteRenewalTask(_ context.Context, _ repository.Tx, id uuid.UUID) error {
	out := f.renewals[:0]
	for _, t := range f.renewals {
		if t.ID != id {
			out = append(out, t)
		}
	}
	f.renewals = out
	return nil
}

func (f *fakeLicenseRepo) GetRenewalTasks(_ context.Context, realmID, licenseID uuid.UUID) ([]*models.LicenseRenewalTask, error) {
	data := []*models.LicenseRenewalTask{}
	for _, t := range f.renewals {
		if t.LicenseID == licenseID && t.RealmID == realmID {
			cp := *t
			if cp.TicketID != nil {
				cp.TicketStatus = f.ticketStatuses[*cp.TicketID]
			}
			data = append(data, &cp)
		}
	}
	return data, nil
}

// ===== Остальные фейки зависимостей =====

type fakeTicketCreator struct {
	created []*models.TicketDTO
	err     error
}

func (f *fakeTicketCreator) Create(_ context.Context, dto *models.TicketDTO) error {
	if f.err != nil {
		return f.err
	}
	id := uuid.New()
	dto.ID = &id
	cp := *dto
	f.created = append(f.created, &cp)
	return nil
}

type fakeCategories struct {
	byID map[uuid.UUID]*models.Category
}

func (f *fakeCategories) GetByID(_ context.Context, req *models.GetCategoryByIdDTO) (*models.Category, error) {
	c, ok := f.byID[req.ID]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *c
	return &cp, nil
}

type fakeUsers struct{ ids map[uuid.UUID]bool }

func (f *fakeUsers) GetByID(_ context.Context, id uuid.UUID) (*models.UserData, error) {
	if f.ids != nil && !f.ids[id] {
		return nil, models.ErrNotFound
	}
	return &models.UserData{ID: id, Username: "user"}, nil
}

type fakeEquipment struct{ ids map[uuid.UUID]bool }

func (f *fakeEquipment) GetByID(_ context.Context, req *models.GetEquipmentByIdDTO) (*models.Equipment, error) {
	if f.ids != nil && !f.ids[req.ID] {
		return nil, models.ErrNotFound
	}
	return &models.Equipment{ID: req.ID, RealmID: req.RealmID, Name: "unit"}, nil
}

type fakeSupervisor struct{ ok bool }

func (f *fakeSupervisor) IsRealmSupervisor(context.Context, uuid.UUID, string) (bool, error) {
	return f.ok, nil
}

type fakePolicies struct{ write bool }

func (f *fakePolicies) Enforce(_, _, _, _ string) (bool, error) { return f.write, nil }

type fakeLogs struct{ entries []*models.ActivityLogDTO }

func (f *fakeLogs) Create(_ context.Context, _ repository.Tx, dto []*models.ActivityLogDTO) error {
	f.entries = append(f.entries, dto...)
	return nil
}
