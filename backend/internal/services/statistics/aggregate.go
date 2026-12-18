package statistics

import (
	"sort"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// equipmentStatItem — единица оборудования с вычисленной корзиной возраста.
type equipmentStatItem struct {
	row       models.EquipmentStatItem
	ageBucket string
}

// licenseStatItem — лицензия с вычисленным статусом.
type licenseStatItem struct {
	row    models.LicenseStatItem
	status string
}

// toEquipmentItems готовит строки оборудования: корзина возраста от
// commissioned_at (с today).
func toEquipmentItems(rows []*models.EquipmentStatItem, today time.Time) []*equipmentStatItem {
	out := make([]*equipmentStatItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, &equipmentStatItem{
			row:       *row,
			ageBucket: models.EquipmentAgeBucket(row.CommissionedAt, today),
		})
	}
	return out
}

// toLicenseItems готовит строки лицензий: статус через models.LicenseStatusOf.
func toLicenseItems(rows []*models.LicenseStatItem, today time.Time) []*licenseStatItem {
	out := make([]*licenseStatItem, 0, len(rows))
	for _, row := range rows {
		status := models.LicenseStatusOf(row.ExpiresAt, row.TermMonths, today)
		out = append(out, &licenseStatItem{row: *row, status: status})
	}
	return out
}

// paginate применяет offset/limit. limit <= 0 — без ограничения, offset < 0 — 0.
func paginate[T any](items []T, limit, offset int) (out []T, total int) {
	total = len(items)
	start := offset
	if start < 0 {
		start = 0
	}
	end := total
	if limit > 0 && end > start+limit {
		end = start + limit
	}
	if start > end {
		start = end
	}
	return items[start:end], total
}

// filterEquipmentItems фильтрует по разрезу (dim/id).
func filterEquipmentItems(items []*equipmentStatItem, q models.EquipmentStatListQuery, today time.Time) []*equipmentStatItem {
	out := []*equipmentStatItem{}
	for _, it := range items {
		switch q.Dimension {
		case "status":
			if it.row.Status != q.ID {
				continue
			}
		case "type":
			if q.ID == "none" {
				if it.row.TypeID != nil {
					continue
				}
			} else {
				id, err := uuid.Parse(q.ID)
				if err != nil || id == uuid.Nil || it.row.TypeID == nil || *it.row.TypeID != id {
					continue
				}
			}
		case "site":
			if q.ID == "none" {
				if it.row.SiteID != nil {
					continue
				}
			} else {
				id, err := uuid.Parse(q.ID)
				if err != nil || id == uuid.Nil || it.row.SiteID == nil || *it.row.SiteID != id {
					continue
				}
			}
		case "responsible":
			want := q.ID
			if want == "none" {
				want = "Без ответственного"
			}
			if it.row.Responsible != want {
				continue
			}
		case "age":
			if it.ageBucket != q.ID {
				continue
			}
		case "warranty":
			switch q.ID {
			case "soon":
				if it.row.WarrantyUntil == nil || !models.LicenseWithinWindow(it.row.WarrantyUntil, today, 90) {
					continue
				}
			case "none":
				if it.row.WarrantyUntil != nil {
					continue
				}
			default:
				continue
			}
		default:
			continue
		}
		out = append(out, it)
	}
	return out
}

