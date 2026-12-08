package handlers

import (
	"bytes"
	"context"
	"errors"
	"io"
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

type mockActivityService struct {
	listFn   func(ctx context.Context, filter dtos.ActivityFilter) (*models.ActivityPagination, error)
	getFn    func(ctx context.Context, id uint) (*models.Activity, error)
	createFn func(ctx context.Context, req *dtos.ActivityRequest, createdBy string) (*models.Activity, error)
	updateFn func(ctx context.Context, id uint, req *dtos.ActivityRequest, modifiedBy string) (*models.Activity, error)
	deleteFn func(ctx context.Context, id uint, deletedBy string) error
}

func (m *mockActivityService) List(ctx context.Context, filter dtos.ActivityFilter) (*models.ActivityPagination, error) {
	if m.listFn != nil {
		return m.listFn(ctx, filter)
	}
	return &models.ActivityPagination{Data: []models.Activity{}, Page: 1, Limit: 10}, nil
}

func (m *mockActivityService) GetByID(ctx context.Context, id uint) (*models.Activity, error) {
	if m.getFn != nil {
		return m.getFn(ctx, id)
	}
	return &models.Activity{ID: id, InstructionNo: "INS-001"}, nil
}

func (m *mockActivityService) Create(ctx context.Context, req *dtos.ActivityRequest, createdBy string) (*models.Activity, error) {
	if m.createFn != nil {
		return m.createFn(ctx, req, createdBy)
	}
	return &models.Activity{ID: 1, InstructionNo: *req.InstructionNo}, nil
}

func (m *mockActivityService) Update(ctx context.Context, id uint, req *dtos.ActivityRequest, modifiedBy string) (*models.Activity, error) {
	if m.updateFn != nil {
		return m.updateFn(ctx, id, req, modifiedBy)
	}
	return &models.Activity{ID: id, InstructionNo: "INS-001"}, nil
}

func (m *mockActivityService) Delete(ctx context.Context, id uint, deletedBy string) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id, deletedBy)
	}
	return nil
}

func (m *mockActivityService) ImportExcel(_ context.Context, _ io.Reader, _ string, _ string) (*models.ActivityImportResult, error) {
	return &models.ActivityImportResult{}, nil
}

func setupActivityTestRouter(svc services.ActivityService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewActivityHandler(svc)
	r.GET("/api/v1/activities", h.List)
	r.GET("/api/v1/activities/:id", h.Get)
	r.POST("/api/v1/activities", h.Create)
	r.PATCH("/api/v1/activities/:id", h.Update)
	r.DELETE("/api/v1/activities/:id", h.Delete)
	return r
}

func TestActivityHandler_List_And_Get(t *testing.T) {
	var capturedFilter dtos.ActivityFilter
	svc := &mockActivityService{
		listFn: func(_ context.Context, filter dtos.ActivityFilter) (*models.ActivityPagination, error) {
			capturedFilter = filter
			return &models.ActivityPagination{
				Data: []models.Activity{{ID: 1, InstructionNo: "CGO01261012089"}},
				Total: 1,
				Page:  1,
				Limit: 10,
			}, nil
		},
		getFn: func(_ context.Context, id uint) (*models.Activity, error) {
			if id == 999 {
				return nil, services.ErrActivityNotFound
			}
			return &models.Activity{ID: id, InstructionNo: "CGO01261012089"}, nil
		},
	}
	r := setupActivityTestRouter(svc)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/activities?client=CIMB&instruction_no=CGO&page=1&limit=10", nil))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "CIMB", capturedFilter.Client)
	assert.Equal(t, "CGO", capturedFilter.InstructionNo)

	// Invalid ID -> 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/activities/invalid", nil))
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// Not found -> 404
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/activities/999", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)

	// Found -> 200
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/activities/1", nil))
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestActivityHandler_Create_Update_Delete(t *testing.T) {
	svc := &mockActivityService{
		createFn: func(_ context.Context, req *dtos.ActivityRequest, _ string) (*models.Activity, error) {
			if *req.InstructionNo == "DUP-001" {
				return nil, services.ErrInstructionNoTaken
			}
			return &models.Activity{ID: 7, InstructionNo: *req.InstructionNo}, nil
		},
		updateFn: func(_ context.Context, id uint, _ *dtos.ActivityRequest, _ string) (*models.Activity, error) {
			if id == 404 {
				return nil, services.ErrActivityNotFound
			}
			return &models.Activity{ID: id, InstructionNo: "INS-UPDATED"}, nil
		},
		deleteFn: func(_ context.Context, id uint, _ string) error {
			if id == 500 {
				return errors.New("unexpected delete error")
			}
			return nil
		},
	}
	r := setupActivityTestRouter(svc)

	// Create missing required fields -> 400
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/activities", bytes.NewBufferString(`{}`)))
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// Create duplicate instruction_no -> 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/activities", bytes.NewBufferString(`{"client":"PT Test","instruction_no":"DUP-001"}`)))
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// Create valid -> 201
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/activities", bytes.NewBufferString(`{"client":"PT Test","instruction_no":"INS-NEW-001"}`)))
	assert.Equal(t, http.StatusCreated, w.Code)

	// Update not found -> 404
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/api/v1/activities/404", bytes.NewBufferString(`{"client":"PT Test"}`)))
	assert.Equal(t, http.StatusNotFound, w.Code)

	// Update valid -> 200
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/api/v1/activities/7", bytes.NewBufferString(`{"client":"PT Test"}`)))
	assert.Equal(t, http.StatusOK, w.Code)

	// Delete failure -> 500
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/activities/500", nil))
	assert.Equal(t, http.StatusInternalServerError, w.Code)

	// Delete success -> 200
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/activities/7", nil))
	assert.Equal(t, http.StatusOK, w.Code)
}
