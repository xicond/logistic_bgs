package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"logistic_bgs/apps/server/dtos"
	"logistic_bgs/apps/server/models"
	"logistic_bgs/apps/server/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockClientService struct {
	listFn          func(ctx context.Context, filter services.ClientFilter) (*services.ClientPagination, error)
	listReferenceFn func(ctx context.Context, filter dtos.ClientReferenceFilter) (*dtos.ClientReferenceResult, error)
	getByIDFn       func(ctx context.Context, id uint) (*models.Client, error)
	createFn        func(ctx context.Context, client *models.Client) error
	updateFn        func(ctx context.Context, id uint, updates map[string]any, modifiedBy string) (*models.Client, error)
	deleteFn        func(ctx context.Context, id uint, deletedBy string) error
}

func (m *mockClientService) List(ctx context.Context, filter services.ClientFilter) (*services.ClientPagination, error) {
	if m.listFn != nil {
		return m.listFn(ctx, filter)
	}
	return &services.ClientPagination{Data: []models.Client{}, Page: 1, Limit: 10}, nil
}

func (m *mockClientService) ListReference(ctx context.Context, filter dtos.ClientReferenceFilter) (*dtos.ClientReferenceResult, error) {
	if m.listReferenceFn != nil {
		return m.listReferenceFn(ctx, filter)
	}
	return &dtos.ClientReferenceResult{Items: []dtos.ClientReferenceItem{}, Page: 1, Limit: 20}, nil
}

func (m *mockClientService) GetByID(ctx context.Context, id uint) (*models.Client, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return &models.Client{ClientID: id, Nama: "PT Mock"}, nil
}

func (m *mockClientService) Create(ctx context.Context, client *models.Client) error {
	if m.createFn != nil {
		return m.createFn(ctx, client)
	}
	client.ClientID = 1
	return nil
}

func (m *mockClientService) Update(ctx context.Context, id uint, updates map[string]any, modifiedBy string) (*models.Client, error) {
	if m.updateFn != nil {
		return m.updateFn(ctx, id, updates, modifiedBy)
	}
	return &models.Client{ClientID: id, Nama: "PT Updated", ModifiedBy: modifiedBy}, nil
}

func (m *mockClientService) Delete(ctx context.Context, id uint, deletedBy string) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id, deletedBy)
	}
	return nil
}

func (m *mockClientService) ExtractClientsFromExcel(_ []byte) ([]string, error) {
	return nil, nil
}

func (m *mockClientService) SeedClientsFromExcel(_ context.Context, _ []byte, _ string) (int, error) {
	return 0, nil
}

func setupClientTestRouter(svc services.ClientService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewClientHandler(svc)
	r.GET("/api/v1/clients/list", h.ListReference)
	r.GET("/api/v1/clients", h.List)
	r.GET("/api/v1/clients/:id", h.Get)
	r.POST("/api/v1/clients", h.Create)
	r.PATCH("/api/v1/clients/:id", h.Update)
	r.DELETE("/api/v1/clients/:id", h.Delete)
	return r
}

func TestClientHandler_ListReference_ParseUintAndFilters(t *testing.T) {
	var captured dtos.ClientReferenceFilter
	svc := &mockClientService{
		listReferenceFn: func(_ context.Context, filter dtos.ClientReferenceFilter) (*dtos.ClientReferenceResult, error) {
			captured = filter
			return &dtos.ClientReferenceResult{
				Items: []dtos.ClientReferenceItem{{ClientID: 49, Nama: "Pegadaian Galeri Dua Empat, PT"}},
				Total: 1,
				Page:  2,
				Limit: 15,
			}, nil
		},
	}
	r := setupClientTestRouter(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/clients/list?search=Pegadaian&client_id=49&page=2&limit=15", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "Pegadaian", captured.Nama)
	require.NotNil(t, captured.ClientID)
	assert.Equal(t, uint(49), *captured.ClientID)
	assert.Equal(t, 2, captured.Page)
	assert.Equal(t, 15, captured.Limit)

	// Overflow / negative client_id should be ignored safely by ParseUint(..., 10, 32)
	captured = dtos.ClientReferenceFilter{}
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/clients/list?client_id=99999999999999999999", nil)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	require.Equal(t, http.StatusOK, w2.Code)
	assert.Nil(t, captured.ClientID)
}

func TestClientHandler_Get_And_Create(t *testing.T) {
	svc := &mockClientService{
		getByIDFn: func(_ context.Context, id uint) (*models.Client, error) {
			if id == 999 {
				return nil, services.ErrClientNotFound
			}
			return &models.Client{ClientID: id, Nama: "PT Test"}, nil
		},
		createFn: func(_ context.Context, c *models.Client) error {
			if c.Nama == "Duplicate" {
				return services.ErrInvalidClientData
			}
			c.ClientID = 10
			return nil
		},
	}
	r := setupClientTestRouter(svc)

	// Invalid ID -> 400
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/clients/abc", nil))
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// Not found -> 404
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/clients/999", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)

	// Valid Get -> 200
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/clients/5", nil))
	assert.Equal(t, http.StatusOK, w.Code)

	// Create missing required fields -> 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/clients", bytes.NewBufferString(`{}`)))
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// Create duplicate -> 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/clients", bytes.NewBufferString(`{"nama":"Duplicate","kurs":"kmk"}`)))
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// Create valid -> 201
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/clients", bytes.NewBufferString(`{"nama":"PT Valid","kurs":"kmk","npwp":""}`)))
	assert.Equal(t, http.StatusCreated, w.Code)
}

func TestClientHandler_Update_And_Delete(t *testing.T) {
	var updatedFields map[string]any
	svc := &mockClientService{
		updateFn: func(_ context.Context, id uint, updates map[string]any, _ string) (*models.Client, error) {
			if id == 404 {
				return nil, services.ErrClientNotFound
			}
			updatedFields = updates
			return &models.Client{ClientID: id, Nama: "Pegadaian Galeri Dua Empat, PT"}, nil
		},
		deleteFn: func(_ context.Context, id uint, _ string) error {
			if id == 500 {
				return errors.New("db failure")
			}
			return nil
		},
	}
	r := setupClientTestRouter(svc)

	// Update with empty npwp & bill_to_name -> 200
	body := `{"nama":"Pegadaian Galeri Dua Empat, PT","bill_to_name":"Pegadaian Galeri Dua Empat, PT","npwp":"","kurs":"kmk","weight_type":"net"}`
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/api/v1/clients/49", bytes.NewBufferString(body)))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "", updatedFields["npwp"])

	// Update not found -> 404
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/api/v1/clients/404", bytes.NewBufferString(body)))
	assert.Equal(t, http.StatusNotFound, w.Code)

	// Delete error -> 500
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/clients/500", nil))
	assert.Equal(t, http.StatusInternalServerError, w.Code)

	// Delete success -> 200
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/clients/49", nil))
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, true, resp["success"])
}
