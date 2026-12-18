package statistics

import (
	"fmt"
	"strings"
	"time"

	"github.com/Alexander272/IssueTrack/backend/internal/access"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/Alexander272/IssueTrack/backend/internal/models/response"
	"github.com/Alexander272/IssueTrack/backend/internal/services/statistics"
	"github.com/Alexander272/IssueTrack/backend/internal/services/tickets"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/http/utils"
	"github.com/Alexander272/IssueTrack/backend/internal/transport/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// defaultRangeDays — окно статистики по умолчанию, если период не задан.
const defaultRangeDays = 30

type Handler struct {
	service     tickets.Statistics
	entityStats statistics.EntityStats
}

func NewHandler(service tickets.Statistics, entityStats statistics.EntityStats) *Handler {
	return &Handler{service: service, entityStats: entityStats}
}

func Register(api *gin.RouterGroup, service tickets.Statistics, entityStats statistics.EntityStats, middleware *middleware.Middleware) {
	handlers := NewHandler(service, entityStats)

	statistics := api.Group("/statistics", middleware.CheckPermissions(access.Reg.R(access.ResourceTicket).Read()))
	{
		statistics.GET("/tickets", handlers.getTickets)
		statistics.GET("/tickets/list", handlers.getTicketsList)
		statistics.GET("/kpi/tickets", handlers.getKpiTickets)
	}

	// Новые эндпоинты (оборудование и лицензии) регистрируются вне
	// тикетной Casbin-группы: аутентификация остаётся, право проверяет сервис
	// (IsRealmSupervisor для запрошенного реалма → 403).
	entityStatsGroup := api.Group("/statistics")
	{
		entityStatsGroup.GET("/equipment", handlers.getEquipment)
		entityStatsGroup.GET("/equipment/list", handlers.getEquipmentList)
		entityStatsGroup.GET("/licenses", handlers.getLicenses)
		entityStatsGroup.GET("/licenses/list", handlers.getLicensesList)
	}
}

type statisticsQuery struct {
	From        string `form:"from"`
	To          string `form:"to"`
	Granularity string `form:"granularity" binding:"omitempty,oneof=day week month"`
}

// statisticsTicketsQuery — параметры drill-down: разрез (dim), идентификатор
// человека (id), кольцо диаграммы (ring) и постраничность. Период и уточнения
// фильтра читаются так же, как у агрегатов.
type statisticsTicketsQuery struct {
	From        string `form:"from"`
	To          string `form:"to"`
	Granularity string `form:"granularity" binding:"omitempty,oneof=day week month"`
	Dimension   string `form:"dim" binding:"required,oneof=assignee owner category site group status age"`
	AgeBucket   string `form:"ageBucket" binding:"omitempty,oneof=0-3 4-7 8-14 14+"`
	ID          string `form:"id"`
	Ring        string `form:"ring" binding:"omitempty,oneof=active closed"`
	Limit       int    `form:"limit" binding:"omitempty,min=1,max=100"`
	Offset      int    `form:"offset" binding:"min=0"`
}

// kpiTicketsQuery — параметры запроса списка KPI-карточки.
type kpiTicketsQuery struct {
	From    string `form:"from"`
	To      string `form:"to"`
	CardKey string `form:"cardKey" binding:"required,oneof=total active overdue resolved"`
	Limit   int    `form:"limit" binding:"omitempty,min=1,max=100"`
	Offset  int    `form:"offset" binding:"min=0"`
}

// buildFilter собирает фильтр статистики: период + уточнения + актор. Общий для
// агрегатов и drill-down, поэтому список заявок сектора совпадает с числом в
// самой секции.
func buildFilter(c *gin.Context, actor *models.Actor, realmID uuid.UUID, from, to time.Time, granularity string) (*models.StatisticsFilter, error) {
	assigneeIDs, err := parseUUIDList(c, "assigneeId")
	if err != nil {
		return nil, err
	}
	categoryIDs, err := parseUUIDList(c, "categoryId")
	if err != nil {
		return nil, err
	}
	groupIDs, err := parseUUIDList(c, "groupId")
	if err != nil {
		return nil, err
	}
	siteIDs, err := parseUUIDList(c, "siteId")
	if err != nil {
		return nil, err
	}

	return &models.StatisticsFilter{
		Actor:       actor,
		RealmID:     realmID,
		From:        from,
		To:          to,
		Granularity: granularity,
		AssigneeIDs: assigneeIDs,
		CategoryIDs: categoryIDs,
		GroupIDs:    groupIDs,
		SiteIDs:     siteIDs,
	}, nil
}

func (h *Handler) getTickets(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	query := &statisticsQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	from, to, err := parseRange(query.From, query.To)
	if err != nil {
		response.SendError(c, err)
		return
	}

	filter, err := buildFilter(c, actor, realmID, from, to, query.Granularity)
	if err != nil {
		response.SendError(c, err)
		return
	}

	data, err := h.service.Get(c, filter)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

// getTicketsList отдаёт список заявок, стоящих за сектором двухкольцевой
// диаграммы («Нагрузка исполнителей» / «Задачи от заказчиков»). Срез доступа,
// уточнения и период те же, что у агрегатов, поэтому список совпадает с числом
// в секции. Нулевой id при dim=owner означает бакет «Без заказчика».
func (h *Handler) getTicketsList(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	query := &statisticsTicketsQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	from, to, err := parseRange(query.From, query.To)
	if err != nil {
		response.SendError(c, err)
		return
	}

	filter, err := buildFilter(c, actor, realmID, from, to, query.Granularity)
	if err != nil {
		response.SendError(c, err)
		return
	}

	drill := models.StatisticsTicketsQuery{
		Filter:      filter,
		Dimension:   query.Dimension,
		StatusGroup: query.Ring,
		Limit:       query.Limit,
		Offset:      query.Offset,
	}
	if query.Dimension == "status" {
		drill.StatusID = query.ID
	} else if query.Dimension == "age" {
		drill.AgeBucket = query.AgeBucket
	} else {
		id, err := uuid.Parse(query.ID)
		if err != nil {
			response.SendError(c, fmt.Errorf("%w: invalid id", models.ErrInvalidInput))
			return
		}

		switch query.Dimension {
		case "owner":
			if id == uuid.Nil {
				drill.OwnerNone = true
			} else {
				drill.PersonID = &id
			}
		case "assignee":
			drill.PersonID = &id
		case "category", "site", "group":
			drill.BucketID = &id
		default:
			response.SendError(c, fmt.Errorf("%w: invalid dimension", models.ErrInvalidInput))
			return
		}
	}

	data, total, err := h.service.GetTickets(c.Request.Context(), drill)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data, total)
}

// getEquipment отдаёт агрегаты статистики оборудования (карточки, разрезы,
// гарантий). Параметры: siteId (опционально).
func (h *Handler) getEquipment(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	query := &models.EquipmentStatQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	query.RealmID = realmID

	data, err := h.entityStats.GetEquipment(c.Request.Context(), actor, realmID, *query)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

// getEquipmentList — drill-down оборудования: фильтр по разрезу (dim/id),
// limit/offset, siteId.
func (h *Handler) getEquipmentList(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	query := &models.EquipmentStatListQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	query.RealmID = realmID

	data, total, err := h.entityStats.GetEquipmentList(c.Request.Context(), actor, realmID, *query)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data, total)
}

// getLicenses отдаёт агрегаты статистики лицензий (статусы, места, прогноз).
func (h *Handler) getLicenses(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	query := &models.LicenseStatQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	query.RealmID = realmID

	data, err := h.entityStats.GetLicenses(c.Request.Context(), actor, realmID, *query)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data)
}

