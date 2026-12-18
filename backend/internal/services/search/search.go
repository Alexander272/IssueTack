package search

import (
	"context"
	"fmt"
	"strings"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
)

// Глобальный поиск (Ctrl+K) по реестрам: заявки, оборудование, лицензии, люди.
// Каждый раздел открывается только при coarse-праве read на его ресурс в
// реалме запроса: без права раздел просто пуст — поиск не должен расширять
// доступ сверх того, что дают обычные списки. Внутри разделов скоупинг тот
// же, что у реестров (видимость тикетов актора, реалм оборудования/людей).

const (
	searchLimit    = 5
	minQueryLength = 2
)

// TicketSearcher — заявки актора поиском (реализуется TicketService.Get).
type TicketSearcher interface {
	Get(ctx context.Context, req *models.TicketFilter) ([]*models.Ticket, int, error)
}

// EquipmentSearcher — оборудование поиском (реализуется EquipmentService.Get).
type EquipmentSearcher interface {
	Get(ctx context.Context, filter *models.EquipmentFilter) ([]*models.Equipment, int, error)
}

// LicenseSearcher — лицензии поиском (реализуется licenses.Service.Get).
type LicenseSearcher interface {
	Get(ctx context.Context, actorID uuid.UUID, filter *models.LicenseFilter) ([]*models.License, int, error)
}

// UserSearcher — пользователи реалма (реализуется users.Service.GetAll).
type UserSearcher interface {
	GetAll(ctx context.Context, realmID *uuid.UUID) ([]*models.UserData, error)
}

// PolicyChecker — узкий срез Casbin для гейтов разделов по группам.
type PolicyChecker interface {
	Enforce(sub, dom, obj, act string) (bool, error)
}

// Deps — зависимости поиска.
type Deps struct {
	Tickets   TicketSearcher
	Equipment EquipmentSearcher
	Licenses  LicenseSearcher
	Users     UserSearcher
	Policies  PolicyChecker
}

// Service — глобальный поиск по реестрам.
type Service struct {
	tickets   TicketSearcher
	equipment EquipmentSearcher
	licenses  LicenseSearcher
	users     UserSearcher
	policies  PolicyChecker
}

// NewSearchService создаёт сервис глобального поиска.
func NewSearchService(deps *Deps) *Service {
	return &Service{
		tickets:   deps.Tickets,
		equipment: deps.Equipment,
		licenses:  deps.Licenses,
		users:     deps.Users,
		policies:  deps.Policies,
	}
}

func emptyResults() *models.GlobalSearchResults {
	return &models.GlobalSearchResults{
		Tickets:   []*models.SearchTicketResult{},
		Equipment: []*models.SearchEquipmentResult{},
		Licenses:  []*models.SearchLicenseResult{},
		People:    []*models.SearchPersonResult{},
	}
}

