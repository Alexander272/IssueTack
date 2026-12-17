package postgres

import (
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
)

// licenseOrder собирает ORDER BY списка лицензий из строки сортировки вида
// "seats_desc,expiresAt_asc" — тот же формат и предел ключей, что у заявок
// (buildOrderBy): до трёх ключей, неизвестные и дубли молча отбрасываются,
// без единого валидного ключа — срок по возрастанию. Ключи: name, expiresAt,
// purchaseDate (алиас purchase — прежний ключ purchase_desc), site, seats
// (всего мест; безлимитные (total_seats = 0) при убывании идут первыми, при
// возрастании — последними). При группировке по категориям добавляется
// префикс по имени категории, без категории — последней.
func licenseOrder(filter *models.LicenseFilter) string {
	clauses := make([]string, 0, maxSortKeys+1)
	hasName := false
	if filter.Sort != nil {
		seen := make(map[string]struct{}, maxSortKeys)
		for _, part := range strings.Split(*filter.Sort, ",") {
			if len(clauses) == maxSortKeys {
				break
			}
			field, dir := parseSortKey(strings.TrimSpace(part))
			if field == "" {
				continue
			}
			if _, ok := seen[field]; ok {
				continue
			}
			clause, ok := licenseSortClause(field, dir)
			if !ok {
				continue
			}
			seen[field] = struct{}{}
			if field == "name" {
				hasName = true
			}
			clauses = append(clauses, clause)
		}
	}
	if len(clauses) == 0 {
		clauses = append(clauses, "l.expires_at ASC NULLS LAST")
	}
	if !hasName {
		clauses = append(clauses, "l.name ASC")
	}

	order := strings.Join(clauses, ", ")
	if filter.GroupBy != nil && *filter.GroupBy == "category" {
		order = "cat.name ASC NULLS LAST, " + order
	}
	return order
}

func licenseSortClause(field, dir string) (string, bool) {
	switch field {
	case "name":
		return "l.name " + dir, true
	case "expiresAt":
		return "l.expires_at " + dir + " NULLS LAST", true
	case "purchaseDate", "purchase":
		return "l.purchase_date " + dir + " NULLS LAST", true
	case "site":
		return "s.name " + dir + " NULLS LAST", true
	case "seats":
		if dir == "DESC" {
			return "(l.total_seats = 0) DESC, l.total_seats DESC", true
		}
		return "(l.total_seats = 0) ASC, l.total_seats ASC", true
	}
	return "", false
}