// filterLicenseItems фильтрует по разрезу (dim/id). id=expiring90 при
// dim=status — окно 90 дней (не истёкшие, today <= expires_at <= today+90),
// совпадающее с карточкой Expiring90; остальные статусы — по LicenseStatusOf.
func filterLicenseItems(items []*licenseStatItem, q models.LicenseStatListQuery, today time.Time) []*licenseStatItem {
	out := []*licenseStatItem{}
	// Бракованные лицензии отдаём только отдельным drill-down
	// (dim=status&id=defective); во всех остальных разрезах их нет.
	defectiveWanted := q.Dimension == "status" && q.ID == "defective"
	for _, it := range items {
		if it.row.IsDefective != defectiveWanted {
			continue
		}
		switch q.Dimension {
		case "status":
			if q.ID == "defective" {
				// уже отсечено гейтом выше
			} else if q.ID == "expiring90" {
				if models.LicenseExpired(it.row.ExpiresAt, today) || !models.LicenseWithinWindow(it.row.ExpiresAt, today, 90) {
					continue
				}
			} else if it.status != q.ID {
				continue
			}
		case "category":
			if q.ID == "none" {
				if it.row.CategoryID != nil {
					continue
				}
			} else {
				id, err := uuid.Parse(q.ID)
				if err != nil || id == uuid.Nil || it.row.CategoryID == nil || *it.row.CategoryID != id {
					continue
				}
			}
		case "site":
			if q.ID == "none" {
				if it.row.SiteID != nil {
					continue
				}
			} else {
				id, err := uuid.Parse(q.ID)
				if err != nil || id == uuid.Nil || it.row.SiteID == nil || *it.row.SiteID != id {
					continue
				}
			}
		case "name":
			// id разреза — название лицензии; uuid принимаем для совместимости.
			if it.row.Name != q.ID {
				id, err := uuid.Parse(q.ID)
				if err != nil || id == uuid.Nil || it.row.ID != id {
					continue
				}
			}
		case "expireMonth":
			// id — месяц «2006-01»: лицензии, истекающие в этом месяце и не
			// раньше today (для текущего месяца отсекает уже прошедшие дни).
			monthStart, err := time.Parse("2006-01", q.ID)
			if err != nil {
				continue
			}
			e, ok := models.ParseDateOnly(it.row.ExpiresAt)
			if !ok || e.Before(today) || e.Before(monthStart) || !e.Before(monthStart.AddDate(0, 1, 0)) {
				continue
			}
		case "seat":
			// Те же лицензии, что считаются в UsedSeats/FreeSeats агрегата.
			if !seatsCounted(it.status, it.row.TotalSeats) {
				continue
			}
			switch q.ID {
			case "occupied":
				if it.row.UsedSeats <= 0 {
					continue
				}
			case "free":
				if it.row.UsedSeats >= it.row.TotalSeats {
					continue
				}
			default:
				continue
			}
		default:
			continue
		}
		out = append(out, it)
	}
	return out
}

