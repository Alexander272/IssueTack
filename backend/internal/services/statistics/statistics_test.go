package statistics

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

type fakeAccess struct {
	ok bool
}

func (f *fakeAccess) IsRealmSupervisor(ctx context.Context, userID uuid.UUID, realm string) (bool, error) {
	return f.ok, nil
}

type fakeRepo struct {
	equipment []*models.EquipmentStatItem
	licenses  []*models.LicenseStatItem
}

func (f *fakeRepo) GetEquipmentStatItems(ctx context.Context, q models.EquipmentStatQuery) ([]*models.EquipmentStatItem, int, error) {
	out := []*models.EquipmentStatItem{}
	for _, it := range f.equipment {
		if it.Status == "written_off" {
			continue
		}
		out = append(out, it)
	}
	return out, len(out), nil
}

func (f *fakeRepo) GetLicenseStatItems(ctx context.Context, q models.LicenseStatQuery) ([]*models.LicenseStatItem, int, error) {
	return f.licenses, len(f.licenses), nil
}

func strPtr(s string) *string { return &s }
func strPtrInt(i int) *int    { return &i }

func TestGetEquipment_NoPermission(t *testing.T) {
	svc := New(&fakeRepo{}, &fakeAccess{ok: false}, "UTC")
	_, err := svc.GetEquipment(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(), models.EquipmentStatQuery{})
	assert.ErrorIs(t, err, models.ErrPermissionDenied)
}

func TestGetEquipment_Aggregates(t *testing.T) {
	rows := []*models.EquipmentStatItem{
		{ID: uuid.New(), Name: "a", Status: "in_use", WarrantyUntil: strPtr("2027-03-01")},
		{ID: uuid.New(), Name: "b", Status: "in_use"},
		{ID: uuid.New(), Name: "c", Status: "in_stock"},
		{ID: uuid.New(), Name: "d", Status: "repair"},
		{ID: uuid.New(), Name: "e", Status: "defective"},
		{ID: uuid.New(), Name: "f", Status: "reserved"},
		{ID: uuid.New(), Name: "written_off", Status: "written_off"},
	}
	repo := &fakeRepo{equipment: rows}
	svc := New(repo, &fakeAccess{ok: true}, "UTC")
	data, err := svc.GetEquipment(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(), models.EquipmentStatQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 6, data.Total)
	counts := map[string]int{}
	for _, b := range data.ByStatus {
		counts[b.ID] = b.Count
	}
	assert.Equal(t, 2, counts["in_use"])
	assert.Equal(t, 1, counts["in_stock"])
	assert.Equal(t, 1, counts["repair"])
	assert.Equal(t, 1, counts["defective"])
	assert.Equal(t, 1, counts["reserved"])
	sum := 0
	for _, b := range data.ByStatus {
		sum += b.Count
	}
	assert.Equal(t, data.Total, sum)
	assert.Equal(t, 1, data.WarrantySoon)
	assert.Equal(t, 5, data.WarrantyNotSpecified)
}

func TestGetEquipmentList_FilterAndPaging(t *testing.T) {
	rows := []*models.EquipmentStatItem{
		{ID: uuid.New(), Name: "a", Status: "in_use"},
		{ID: uuid.New(), Name: "b", Status: "in_use"},
		{ID: uuid.New(), Name: "c", Status: "in_stock"},
	}
	repo := &fakeRepo{equipment: rows}
	svc := New(repo, &fakeAccess{ok: true}, "UTC")
	data, total, err := svc.GetEquipmentList(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(),
		models.EquipmentStatListQuery{Dimension: "status", ID: "in_use", Limit: 1, Offset: 0})
	assert.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Len(t, data, 1)
}

