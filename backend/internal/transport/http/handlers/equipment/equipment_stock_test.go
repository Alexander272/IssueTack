package equipment

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Alexander272/IssueTrack/backend/internal/constants"
	"github.com/Alexander272/IssueTrack/backend/internal/models"
	equipment "github.com/Alexander272/IssueTrack/backend/internal/services/equipment"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeStockService перехватывает только новые методы: остальной большой
// интерфейс встраивается, чтобы тест не зависел от его эволюции.
type fakeStockService struct {
	equipment.Equipment

	createDTO  *models.CreateQuantityEquipmentDTO
	addDTO     *models.AddQuantityDTO
	writeDTO   *models.WriteOffQuantityDTO
	stockRealm uuid.UUID
	stockID    uuid.UUID
}

func (f *fakeStockService) CreateQuantity(_ context.Context, dto *models.CreateQuantityEquipmentDTO) (*models.QuantityCreateResult, error) {
	f.createDTO = dto
	return &models.QuantityCreateResult{
		Equipment: &models.Equipment{ID: uuid.New(), Quantity: "12.500", QuantityTracked: true},
		Merged:    false,
	}, nil
}

func (f *fakeStockService) AddQuantity(_ context.Context, dto *models.AddQuantityDTO) (*models.Equipment, error) {
	f.addDTO = dto
	return &models.Equipment{ID: dto.ID, Quantity: "13.500", QuantityTracked: true}, nil
}

func (f *fakeStockService) WriteOffQuantity(_ context.Context, dto *models.WriteOffQuantityDTO) (*models.Equipment, error) {
	f.writeDTO = dto
	return &models.Equipment{ID: dto.ID, Quantity: "12.500", QuantityTracked: true}, nil
}

func (f *fakeStockService) GetStock(_ context.Context, realmID, id uuid.UUID) (*models.EquipmentStock, error) {
	f.stockRealm, f.stockID = realmID, id
	return &models.EquipmentStock{
		EquipmentID: id, Quantity: "12.500", Unit: models.EquipmentUnitPiece,
		Movements: []*models.EquipmentStockMovement{},
	}, nil
}

func stockRouter(service *fakeStockService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := &Handler{service: service}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(constants.CtxRealm, "c3d4e5f6-1111-4222-8333-444455556666")
		c.Set(constants.CtxUser, models.User{ID: uuid.MustParse("d4e5f6a7-2222-4333-8444-555566667777")})
		c.Next()
	})
	read := router.Group("/equipment")
	write := router.Group("/equipment")
	registerStock(read, write, h)
	return router
}

func TestStockHandlers_PassRealmAndActorToService(t *testing.T) {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		require.NoError(t, v.RegisterValidation("enum", models.UniversalEnumValidator))
	}
	realmID := uuid.MustParse("c3d4e5f6-1111-4222-8333-444455556666")
	actorID := uuid.MustParse("d4e5f6a7-2222-4333-8444-555566667777")
	id := uuid.MustParse("aa11bb22-3333-4444-8555-666677778888")
	typeID := uuid.MustParse("bb22cc33-4444-5555-9666-777788889999")

	t.Run("create", func(t *testing.T) {
		service := &fakeStockService{}
		w := httptest.NewRecorder()
		body := []byte(`{"typeId":"` + typeID.String() + `","name":"Картридж","quantity":"12.500"}`)
		req := httptest.NewRequest(http.MethodPost, "/equipment/quantity", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		stockRouter(service).ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.NotNil(t, service.createDTO)
		assert.Equal(t, realmID, service.createDTO.RealmID)
		require.NotNil(t, service.createDTO.Actor)
		assert.Equal(t, actorID, service.createDTO.Actor.ID)
		assert.Contains(t, w.Body.String(), `"data":{"equipment":`)
		assert.Contains(t, w.Body.String(), `"merged":false`)
	})

	t.Run("add", func(t *testing.T) {
		service := &fakeStockService{}
		w := httptest.NewRecorder()
		body := []byte(`{"quantity":"1","reason":"поступление"}`)
		req := httptest.NewRequest(http.MethodPost, "/equipment/"+id.String()+"/stock/add", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		stockRouter(service).ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.NotNil(t, service.addDTO)
		assert.Equal(t, id, service.addDTO.ID)
		assert.Equal(t, realmID, service.addDTO.RealmID)
		assert.Equal(t, actorID, service.addDTO.Actor.ID)
		assert.Contains(t, w.Body.String(), `"data":`)
	})

	t.Run("write off", func(t *testing.T) {
		service := &fakeStockService{}
		w := httptest.NewRecorder()
		body := []byte(`{"quantity":"1","reason":"израсходовано"}`)
		req := httptest.NewRequest(http.MethodPost, "/equipment/"+id.String()+"/stock/write-off", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		stockRouter(service).ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.NotNil(t, service.writeDTO)
		assert.Equal(t, "израсходовано", service.writeDTO.Reason)
		assert.Equal(t, realmID, service.writeDTO.RealmID)
		assert.Equal(t, actorID, service.writeDTO.Actor.ID)
	})

	t.Run("movements", func(t *testing.T) {
		service := &fakeStockService{}
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/equipment/"+id.String()+"/stock", nil)
		stockRouter(service).ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, realmID, service.stockRealm)
		assert.Equal(t, id, service.stockID)
		assert.Contains(t, w.Body.String(), `"movements":[]`)
	})
}

func TestStockDTO_BindRequiredFields(t *testing.T) {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		require.NoError(t, v.RegisterValidation("enum", models.UniversalEnumValidator))
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/quantity", func(c *gin.Context) {
		dto := &models.CreateQuantityEquipmentDTO{}
		if err := c.ShouldBindJSON(dto); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, dto)
	})

	for _, body := range []string{
		`{"name":"Картридж","quantity":"1"}`,
		`{"typeId":"bb22cc33-4444-5555-9666-777788889999","quantity":"1"}`,
		`{"typeId":"bb22cc33-4444-5555-9666-777788889999","name":"Картридж"}`,
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/quantity", bytes.NewReader([]byte(body)))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code, body)
	}
}