// getLicensesList — drill-down лицензий: фильтр по разрезу (dim/id),
// limit/offset, siteId.
func (h *Handler) getLicensesList(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	query := &models.LicenseStatListQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}
	query.RealmID = realmID

	data, total, err := h.entityStats.GetLicensesList(c.Request.Context(), actor, realmID, *query)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data, total)
}

// parseRange разбирает период запроса. Даты — в формате YYYY-MM-DD; верхняя граница
// включительна для пользователя, поэтому to переводится в эксклюзивный конец суток.
// Пустой `to` — текущий момент, пустой `from` — начало дня за defaultRangeDays до `to`.
func parseRange(fromStr, toStr string) (time.Time, time.Time, error) {
	now := time.Now()

	from, to := time.Time{}, now
	if toStr != "" {
		parsed, err := time.ParseInLocation("2006-01-02", toStr, time.Local)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("%w: invalid to", models.ErrInvalidInput)
		}
		to = parsed.AddDate(0, 0, 1)
	}
	if fromStr != "" {
		parsed, err := time.ParseInLocation("2006-01-02", fromStr, time.Local)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("%w: invalid from", models.ErrInvalidInput)
		}
		from = parsed
	} else {
		from = to.AddDate(0, 0, -defaultRangeDays)
	}

	if !from.Before(to) {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: from must be before to", models.ErrInvalidInput)
	}

	return from, to, nil
}

// parseUUIDList читает список uuid из query-параметра. RTK Query сериализует массивы
// через запятую (`assigneeId=a,b`), но поддерживаются и повторяющиеся параметры
// (`assigneeId=a&assigneeId=b`), поэтому каждый элемент дополнительно режется по запятой.
// Пустые значения пропускаются; невалидный uuid — ошибка ввода.
func parseUUIDList(c *gin.Context, key string) ([]uuid.UUID, error) {
	raw := c.QueryArray(key)
	if len(raw) == 0 {
		return nil, nil
	}

	ids := make([]uuid.UUID, 0, len(raw))
	for _, value := range raw {
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			id, err := uuid.Parse(part)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid %s", models.ErrInvalidInput, key)
			}
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// getKpiTickets отдаёт список заявок для KPI-карточки (total/active/overdue/resolved).
// Срез доступа и уточнения те же, что у агрегатов, поэтому список совпадает с
// числом на самой карточке.
func (h *Handler) getKpiTickets(c *gin.Context) {
	realmID, ok := utils.RequireRealmUUID(c)
	if !ok {
		return
	}
	actor := utils.GetActor(c)
	if actor == nil {
		return
	}

	query := &kpiTicketsQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.SendError(c, fmt.Errorf("%w: %v", models.ErrInvalidInput, err))
		return
	}

	from, to, err := parseRange(query.From, query.To)
	if err != nil {
		response.SendError(c, err)
		return
	}

	filter, err := buildFilter(c, actor, realmID, from, to, "")
	if err != nil {
		response.SendError(c, err)
		return
	}

	kpiQuery := models.StatisticsKpiQuery{
		Filter:  filter,
		CardKey: models.KpiCardKey(query.CardKey),
		Limit:   query.Limit,
		Offset:  query.Offset,
	}

	data, total, err := h.service.GetKpiTickets(c.Request.Context(), kpiQuery)
	if err != nil {
		response.SendError(c, err)
		return
	}
	response.SendData(c, data, total)
}
