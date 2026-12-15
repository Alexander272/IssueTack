package search

import (
	"context"
	"strings"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakePolicies struct {
	allowed map[string]bool
	calls   []string
}

func (f *fakePolicies) Enforce(sub, dom, obj, act string) (bool, error) {
	f.calls = append(f.calls, obj)
	return f.allowed[obj], nil
}

type fakeTickets struct {
	filter *models.TicketFilter
	items  []*models.Ticket
}

func (f *fakeTickets) Get(_ context.Context, req *models.TicketFilter) ([]*models.Ticket, int, error) {
	f.filter = req
	return f.items, len(f.items), nil
}

type fakeEquipment struct {
	filter *models.EquipmentFilter
	items  []*models.Equipment
}

func (f *fakeEquipment) Get(_ context.Context, req *models.EquipmentFilter) ([]*models.Equipment, int, error) {
	f.filter = req
	return f.items, len(f.items), nil
}

type fakeLicenses struct {
	filter *models.LicenseFilter
	items  []*models.License
}

func (f *fakeLicenses) Get(_ context.Context, _ uuid.UUID, filter *models.LicenseFilter) ([]*models.License, int, error) {
	f.filter = filter
	return f.items, len(f.items), nil
}

type fakeUsers struct {
	items []*models.UserData
}

func (f *fakeUsers) GetAll(context.Context, *uuid.UUID) ([]*models.UserData, error) {
	return f.items, nil
}

func newTestService(policies *fakePolicies, tickets *fakeTickets, equipment *fakeEquipment, users *fakeUsers) *Service {
	return NewSearchService(&Deps{
		Tickets:   tickets,
		Equipment: equipment,
		Users:     users,
		Policies:  policies,
	})
}

func TestService_Search_ShortQueryEmpty(t *testing.T) {
	policies := &fakePolicies{allowed: map[string]bool{}}
	svc := newTestService(policies, &fakeTickets{}, &fakeEquipment{}, &fakeUsers{})

	res, err := svc.Search(context.Background(), uuid.New(), uuid.New(), "а")
	require.NoError(t, err)
	assert.Empty(t, res.Tickets)
	assert.Empty(t, res.Equipment)
	assert.Empty(t, res.People)
	assert.Empty(t, policies.calls, "короткий запрос не должен ходить в политики и реестры")
}

func TestService_Search_GroupsGatedByPolicies(t *testing.T) {
	actorID := uuid.New()
	realmID := uuid.New()
	number := 42
	policies := &fakePolicies{allowed: map[string]bool{
		string(access.ResourceTicket):    true,
		string(access.ResourceEquipment): false,
		string(access.ResourceUser):      true,
	}}
	tickets := &fakeTickets{items: []*models.Ticket{
		{ID: uuid.New(), TicketNumber: &number, Title: "Не работает принтер", Status: models.StatusOpen},
	}}
	equipment := &fakeEquipment{items: []*models.Equipment{{ID: uuid.New(), Name: "Принтер"}}}
	users := &fakeUsers{items: []*models.UserData{
		{ID: uuid.New(), LastName: "Иванов", FirstName: "Иван", Username: "iivanov", Email: "iivanov@corp.local", IsActive: true},
		{ID: uuid.New(), LastName: "Иванова", FirstName: "Анна", Username: "aivanova", IsActive: false},
		{ID: uuid.New(), LastName: "Петров", FirstName: "Пётр", Username: "ppetrov", IsActive: true},
	}}
	svc := newTestService(policies, tickets, equipment, users)

	// Запрос «ива» — подстрока ФИО для людей; фейки тикетов/оборудования
	// запрос не фильтруют и отдают заготовленное.
	res, err := svc.Search(context.Background(), actorID, realmID, "ива")
	require.NoError(t, err)

	// Тикеты: readable-скоуп и лимит на месте, страница не ограничена архивом.
	require.NotNil(t, tickets.filter)
	require.NotNil(t, tickets.filter.Mode)
	assert.Equal(t, "readable", *tickets.filter.Mode)
	assert.Equal(t, searchLimit, tickets.filter.Limit)
	assert.True(t, tickets.filter.AllStatuses)
	require.NotNil(t, tickets.filter.Archived)
	assert.False(t, *tickets.filter.Archived)
	require.Len(t, res.Tickets, 1)
	assert.Equal(t, "Не работает принтер", res.Tickets[0].Title)

	// Оборудование закрыто политикой — раздел пуст, поиск не вызывался.
	assert.Empty(t, res.Equipment)
	assert.Nil(t, equipment.filter)

	// Люди: подстрока по ФИО/логину, неактивные пропущены.
	require.Len(t, res.People, 1)
	assert.Equal(t, "Иванов Иван (iivanov)", res.People[0].Label)
}

func TestService_Search_LicensesGated(t *testing.T) {
	expires := "2027-01-15"
	policies := &fakePolicies{allowed: map[string]bool{
		string(access.ResourceLicense): true,
	}}
	licenses := &fakeLicenses{items: []*models.License{
		{ID: uuid.New(), Name: "Kaspersky Endpoint", Vendor: "Kaspersky Lab", ExternalID: "SUB-1", ExpiresAt: &expires},
	}}
	svc := NewSearchService(&Deps{
		Licenses: licenses,
		Policies: policies,
	})

	res, err := svc.Search(context.Background(), uuid.New(), uuid.New(), "kasp")
	require.NoError(t, err)
	require.Len(t, res.Licenses, 1)
	assert.Equal(t, "Kaspersky Endpoint", res.Licenses[0].Name)
	assert.Equal(t, "SUB-1", res.Licenses[0].ExternalID)
	require.NotNil(t, licenses.filter)
	require.NotNil(t, licenses.filter.Search)
	assert.Equal(t, "kasp", *licenses.filter.Search)
	assert.Equal(t, searchLimit, licenses.filter.Limit)
}

func TestService_Search_EquipmentHolderFallback(t *testing.T) {
	holderName := "Внешний сотрудник"
	policies := &fakePolicies{allowed: map[string]bool{
		string(access.ResourceEquipment): true,
	}}
	equipment := &fakeEquipment{items: []*models.Equipment{
		{ID: uuid.New(), Name: "Ноутбук", HolderName: &holderName},
	}}
	svc := newTestService(policies, &fakeTickets{}, equipment, &fakeUsers{})

	res, err := svc.Search(context.Background(), uuid.New(), uuid.New(), "ноутбук")
	require.NoError(t, err)
	require.Len(t, res.Equipment, 1)
	assert.Equal(t, "Внешний сотрудник", res.Equipment[0].Holder)
	assert.True(t, strings.Contains(strings.Join(policies.calls, ","), "equipment"))
}
