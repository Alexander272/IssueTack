package equipment

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/models"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEquipmentActsFilter_BindUUIDParams защищает биндинг uuid-полей фильтра
// актов из query-параметров: без тега parser Gin отвечает 400 на любой непустой
// equipmentId/kitId («is not valid value for uuid.UUID»), и вкладка «Акты»
// падала бы на каждом открытии единицы.
func TestEquipmentActsFilter_BindUUIDParams(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/bind", func(c *gin.Context) {
		filter := &models.EquipmentActsFilter{}
		if err := c.ShouldBindQuery(filter); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, filter)
	})

	const equipmentUUID = "0f3d4a5b-1111-4222-8333-444455556666"
	const kitUUID = "1f4e5a6b-2222-4333-8444-555566667777"

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/bind?equipmentId="+equipmentUUID+"&kitId="+kitUUID+"&limit=50", nil)
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var got models.EquipmentActsFilter
	require.NoError(t, json.NewDecoder(w.Body).Decode(&got))
	require.NotNil(t, got.EquipmentID)
	require.NotNil(t, got.KitID)
	assert.Equal(t, uuid.MustParse(equipmentUUID), *got.EquipmentID)
	assert.Equal(t, uuid.MustParse(kitUUID), *got.KitID)
	assert.Equal(t, 50, got.Limit)
}

// TestEquipmentFilter_BindUUIDParams — тот же регресс для фильтра списка: селектор
// «Место» шлёт siteId и locationId вместе. Без parser=encoding.TextUnmarshaler
// Gin отвечал бы 400 на непустой uuid, и фильтр был бы недостижим.
func TestEquipmentFilter_BindUUIDParams(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// enum-валидатор регистрирует приложение (handler.go); здесь его нет.
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		require.NoError(t, v.RegisterValidation("enum", models.UniversalEnumValidator))
	}

	router := gin.New()
	router.GET("/bind", func(c *gin.Context) {
		filter := &models.EquipmentFilter{}
		if err := c.ShouldBindQuery(filter); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, filter)
	})

	const siteUUID = "2f5d6a7c-3333-4444-8555-666677778888"
	const locationUUID = "3e6c7b8d-4444-5555-9666-777788889999"

	w := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodGet,
		"/bind?siteId="+siteUUID+"&locationId="+locationUUID+"&limit=50",
		nil,
	)
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var got models.EquipmentFilter
	require.NoError(t, json.NewDecoder(w.Body).Decode(&got))
	require.NotNil(t, got.SiteID)
	require.NotNil(t, got.LocationID)
	assert.Equal(t, uuid.MustParse(siteUUID), *got.SiteID)
	assert.Equal(t, uuid.MustParse(locationUUID), *got.LocationID)
	assert.Equal(t, 50, got.Limit)
}

// TestEquipmentFilter_BindListParams фиксирует мультиселекты тулбара. RTK Query
// сериализует массивы запятыми, поэтому у полей стоит collection_format:"csv";
// Places приходит JSON-строкой и разбирается хендлером отдельно.
func TestEquipmentFilter_BindListParams(t *testing.T) {
	gin.SetMode(gin.TestMode)

	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		require.NoError(t, v.RegisterValidation("enum", models.UniversalEnumValidator))
	}

	router := gin.New()
	router.GET("/bind", func(c *gin.Context) {
		filter, err := bindEquipmentFilter(c)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, filter)
	})

	const typeA = "4f5a6b7c-5555-4666-9777-888899990000"
	const typeB = "5f6b7c8d-6666-4777-a888-999900001111"
	const holder = "6f7c8d9e-7777-4888-b999-aaaa00112233"
	const site = "7f8d9eaf-8888-4999-caaa-bbbb11223344"
	const location = "8f9eafb0-9999-4aaa-bbbb-cccc22334455"

	places := fmt.Sprintf(
		`[{"siteId":"%s","locationId":null},{"siteId":"%s","locationId":"%s"}]`,
		site, site, location,
	)
	query := url.Values{}
	query.Set("typeIds", strings.Join([]string{typeA, typeB}, ","))
	query.Set("statuses", "in_stock,written_off")
	query.Set("holderIds", holder)
	query.Set("places", places)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bind?"+query.Encode(), nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var got models.EquipmentFilter
	require.NoError(t, json.NewDecoder(w.Body).Decode(&got))
	assert.Equal(t, []uuid.UUID{uuid.MustParse(typeA), uuid.MustParse(typeB)}, got.TypeIDs)
	assert.Equal(t, []models.EquipmentStatus{models.EquipmentStatusInStock, models.EquipmentStatusWrittenOff}, got.Statuses)
	assert.Equal(t, []uuid.UUID{uuid.MustParse(holder)}, got.HolderIDs)
	require.Len(t, got.Places, 2)
	assert.Equal(t, uuid.MustParse(site), got.Places[0].SiteID)
	assert.Nil(t, got.Places[0].LocationID)
	assert.Equal(t, uuid.MustParse(site), got.Places[1].SiteID)
	require.NotNil(t, got.Places[1].LocationID)
	assert.Equal(t, uuid.MustParse(location), *got.Places[1].LocationID)
}
