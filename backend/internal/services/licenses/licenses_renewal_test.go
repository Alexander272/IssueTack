package licenses

import (
	"context"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Дефолтное описание при незаполненном шаблоне — как в предпросмотре
// настроек (RenewalPreviewCard): лицензия, истекающая дата, площадка,
// занятое количество мест и список держателей, напоминание об
// обновлении даты окончания в карточке лицензии.
func TestLicenseService_RenewalDefaultDescription(t *testing.T) {
	d := newTestService()
	license, _, _ := d.expiringFixture(t)

	addHolder := func(d *testDeps, licenseID uuid.UUID) {
		id := uuid.New()
		d.repo.assignments[id] = &models.LicenseAssignment{
			ID: id, RealmID: d.realmID, LicenseID: licenseID, HolderFullName: "Иванов Иван", Seats: 1,
		}
	}
	addHolder(d, license.ID)

	require.NoError(t, d.svc.ProcessExpiring(context.Background()))
	require.Len(t, d.tickets.created, 1)
	assert.Equal(t, "Лицензия «Office» истекает 15.01.2027.\nПлощадка: не указана. Мест занято: 0/5.\nВыдана: Иванов Иван.\nПосле продления обновите дату окончания в карточке лицензии.", d.tickets.created[0].Description)
}