// Search ищет по реестрам в пределах одного запроса (топ-N на раздел).
// Запрос короче двух символов результатов не даёт — иначе палитра дёргала бы
// реестры на каждый символ одиночных букв.
func (s *Service) Search(ctx context.Context, actorID, realmID uuid.UUID, rawQuery string) (*models.GlobalSearchResults, error) {
	q := strings.TrimSpace(rawQuery)
	if len([]rune(q)) < minQueryLength {
		return emptyResults(), nil
	}
	realmStr := realmID.String()
	results := emptyResults()

	// Заявки: mode=readable — тот же скоуп, что поиск заявки в списке
	// (автор/заказчик/исполнитель/группа; начальнику области — весь реалм).
	// Сам поиск по названию, номеру и именам связанных сущностей — в
	// repository (whereBuilder.search).
	// AllStatuses + Archived=false: без последнего Get не применяет LIMIT.
	if ok, err := s.enforce(ctx, actorID, realmStr, access.ResourceTicket); err != nil {
		return nil, err
	} else if ok && s.tickets != nil {
		mode := "readable"
		archived := false
		filter := &models.TicketFilter{
			Actor:       &models.Actor{ID: actorID},
			RealmID:     &realmID,
			Search:      &q,
			Mode:        &mode,
			Archived:    &archived,
			AllStatuses: true,
			Limit:       searchLimit,
		}
		tickets, _, err := s.tickets.Get(ctx, filter)
		if err != nil {
			return nil, fmt.Errorf("failed to search tickets: %w", err)
		}
		for _, t := range tickets {
			results.Tickets = append(results.Tickets, &models.SearchTicketResult{
				ID:     t.ID,
				Number: t.TicketNumber,
				Title:  t.Title,
				Status: t.Status,
			})
		}
	}

	if ok, err := s.enforce(ctx, actorID, realmStr, access.ResourceEquipment); err != nil {
		return nil, err
	} else if ok && s.equipment != nil {
		units, _, err := s.equipment.Get(ctx, &models.EquipmentFilter{
			RealmID: realmID,
			Search:  &q,
			Limit:   searchLimit,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to search equipment: %w", err)
		}
		for _, u := range units {
			holder := u.HolderFullName
			if holder == "" && u.HolderName != nil {
				holder = *u.HolderName
			}
			if holder != "" && u.HolderDepartmentName != "" {
				holder += " · " + u.HolderDepartmentName
			}
			results.Equipment = append(results.Equipment, &models.SearchEquipmentResult{
				ID:              u.ID,
				Name:            u.Name,
				InventoryNumber: u.InventoryNumber,
				SerialNumber:    u.SerialNumber,
				Status:          u.Status,
				Holder:          holder,
			})
		}
	}

	// Лицензии: тот же поиск, что в реестре (название/вендор/версия/редакция/
	// идентификатор/держатели), ключ и пароль в результат не попадают.
	if ok, err := s.enforce(ctx, actorID, realmStr, access.ResourceLicense); err != nil {
		return nil, err
	} else if ok && s.licenses != nil {
		licenses, _, err := s.licenses.Get(ctx, actorID, &models.LicenseFilter{
			RealmID: realmID,
			Search:  &q,
			Limit:   searchLimit,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to search licenses: %w", err)
		}
		for _, l := range licenses {
			results.Licenses = append(results.Licenses, &models.SearchLicenseResult{
				ID:         l.ID,
				Name:       l.Name,
				Vendor:     l.Vendor,
				Version:    l.Version,
				Edition:    l.Edition,
				ExternalID: l.ExternalID,
				TermMonths: l.TermMonths,
				ExpiresAt:  l.ExpiresAt,
			})
		}
	}

	if ok, err := s.enforce(ctx, actorID, realmStr, access.ResourceUser); err != nil {
		return nil, err
	} else if ok && s.users != nil {
		users, err := s.users.GetAll(ctx, &realmID)
		if err != nil {
			return nil, fmt.Errorf("failed to search users: %w", err)
		}
		needle := strings.ToLower(q)
		for _, u := range users {
			if len(results.People) >= searchLimit {
				break
			}
			if !u.IsActive {
				continue
			}
			haystack := strings.ToLower(strings.Join(
				[]string{u.LastName, u.FirstName, u.Username, u.Email, u.DepartmentName, u.DepartmentAbbreviation}, " "))
			if !strings.Contains(haystack, needle) {
				continue
			}
			label := models.PersonName(u.LastName, u.FirstName)
			if label != "" && u.Username != "" {
				label = fmt.Sprintf("%s (%s)", label, u.Username)
			} else if label == "" {
				label = u.Username
			}
			results.People = append(results.People, &models.SearchPersonResult{
				ID:       u.ID,
				Label:    label,
				Username: u.Username,
			})
		}
	}

	return results, nil
}

func (s *Service) enforce(ctx context.Context, actorID uuid.UUID, realm string, resource access.ResourceSlug) (bool, error) {
	if s.policies == nil {
		return false, nil
	}
	ok, err := s.policies.Enforce(actorID.String(), realm, string(resource), string(access.Read))
	if err != nil {
		return false, fmt.Errorf("failed to check search access: %w", err)
	}
	return ok, nil
}