// sortedStatCounts сортирует строки разреза: count desc, затем id asc.
func sortedStatCounts(counts map[string]*models.StatCount) []*models.StatCount {
	out := make([]*models.StatCount, 0, len(counts))
	for _, c := range counts {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// equipmentStatusLabel — подпись статуса оборудования; те же формулировки,
// что EQUIPMENT_STATUS_MAP на фронте (equipment/types/equipment.ts).
func equipmentStatusLabel(status string) string {
	switch status {
	case "in_use":
		return "В эксплуатации"
	case "in_stock":
		return "На складе"
	case "repair":
		return "В ремонте"
	case "defective":
		return "Дефектное"
	case "reserved":
		return "Зарезервировано"
	}
	return status
}

// statusLabel — человекочитаемая подпись статуса лицензии.
func statusLabel(status string) string {
	switch status {
	case "expired":
		return "Истекла"
	case "expiring":
		return "Истекает"
	case "active":
		return "Активна"
	case "perpetual":
		return "Бессрочная"
	case "pending":
		return "Не активирована"
	}
	return status
}

// responsibleTopN — сколько ответственных показывать в разрезе оборудования.
const responsibleTopN = 10

// buildEquipmentStatistics собирает ответ GET /api/statistics/equipment.
func buildEquipmentStatistics(items []*equipmentStatItem, today time.Time) *models.EquipmentStatistics {
	stats := &models.EquipmentStatistics{
		ByStatus:      []models.StatCount{},
		ByType:        []models.StatCount{},
		BySite:        []models.StatCount{},
		ByResponsible: []models.StatCount{},
		ByAge:         []models.StatCount{},
	}
	statusOrder := []string{"in_use", "in_stock", "repair", "defective", "reserved"}
	statusCounts := map[string]int{}
	for _, s := range statusOrder {
		statusCounts[s] = 0
	}
	typeAgg := map[string]*models.StatCount{}
	siteAgg := map[string]*models.StatCount{}
	responsibleAgg := map[string]*models.StatCount{}
	ageAgg := map[string]*models.StatCount{}

	for _, it := range items {
		row := &it.row
		stats.Total++
		statusCounts[row.Status]++
		tKey, tName := "none", "Без типа"
		if row.TypeID != nil {
			tKey = row.TypeID.String()
			tName = row.TypeName
		} else if row.IsKit {
			// у комплектов типа нет: тип называем «Комплект»
			tName = "Комплект"
		} else if row.TypeName != "" {
			tName = row.TypeName
		}
		if typeAgg[tKey] == nil {
			typeAgg[tKey] = &models.StatCount{ID: tKey, Name: tName}
		}
		typeAgg[tKey].Count++
		sKey, sName := "none", "Без площадки"
		if row.SiteID != nil {
			sKey = row.SiteID.String()
			sName = row.SiteName
		}
		if siteAgg[sKey] == nil {
			siteAgg[sKey] = &models.StatCount{ID: sKey, Name: sName}
		}
		siteAgg[sKey].Count++
		rKey := row.Responsible
		if rKey == "Без ответственного" {
			rKey = "none"
		}
		if responsibleAgg[rKey] == nil {
			responsibleAgg[rKey] = &models.StatCount{ID: rKey, Name: row.Responsible}
		}
		responsibleAgg[rKey].Count++
		if ageAgg[it.ageBucket] == nil {
			ageAgg[it.ageBucket] = &models.StatCount{ID: it.ageBucket, Name: it.ageBucket}
		}
		ageAgg[it.ageBucket].Count++
		if row.WarrantyUntil == nil {
			stats.WarrantyNotSpecified++
		} else if models.LicenseWithinWindow(row.WarrantyUntil, today, 90) {
			stats.WarrantySoon++
		}
	}
	for _, s := range statusOrder {
		stats.ByStatus = append(stats.ByStatus, models.StatCount{ID: s, Name: equipmentStatusLabel(s), Count: statusCounts[s]})
	}
	for _, c := range sortedStatCounts(typeAgg) {
		stats.ByType = append(stats.ByType, *c)
	}
	for _, c := range sortedStatCounts(siteAgg) {
		stats.BySite = append(stats.BySite, *c)
	}
	// По ответственным показываем топ-10: длинный хвост с единичными
	// единицами нечитаем (см. docs/statistics.md).
	responsibleSorted := sortedStatCounts(responsibleAgg)
	if len(responsibleSorted) > responsibleTopN {
		responsibleSorted = responsibleSorted[:responsibleTopN]
	}
	for _, c := range responsibleSorted {
		stats.ByResponsible = append(stats.ByResponsible, *c)
	}
	for _, c := range sortedStatCounts(ageAgg) {
		stats.ByAge = append(stats.ByAge, *c)
	}
	return stats
}

// seatsCounted — лицензия учитывается в местах: не истекла и с положительным
// лимитом total_seats. Не активированные (pending) сюда входят: их свободные
// места станут доступны после активации, и без них статистика занижала бы
// свободную ёмкость (риск закупки лишних лицензий).
func seatsCounted(status string, totalSeats int) bool {
	return status != "expired" && totalSeats > 0
}

// buildLicenseStatistics собирает ответ GET /api/statistics/licenses.
func buildLicenseStatistics(items []*licenseStatItem, today time.Time) *models.LicenseStatistics {
	stats := &models.LicenseStatistics{
		ByStatus:   []models.StatCount{},
		ByCategory: []models.StatCount{},
		BySite:     []models.StatCount{},
		ByName:     []models.StatCount{},
		Forecast:   []models.ForecastPoint{},
	}
	statusOrder := []string{"expired", "expiring", "active", "perpetual", "pending"}
	statusCounts := map[string]int{}
	for _, s := range statusOrder {
		statusCounts[s] = 0
	}
	categoryAgg := map[string]*models.StatCount{}
	siteAgg := map[string]*models.StatCount{}
	nameAgg := map[string]*models.StatCount{}

	for _, it := range items {
		row := &it.row
		if row.IsDefective {
			// Бракованная: не в Total/разрезах/местах/прогнозе.
			stats.Defective++
			continue
		}
		stats.Total++
		statusCounts[it.status]++
		cKey, cName := "none", "Без категории"
		if row.CategoryID != nil {
			cKey = row.CategoryID.String()
			cName = row.CategoryName
		} else if row.CategoryName != "" {
			cName = row.CategoryName
		}
		if categoryAgg[cKey] == nil {
			categoryAgg[cKey] = &models.StatCount{ID: cKey, Name: cName}
		}
		categoryAgg[cKey].Count++
		sKey, sName := "none", "Без площадки"
		if row.SiteID != nil {
			sKey = row.SiteID.String()
			sName = row.SiteName
		}
		if siteAgg[sKey] == nil {
			siteAgg[sKey] = &models.StatCount{ID: sKey, Name: sName}
		}
		siteAgg[sKey].Count++
		// Группируем по названию: одноимённые лицензии — одна строка разреза.
		if nameAgg[row.Name] == nil {
			nameAgg[row.Name] = &models.StatCount{ID: row.Name, Name: row.Name}
		}
		nameAgg[row.Name].Count++
		switch it.status {
		case "expired":
			stats.Expired++
		case "expiring":
			stats.Expiring30++
		case "perpetual":
			stats.Perpetual++
		case "pending":
			stats.Pending++
		}
		if !models.LicenseExpired(row.ExpiresAt, today) && models.LicenseWithinWindow(row.ExpiresAt, today, 90) {
			stats.Expiring90++
		}
		if seatsCounted(it.status, row.TotalSeats) {
			stats.UsedSeats += row.UsedSeats
			free := row.TotalSeats - row.UsedSeats
			if free < 0 {
				free = 0
			}
			stats.FreeSeats += free
		}
	}
	for _, s := range statusOrder {
		stats.ByStatus = append(stats.ByStatus, models.StatCount{ID: s, Name: statusLabel(s), Count: statusCounts[s]})
	}
	for _, c := range sortedStatCounts(categoryAgg) {
		stats.ByCategory = append(stats.ByCategory, *c)
	}
	for _, c := range sortedStatCounts(siteAgg) {
		stats.BySite = append(stats.BySite, *c)
	}
	for _, c := range sortedStatCounts(nameAgg) {
		stats.ByName = append(stats.ByName, *c)
	}
	// прогноз: 12 календарных месяцев, начиная с текущего
	for m := 0; m < 12; m++ {
		monthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
		if m > 0 {
			monthStart = monthStart.AddDate(0, m, 0)
		}
		monthEnd := monthStart.AddDate(0, 1, 0)
		from := monthStart
		if m == 0 {
			from = today
		}
		count := 0
		for _, it := range items {
			if it.row.IsDefective {
				continue
			}
			e, ok := models.ParseDateOnly(it.row.ExpiresAt)
			if !ok {
				continue
			}
			if !e.Before(from) && e.Before(monthEnd) {
				count++
			}
		}
		stats.Forecast = append(stats.Forecast, models.ForecastPoint{
			Month: monthStart.Format("2006-01"),
			Count: count,
		})
	}
	return stats
}

// itemsToEquipmentStatItems выдаёт DTO-строки для drill-down.
func itemsToEquipmentStatItems(items []*equipmentStatItem) []*models.EquipmentStatItem {
	out := make([]*models.EquipmentStatItem, 0, len(items))
	for _, it := range items {
		it.row.AgeBucket = it.ageBucket
		out = append(out, &it.row)
	}
	return out
}

// itemsToLicenseStatItems выдаёт DTO-строки для drill-down.
func itemsToLicenseStatItems(items []*licenseStatItem) []*models.LicenseStatItem {
	out := make([]*models.LicenseStatItem, 0, len(items))
	for _, it := range items {
		it.row.Status = it.status
		out = append(out, &it.row)
	}
	return out
}
