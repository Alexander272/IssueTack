package licenses

import (
	"context"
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

// normalizePrice приводит цену к строке NUMERIC: запятая допустима как
// разделитель, пусто — nil (цена не указана).
func normalizePrice(value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	s := strings.ReplaceAll(strings.TrimSpace(*value), ",", ".")
	if s == "" {
		return nil, nil
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 || parts[0] == "" {
		return nil, models.ErrInvalidInput
	}
	for _, p := range parts {
		for _, r := range p {
			if r < '0' || r > '9' {
				return nil, models.ErrInvalidInput
			}
		}
	}
	if len(parts) == 2 && len(parts[1]) > 2 {
		return nil, models.ErrInvalidInput
	}
	return &s, nil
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
	return map[string]any{
		"name":               l.Name,
		"vendor":             l.Vendor,
		"externalId":         l.ExternalID,
		"version":            l.Version,
		"edition":            l.Edition,
		"totalSeats":         l.TotalSeats,
		"usedSeats":          l.UsedSeats,
		"purchaseDate":       strOrNone(l.PurchaseDate),
		"expiresAt":          strOrNone(l.ExpiresAt),
		"autoRenew":          l.AutoRenew,
		"supplier":           l.Supplier,
		"purchasePrice":      strOrNone(l.PurchasePrice),
		"site":               site,
		"renewalTaskEnabled": l.RenewalTaskEnabled,
		"notes":              l.Notes,
	}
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
		ChangedByName: actorName(actor),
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