func TestGetLicenses_Aggregates(t *testing.T) {
	rows := []*models.LicenseStatItem{
		{ID: uuid.New(), Name: "expired", ExpiresAt: strPtr("2026-01-01"), TotalSeats: 9, UsedSeats: 9},
		{ID: uuid.New(), Name: "expiring30", ExpiresAt: strPtr("2026-12-20"), TotalSeats: 10, UsedSeats: 4},
		{ID: uuid.New(), Name: "active", ExpiresAt: strPtr("2027-06-01"), TotalSeats: 5, UsedSeats: 5},
		{ID: uuid.New(), Name: "perpetual", TotalSeats: 3, UsedSeats: 1},
		{ID: uuid.New(), Name: "pending", TermMonths: strPtrInt(6), TotalSeats: 7, UsedSeats: 2},
		// Бракованная: похожа на активную с местами, но в Total/места/прогноз не входит.
		{ID: uuid.New(), Name: "defective", ExpiresAt: strPtr("2027-06-01"), TotalSeats: 10, UsedSeats: 3, IsDefective: true},
	}
	repo := &fakeRepo{licenses: rows}
	svc := New(repo, &fakeAccess{ok: true}, "UTC")
	data, err := svc.GetLicenses(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(), models.LicenseStatQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 5, data.Total)
	assert.Equal(t, 1, data.Expired)
	assert.Equal(t, 1, data.Expiring30)
	assert.Equal(t, 1, data.Expiring90)
	assert.Equal(t, 1, data.Perpetual)
	assert.Equal(t, 1, data.Pending)
	// места: не истёкшие с лимитом, включая pending (его места станут доступны
	// после активации): expiring30 (4 занято, 6 свободно), active (5/0),
	// perpetual (1/2), pending (2/5). Истёкшая с лимитом в места не входит.
	assert.Equal(t, 12, data.UsedSeats)
	assert.Equal(t, 13, data.FreeSeats)
	assert.Equal(t, 1, data.Defective)
	assert.Len(t, data.Forecast, 12)
	// прогноз: только expiring30 (текущий месяц) и active (2027-06); defective не считается
	forecastSum := 0
	for _, point := range data.Forecast {
		forecastSum += point.Count
	}
	assert.Equal(t, 2, forecastSum)
}

func TestGetLicensesList_SeatFilter(t *testing.T) {
	rows := []*models.LicenseStatItem{
		{ID: uuid.New(), Name: "full", TotalSeats: 5, UsedSeats: 5},
		{ID: uuid.New(), Name: "free", TotalSeats: 5, UsedSeats: 0},
		{ID: uuid.New(), Name: "nolimit", TotalSeats: 0, UsedSeats: 0},
		// не активированная со свободными местами — в свободных местах учитывается
		{ID: uuid.New(), Name: "pending-free", TermMonths: strPtrInt(6), TotalSeats: 4, UsedSeats: 1},
	}
	repo := &fakeRepo{licenses: rows}
	svc := New(repo, &fakeAccess{ok: true}, "UTC")
	data, total, err := svc.GetLicensesList(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(),
		models.LicenseStatListQuery{Dimension: "seat", ID: "occupied"})
	assert.NoError(t, err)
	assert.Equal(t, 2, total) // full и pending-free (занято 1 место)
	assert.Len(t, data, 2)

	data, total, err = svc.GetLicensesList(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(),
		models.LicenseStatListQuery{Dimension: "seat", ID: "free"})
	assert.NoError(t, err)
	assert.Equal(t, 2, total) // free и pending-free
	assert.Len(t, data, 2)
}

func TestGetLicensesList_Expiring90AndSeatEligibility(t *testing.T) {
	// Даты относительные: сервис берёт реальное «сегодня» (tz=UTC).
	in90 := time.Now().UTC().AddDate(0, 0, 45).Format("2006-01-02")
	far := time.Now().UTC().AddDate(0, 0, 400).Format("2006-01-02")
	rows := []*models.LicenseStatItem{
		{ID: uuid.New(), Name: "in90", ExpiresAt: strPtr(in90), TotalSeats: 5, UsedSeats: 1},
		{ID: uuid.New(), Name: "far", ExpiresAt: strPtr(far), TotalSeats: 5, UsedSeats: 1},
		// Истёкшая с открытыми выдачами: в места агрегата не входит.
		{ID: uuid.New(), Name: "expired-used", ExpiresAt: strPtr("2020-01-01"), TotalSeats: 5, UsedSeats: 3},
	}
	repo := &fakeRepo{licenses: rows}
	svc := New(repo, &fakeAccess{ok: true}, "UTC")

	data90, total90, err := svc.GetLicensesList(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(),
		models.LicenseStatListQuery{Dimension: "status", ID: "expiring90"})
	assert.NoError(t, err)
	assert.Equal(t, 1, total90)
	if assert.Len(t, data90, 1) {
		assert.Equal(t, "in90", data90[0].Name)
	}

	dataOcc, totalOcc, err := svc.GetLicensesList(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(),
		models.LicenseStatListQuery{Dimension: "seat", ID: "occupied"})
	assert.NoError(t, err)
	assert.Equal(t, 2, totalOcc) // in90 и far; истёкшая исключена
	_ = dataOcc
}

