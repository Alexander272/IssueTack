package licenses

import (
	"fmt"
	"net/http"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/dateutil"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

// Экспорт реестра лицензий в XLSX по текущему фильтру списка: та же выборка,
// что видит пользователь, только без пагинации. Ключ попадает в экспорт так
// же, как в API (сервис маскирует без license:write), пароль не экспортируется.

const exportMaxRows = 50000

var exportStatusLabels = map[string]string{
	models.LicenseStatusActive:    "Активна",
	models.LicenseStatusExpiring:  "Истекает скоро",
	models.LicenseStatusExpired:   "Истекла",
	models.LicenseStatusPerpetual: "Бессрочная",
	models.LicenseStatusPending:   "Не активирована",
}

func registerExport(read *gin.RouterGroup, h *Handler) {
	read.GET("/export", h.exportLicenses)
}

func (h *Handler) exportLicenses(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	filter := &models.LicenseFilter{}
	if err := c.ShouldBindQuery(filter); err != nil {
		response.SendError(c, err)
		return
	}
	filter.RealmID = realmID
	filter.Limit = 0
	filter.Offset = 0

	data, _, err := h.service.Get(c, actor.ID, filter)
	if err != nil {
		response.SendError(c, err)
		return
	}
	if len(data) > exportMaxRows {
		response.SendError(c, fmt.Errorf("%w: слишком много строк для экспорта (максимум %d), сузьте фильтр", models.ErrInvalidInput, exportMaxRows))
		return
	}

	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	if err := f.SetSheetName(sheet, "Лицензии"); err != nil {
		response.SendError(c, err)
		return
	}
	sheet = "Лицензии"

	headers := []string{
		"Название", "Категория", "Версия", "Редакция", "Идентификатор", "Ключ", "Ключ на карточке", "Логин",
		"Всего мест", "Занято", "Свободно", "Площадка", "Действует до", "Статус",
		"Автопродление", "Задача на продление", "Магазин", "Номер заказа", "Примечание",
	}
	for col, title := range headers {
		cell, err := excelize.CoordinatesToCellName(col+1, 1)
		if err != nil {
			response.SendError(c, err)
			return
		}
		if err := f.SetCellValue(sheet, cell, title); err != nil {
			response.SendError(c, err)
			return
		}
	}

	today := dateutil.Today(h.timezone)
	for i, license := range data {
		statusKey := models.LicenseStatusOf(license.ExpiresAt, license.TermMonths, today)
		status := exportStatusLabels[statusKey]
		if license.IsDefective {
			status = "Брак"
		}
		if status == "" {
			status = statusKey
		}
		freeSeats := ""
		if license.TotalSeats > 0 {
			freeSeats = fmt.Sprintf("%d", license.TotalSeats-license.UsedSeats)
		} else {
			freeSeats = "без лимита"
		}
		expiresAt := ""
		if license.ExpiresAt != nil {
			expiresAt = *license.ExpiresAt
		}
		values := []any{
			license.Name, license.CategoryName, license.Version, license.Edition, license.ExternalID,
			license.LicenseKey, license.CardKey, license.Login,
			license.TotalSeats, license.UsedSeats, freeSeats, license.SiteName, expiresAt, status,
			boolLabel(license.AutoRenew), boolLabel(license.RenewalTaskEnabled), license.Shop, license.OrderNumber, license.Notes,
		}
		for col, value := range values {
			cell, err := excelize.CoordinatesToCellName(col+1, i+2)
			if err != nil {
				response.SendError(c, err)
				return
			}
			if err := f.SetCellValue(sheet, cell, value); err != nil {
				response.SendError(c, err)
				return
			}
		}
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		response.SendError(c, err)
		return
	}
	filename := fmt.Sprintf("licenses-%s.xlsx", time.Now().Format("20060102-150405"))
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}

func boolLabel(v bool) string {
	if v {
		return "да"
	}
	return "нет"
}
