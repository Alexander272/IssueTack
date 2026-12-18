package licenses

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/repository"
	"github.com/google/uuid"
)

// maskedKeyPlaceholder приходит из формы при правке лицензии, ключ которой
// пользователю не виден: означает «не менять», а не литеральный ключ.
const maskedKeyPlaceholder = "••••••••"

// canSeeKey — ключ лицензии виден только при license:write: чтение реестра
// доступно широкому кругу, а ключ — секрет продукта. Fail-closed: любая
// ошибка проверки трактуется как «не видит».
func (s *LicenseService) canSeeKey(ctx context.Context, actorID, realmID uuid.UUID) bool {
	if s.policies == nil || actorID == uuid.Nil {
		return false
	}
	ok, err := s.policies.Enforce(actorID.String(), realmID.String(), string(access.ResourceLicense), "write")
	return err == nil && ok
}

func maskLicenseKey(l *models.License) {
	if l == nil {
		return
	}
	if l.LicenseKey != "" {
		l.LicenseKey = ""
		l.KeyMasked = true
	}
	// Пароль аккаунта активации — такой же секрет, как ключ.
	if l.Password != "" {
		l.Password = ""
		l.PasswordMasked = true
	}
	// Ключ на карточке от поставщика — тоже секрет (по нему активируют продукт).
	if l.CardKey != "" {
		l.CardKey = ""
		l.CardKeyMasked = true
	}
}

func maskLicenses(list []*models.License) {
	for _, l := range list {
		maskLicenseKey(l)
	}
}

// parseLicenseDate нормализует дату «2006-01-02»: пустая строка — nil
// (дата не задана), мусор — ErrInvalidInput.
func parseLicenseDate(value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	s := strings.TrimSpace(*value)
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil, models.ErrInvalidInput
	}
	formatted := t.Format("2006-01-02")
	return &formatted, nil
}

func actorID(actor *models.Actor) uuid.UUID {
	if actor == nil {
		return uuid.Nil
	}
	return actor.ID
}

func actorName(actor *models.Actor) string {
	if actor == nil {
		return ""
	}
	return actor.Name
}

func strOrNone(s *string) string {
	if s == nil || *s == "" {
		return "none"
	}
	return *s
}

// attachHolderRefs склеивает параллельные массивы выборки (подписи/типы) в
// Holders для API. Массивы всегда инициализированы (пустой — [], не null).
func attachHolderRefs(l *models.License) {
	if l == nil {
		return
	}
	refs := []*models.LicenseHolderRef{}
	for i, label := range l.HoldersLabels {
		kind := "free"
		if i < len(l.HoldersKinds) && l.HoldersKinds[i] != "" {
			kind = l.HoldersKinds[i]
		}
		var id uuid.UUID
		if i < len(l.HoldersIDs) {
			id, _ = uuid.Parse(l.HoldersIDs[i])
		}
		seats := 1
		if i < len(l.HoldersSeats) && l.HoldersSeats[i] > 0 {
			seats = l.HoldersSeats[i]
		}
		refs = append(refs, &models.LicenseHolderRef{ID: id, Label: label, Kind: kind, Seats: seats})
	}
	l.Holders = refs
}

func termOrNone(m *int) string {
	if m == nil {
		return "none"
	}
	return strconv.Itoa(*m)
}

// licenseSnapshot — человекочитаемый снимок лицензии для журнала. Ключ в
// снимок не попадает никогда: журнал читают шире, чем license:write.
func licenseSnapshot(l *models.License) map[string]any {
	if l == nil {
		return map[string]any{}
	}
	site := l.SiteName
	if site == "" {
		site = "none"
	}
	category := l.CategoryName
	if category == "" {
		category = "none"
	}
	return map[string]any{
		"name":               l.Name,
		"vendor":             l.Vendor,
		"externalId":         l.ExternalID,
		"version":            l.Version,
		"edition":            l.Edition,
		"totalSeats":         l.TotalSeats,
		"usedSeats":          l.UsedSeats,
		"purchaseDate":       strOrNone(l.PurchaseDate),
		"activationDate":     strOrNone(l.ActivationDate),
		"termMonths":         termOrNone(l.TermMonths),
		"expiresAt":          strOrNone(l.ExpiresAt),
		"autoRenew":          l.AutoRenew,
		"shop":               l.Shop,
		"orderNumber":        l.OrderNumber,
		"site":               site,
		"category":           category,
		"renewalTaskEnabled": l.RenewalTaskEnabled,
		"isDefective":        l.IsDefective,
		"notes":              l.Notes,
	}
}

// actorDisplayName — человекочитаемое имя актора для снапшота журнала: ФИО
// из БД, а не username. Actor.Name в сессии — preferred_username из Keycloak
// («martynov»), в журнал он попадать не должен. Резолв best-effort: не нашёлся
// пользователь — остаётся Actor.Name, операция из-за имени не падает.
func (s *LicenseService) actorDisplayName(ctx context.Context, actor *models.Actor) string {
	name := actorName(actor)
	if actor == nil || actor.ID == uuid.Nil || s.users == nil {
		return name
	}
	user, err := s.users.GetByID(ctx, actor.ID)
	if err != nil {
		return name
	}
	if full := models.PersonName(user.LastName, user.FirstName); full != "" {
		return full
	}
	return name
}

// logActivity пишет запись журнала в той же транзакции операции. RealmID
// заполнен явно (журнал без реалма невидим в API).
func (s *LicenseService) logActivity(ctx context.Context, tx repository.Tx, actor *models.Actor, license *models.License, action string, oldSnap, newSnap map[string]any) error {
	if s.logs == nil || license == nil {
		return nil
	}
	dto := &models.ActivityLogDTO{
		ID:            uuid.New(),
		Action:        action,
		ChangedBy:     actorID(actor),
		ChangedByName: s.actorDisplayName(ctx, actor),
		EntityType:    models.EntityTypeLicense,
		EntityID:      license.ID,
		Entity:        license.Name,
		RealmID:       &license.RealmID,
	}
	if oldSnap != nil {
		if err := dto.SetOldValues(oldSnap); err != nil {
			return err
		}
	}
	if newSnap != nil {
		if err := dto.SetNewValues(newSnap); err != nil {
			return err
		}
	}
	return s.logs.Create(ctx, tx, []*models.ActivityLogDTO{dto})
}
