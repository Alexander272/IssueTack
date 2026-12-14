package equipment

import (
	"fmt"
	"net/http"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

// Экспорт списка оборудования в XLSX по текущему фильтру списка: та же
// выборка, что видит пользователь (bindEquipmentFilter + realm из контекста),
// только без пагинации. Конструктора отчётов нет — ведомость для инвентаризации.

const exportMaxRows = 50000

var exportStatusLabels = map[models.EquipmentStatus]string{
	models.EquipmentStatusInStock:    "На складе",
	models.EquipmentStatusInUse:      "В эксплуатации",
	models.EquipmentStatusRepair:     "В ремонте",
	models.EquipmentStatusDefective:  "Дефектное",
	models.EquipmentStatusReserved:   "Зарезервировано",
	models.EquipmentStatusWrittenOff: "Списано",
	models.EquipmentStatusOutOfStock: "Закончился",
}

func registerExport(read *gin.RouterGroup, h *Handler) {
	read.GET("/export", h.exportEquipment)
}

func strPtrValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (h *Handler) exportEquipment(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	filter, err := bindEquipmentFilter(c)
	if err != nil {
		response.SendError(c, err)
		return
	}
	filter.RealmID = realmID
	filter.Limit = 0
	filter.Offset = 0

	data, _, err := h.service.Get(c, filter)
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
	if err := f.SetSheetName(sheet, "Оборудование"); err != nil {
		response.SendError(c, err)
		return
	}
	sheet = "Оборудование"

	headers := []string{
		"Название", "Тип", "Вендор", "Модель", "Инв. №", "S/N", "Статус", "Количество",
		"Держатель", "Площадка", "Локация", "Дата покупки", "Гарантия до",
		"Введено в эксплуатацию", "Срок службы до", "Магазин", "Номер заказа",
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

	for i, unit := range data {
		holder := unit.HolderFullName
		if holder == "" {
			holder = strPtrValue(unit.HolderName)
		}
		status := exportStatusLabels[unit.Status]
		if status == "" {
			status = string(unit.Status)
		}
		quantity := ""
		if unit.QuantityTracked {
			quantity = unit.Quantity
		}
		values := []any{
			unit.Name, unit.TypeName, unit.Vendor, unit.Model,
			strPtrValue(unit.InventoryNumber), strPtrValue(unit.SerialNumber),
			status, quantity, holder, unit.SiteName, unit.LocationName,
			strPtrValue(unit.PurchaseDate), strPtrValue(unit.WarrantyUntil),
			strPtrValue(unit.CommissionedAt), strPtrValue(unit.ServiceLifeUntil),
			strPtrValue(unit.Shop), strPtrValue(unit.OrderNumber),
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
	filename := fmt.Sprintf("equipment-%s.xlsx", time.Now().Format("20060102-150405"))
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}
