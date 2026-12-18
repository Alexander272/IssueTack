package users

import (
	"context"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeImportUsersRepo struct {
	repository.Users
	users    []*models.UserData
	assigned map[uuid.UUID][]uuid.UUID
}

func (f *fakeImportUsersRepo) GetAll(_ context.Context, _ *uuid.UUID) ([]*models.UserData, error) {
	return f.users, nil
}

func (f *fakeImportUsersRepo) SetDepartmentForIDs(_ context.Context, ids []uuid.UUID, deptID *uuid.UUID) (int, error) {
	if f.assigned == nil {
		f.assigned = map[uuid.UUID][]uuid.UUID{}
	}
	key := uuid.Nil
	if deptID != nil {
		key = *deptID
	}
	f.assigned[key] = append(f.assigned[key], ids...)
	return len(ids), nil
}

type fakeImportDepartmentsRepo struct {
	items []*models.Department
}

func (f *fakeImportDepartmentsRepo) Get(_ context.Context, _ *models.GetDepartmentsDTO) ([]*models.Department, error) {
	return f.items, nil
}

func (f *fakeImportDepartmentsRepo) GetByID(_ context.Context, id uuid.UUID) (*models.Department, error) {
	for _, item := range f.items {
		if item.ID == id {
			return item, nil
		}
	}
	return nil, models.ErrNotFound
}

func (f *fakeImportDepartmentsRepo) Create(_ context.Context, dto *models.DepartmentDTO) error {
	id := uuid.New()
	dto.ID = &id
	f.items = append(f.items, &models.Department{ID: id, SiteID: dto.SiteID, Name: dto.Name})
	return nil
}

func (f *fakeImportDepartmentsRepo) Update(_ context.Context, _ *models.DepartmentDTO) error {
	return nil
}

func (f *fakeImportDepartmentsRepo) Delete(_ context.Context, _ *models.DelDepartmentDTO) error {
	return nil
}

type fakeImportSitesRepo struct {
	repository.Sites
	sites []*models.Site
}

func (f *fakeImportSitesRepo) Get(_ context.Context, _ *models.GetSitesDTO) ([]*models.Site, error) {
	return f.sites, nil
}

func strPtr(s string) *string {
	return &s
}

func TestImportUserDepartments(t *testing.T) {
	mainOffice := uuid.New()
	otherOffice := uuid.New()

	ivanov := &models.UserData{ID: uuid.New(), Email: "ivanov@corp.local", Username: "ivanov", FirstName: "Иван", LastName: "Иванов", SiteID: strPtr(mainOffice.String())}
	petrov := &models.UserData{ID: uuid.New(), Email: "petrov@corp.local", Username: "petrov", FirstName: "Пётр", LastName: "Петров", SiteID: strPtr(mainOffice.String())}
	sidorov := &models.UserData{ID: uuid.New(), Email: "sidorov@corp.local", Username: "sidorov", FirstName: "Сидор", LastName: "Сидоров"}
	petrova := &models.UserData{ID: uuid.New(), Email: "petrova@corp.local", Username: "petrova", FirstName: "Анна", LastName: "Петрова", SiteID: strPtr(otherOffice.String())}

	usersRepo := &fakeImportUsersRepo{users: []*models.UserData{ivanov, petrov, sidorov, petrova}}
	deptsRepo := &fakeImportDepartmentsRepo{}
	sitesRepo := &fakeImportSitesRepo{sites: []*models.Site{
		{ID: mainOffice, Name: "Главный офис"},
		{ID: otherOffice, Name: "Другой офис"},
	}}

	svc := &Service{repo: usersRepo, departments: deptsRepo, sites: sitesRepo}

	csvData := "Email;Отдел;Площадка\n" +
		"ivanov@corp.local;Бухгалтерия;Главный офис\n" +
		"petrov@corp.local;Бухгалтерия;Главный офис\n" +
		"sidorov@corp.local;Склад;\n" +
		"unknown@corp.local;Склад;\n" +
		"petrova@corp.local;Бухгалтерия;Главный офис\n" +
		";Склад;\n"

	result, err := svc.ImportUserDepartments(context.Background(), []byte(csvData))
	require.NoError(t, err)

	assert.Equal(t, 3, result.Assigned)
	// Бухгалтерия (Главный офис) одна на двоих + Склад без площадки.
	assert.Equal(t, 2, result.CreatedDepartments)
	require.Len(t, result.Skipped, 3)
	assert.Equal(t, 5, result.Skipped[0].Row) // unknown@corp.local
	assert.Equal(t, 6, result.Skipped[1].Row) // petrova: чужая площадка
	assert.Equal(t, 7, result.Skipped[2].Row) // пустой сотрудник
	assert.Len(t, deptsRepo.items, 2)
}

func TestImportUserDepartments_ByAbbreviation(t *testing.T) {
	office := uuid.New()
	ivanov := &models.UserData{ID: uuid.New(), Email: "ivanov@corp.local", Username: "ivanov", FirstName: "Иван", LastName: "Иванов", SiteID: strPtr(office.String())}

	deptsRepo := &fakeImportDepartmentsRepo{items: []*models.Department{
		{ID: uuid.New(), SiteID: &office, Name: "Отдел продаж", Abbreviation: "ОП"},
	}}
	svc := &Service{
		repo:        &fakeImportUsersRepo{users: []*models.UserData{ivanov}},
		departments: deptsRepo,
		sites:       &fakeImportSitesRepo{sites: []*models.Site{{ID: office, Name: "Главный офис"}}},
	}

	// В файле — сокращение: отдел находится по нему, новый не создаётся.
	result, err := svc.ImportUserDepartments(context.Background(), []byte("Email;Отдел;Площадка\nivanov@corp.local;ОП;Главный офис\n"))
	require.NoError(t, err)
	assert.Equal(t, 1, result.Assigned)
	assert.Equal(t, 0, result.CreatedDepartments)
	assert.Empty(t, result.Skipped)
	assert.Len(t, deptsRepo.items, 1)
}
