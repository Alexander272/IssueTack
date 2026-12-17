package licenses

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/http"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/gin-gonic/gin"
)

// LicenseImporter — импорт лицензий из файла (xlsx/csv).
type LicenseImporter interface {
	Import(ctx context.Context, dto *models.LicenseImportDTO) (*models.LicenseImportResult, error)
}

func registerImport(read, write *gin.RouterGroup, h *Handler) {
	read.GET("/import/template", h.importTemplate)
	write.POST("/import", h.importLicenses)
}

// importTemplateHeaders — заголовки шаблона: те же названия, которые импорт
// понимает. Порядок повторяет карточку лицензии.
var importTemplateHeaders = []string{
	"Название",
	"Категория",
	"Версия",
	"Редакция / вид лицензии",
	"Идентификатор лицензии",
	"Ключ",
	"Ключ на карточке",
	"Всего мест",
	"Пользователи",
	"Дата выдачи",
	"Магазин",
	"Номер заказа",
	"Площадка",
	"Дата покупки",
	"Дата активации",
	"Срок (мес.)",
	"Действует до",
	"Автопродление",
	"Логин",
	"Пароль",
	"Примечание",
}

// importTemplateExample — пример строки: пользователи через «;», не найденный
// сотрудник запишется свободным ФИО.
var importTemplateExample = []string{
	"Microsoft 365 Business",
	"Офисные",
	"Office 2021",
	"Home & Business",
	"SUB-948210-RU",
	"XXXXX-XXXXX-XXXXX",
	"ZZZZZ-ZZZZZ-ZZZZZ",
	"25",
	"Иванов Иван; Петров Пётр",
	"20.01.2026",
	"Softline",
	"И-2026-15",
	"Главный офис",
	"15.01.2026",
	"16.01.2026",
	"",
	"15.01.2027",
	"нет",
	"admin@corp.local",
	"",
	"Только бухгалтерия",
}

// importTemplateExamplePending — пример неактивированной лицензии: срока от
// активации нет в «Действует до», срок в месяцах задан колонкой «Срок (мес.)» —
// окончание посчитается от будущей даты активации при вводе, до неё лицензия
// в статусе pending, а не бессрочная.
var importTemplateExamplePending = []string{
	"Пример: лицензия в запасе",
	"",
	"",
	"",
	"",
	"YYYYY-YYYYY-YYYYY",
	"",
	"5",
	"",
	"",
	"",
	"",
	"Главный офис",
	"10.01.2026",
	"",
	"12",
	"",
	"нет",
	"",
	"",
	"Срок начнётся с активации",
}

// importLicenses принимает файл (xlsx или csv) и создаёт лицензии.
// Отчёт по строкам возвращается с результатом: импорт разовый, пользователю
// сразу видно, какие строки не прошли и почему.
func (h *Handler) importLicenses(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}
	if h.importer == nil {
		response.SendError(c, models.ErrNotFound)
		return
	}

	// К пределу добавляем запас на multipart-служебные поля (~64 КБ).
	if h.maxSize > 0 {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.maxSize+(64<<10))
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.SendError(c, fmt.Errorf("%w: не удалось прочитать файл: %v", models.ErrInvalidInput, err))
		return
	}
	defer file.Close()

	result, err := h.importer.Import(c, &models.LicenseImportDTO{
		RealmID:  realmID,
		FileName: header.Filename,
		File:     file,
		Actor:    actor,
	})
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, result, result.Total)
}

// importTemplate отдаёт шаблон файла импорта (csv с примером строки).
func (h *Handler) importTemplate(c *gin.Context) {
	content, err := buildLicenseImportTemplate()
	if err != nil {
		response.SendError(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="licenses-import-template.csv"`)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", content)
}

func buildLicenseImportTemplate() ([]byte, error) {
	var buf bytes.Buffer
	// BOM — три сырых байта: без него русский Excel открывает csv в кракозябрах.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	writer := csv.NewWriter(&buf)
	writer.Comma = ';'
	if err := writer.Write(importTemplateHeaders); err != nil {
		return nil, fmt.Errorf("failed to build import template. error: %w", err)
	}
	if err := writer.Write(importTemplateExample); err != nil {
		return nil, fmt.Errorf("failed to build import template. error: %w", err)
	}
	if err := writer.Write(importTemplateExamplePending); err != nil {
		return nil, fmt.Errorf("failed to build import template. error: %w", err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("failed to build import template. error: %w", err)
	}
	return buf.Bytes(), nil
}