func TestGetEquipment_ResponsibleTop10(t *testing.T) {
	rows := []*models.EquipmentStatItem{}
	for i := 0; i < 15; i++ {
		rows = append(rows, &models.EquipmentStatItem{
			ID: uuid.New(), Name: "unit", Status: "in_use",
			Responsible: strings.Repeat("r", 1) + string(rune('a'+i)),
		})
	}
	// у первого ответственного — 5 единиц (топ по количеству)
	for i := 0; i < 4; i++ {
		rows = append(rows, &models.EquipmentStatItem{ID: uuid.New(), Name: "unit", Status: "in_use", Responsible: "ra"})
	}
	svc := New(&fakeRepo{equipment: rows}, &fakeAccess{ok: true}, "UTC")
	data, err := svc.GetEquipment(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(), models.EquipmentStatQuery{})
	assert.NoError(t, err)
	assert.Len(t, data.ByResponsible, 10)
	assert.Equal(t, "ra", data.ByResponsible[0].ID)
	assert.Equal(t, 5, data.ByResponsible[0].Count)
}

func TestGetLicenses_ByNameGroupsSameNames(t *testing.T) {
	same := "Microsoft 365"
	rows := []*models.LicenseStatItem{
		{ID: uuid.New(), Name: same, TotalSeats: 1},
		{ID: uuid.New(), Name: same, TotalSeats: 1},
		{ID: uuid.New(), Name: "Другая лицензия", TotalSeats: 1},
	}
	svc := New(&fakeRepo{licenses: rows}, &fakeAccess{ok: true}, "UTC")
	data, err := svc.GetLicenses(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(), models.LicenseStatQuery{})
	assert.NoError(t, err)
	assert.Len(t, data.ByName, 2)
	assert.Equal(t, same, data.ByName[0].ID)
	assert.Equal(t, 2, data.ByName[0].Count)

	// drill-down по названию возвращает обе одноимённые лицензии
	list, total, err := svc.GetLicensesList(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(),
		models.LicenseStatListQuery{Dimension: "name", ID: same})
	assert.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.Len(t, list, 2)
}

func TestGetLicensesList_ExpireMonthFilter(t *testing.T) {
	now := time.Now().UTC()
	thisMonth := now.Format("2006-01")
	nextMonth := now.AddDate(0, 1, 0).Format("2006-01")
	day := 15
	if now.Day() > 15 {
		day = 28
	}
	inThisDate := time.Date(now.Year(), now.Month(), day, 0, 0, 0, 0, time.UTC)
	inThis := inThisDate.Format("2006-01-02")
	// истёкшая в прошлом месяце не должна попадать ни в текущий, ни в следующий
	rows := []*models.LicenseStatItem{
		{ID: uuid.New(), Name: "this-month", ExpiresAt: strPtr(inThis)},
		{ID: uuid.New(), Name: "next-month", ExpiresAt: strPtr(nextMonth + "-10")},
		{ID: uuid.New(), Name: "past", ExpiresAt: strPtr("2020-01-10")},
	}
	svc := New(&fakeRepo{licenses: rows}, &fakeAccess{ok: true}, "UTC")

	data, total, err := svc.GetLicensesList(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(),
		models.LicenseStatListQuery{Dimension: "expireMonth", ID: thisMonth})
	assert.NoError(t, err)
	assert.Equal(t, 1, total)
	if assert.Len(t, data, 1) {
		assert.Equal(t, "this-month", data[0].Name)
	}

	data, total, err = svc.GetLicensesList(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(),
		models.LicenseStatListQuery{Dimension: "expireMonth", ID: nextMonth})
	assert.NoError(t, err)
	assert.Equal(t, 1, total)
	if assert.Len(t, data, 1) {
		assert.Equal(t, "next-month", data[0].Name)
	}
}

func TestGetLicensesList_DefectiveOnlyViaDefectiveStatus(t *testing.T) {
	rows := []*models.LicenseStatItem{
		{ID: uuid.New(), Name: "defective", TermMonths: strPtrInt(6), TotalSeats: 10, UsedSeats: 3, IsDefective: true},
		{ID: uuid.New(), Name: "pending", TermMonths: strPtrInt(6), TotalSeats: 5, UsedSeats: 0},
	}
	svc := New(&fakeRepo{licenses: rows}, &fakeAccess{ok: true}, "UTC")

	// обычный разрез по статусу бракованную не показывает
	_, total, err := svc.GetLicensesList(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(),
		models.LicenseStatListQuery{Dimension: "status", ID: "pending"})
	assert.NoError(t, err)
	assert.Equal(t, 1, total)

	// отдельный drill-down — только бракованные
	data, total, err := svc.GetLicensesList(context.Background(), &models.Actor{ID: uuid.New()}, uuid.New(),
		models.LicenseStatListQuery{Dimension: "status", ID: "defective"})
	assert.NoError(t, err)
	assert.Equal(t, 1, total)
	if assert.Len(t, data, 1) {
		assert.Equal(t, "defective", data[0].Name)
	}
}
