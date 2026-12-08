package handlers

import (
	"bytes"
	"context"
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

type mockInvoiceService struct {
	generateFn func(ctx context.Context, req dtos.GenerateInvoiceRequest, username string) (*models.Invoice, error)
	listFn     func(ctx context.Context, filter dtos.InvoiceFilter) (*models.InvoicePagination, error)
	getByIDFn  func(ctx context.Context, id uint) (*models.Invoice, error)
	deleteFn   func(ctx context.Context, id uint, username string) error
}

func (m *mockInvoiceService) GenerateFromProforma(ctx context.Context, req dtos.GenerateInvoiceRequest, username string) (*models.Invoice, error) {
	if m.generateFn != nil {
		return m.generateFn(ctx, req, username)
	}
	return &models.Invoice{ID: 1, InvoiceNumber: req.InvoiceNumber}, nil
}

func (m *mockInvoiceService) List(ctx context.Context, filter dtos.InvoiceFilter) (*models.InvoicePagination, error) {
	if m.listFn != nil {
		return m.listFn(ctx, filter)
	}
	return &models.InvoicePagination{Data: []models.Invoice{}, Page: 1, Limit: 20}, nil
}

func (m *mockInvoiceService) GetByID(ctx context.Context, id uint) (*models.Invoice, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return &models.Invoice{ID: id, InvoiceNumber: "INV/2026/10/001"}, nil
}

func (m *mockInvoiceService) Delete(ctx context.Context, id uint, username string) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id, username)
	}
	return nil
}

func setupInvoiceTestRouter(svc services.InvoiceService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewInvoiceHandler(svc)
	r.POST("/api/v1/invoices", h.Create)
	r.GET("/api/v1/invoices", h.List)
	r.GET("/api/v1/invoices/:id", h.Get)
	r.DELETE("/api/v1/invoices/:id", h.Delete)
	return r
}

func TestInvoiceHandler_Create_ValidationAndErrors(t *testing.T) {
	svc := &mockInvoiceService{
		generateFn: func(_ context.Context, req dtos.GenerateInvoiceRequest, _ string) (*models.Invoice, error) {
			switch req.InvoiceNumber {
			case "INV-DUP":
				return nil, services.ErrInvoiceNumberExists
			case "INV-EMPTY":
				return nil, services.ErrInvoiceNoActivities
			case "INV-NEG":
				return nil, services.ErrInvoiceNegativeGrandTotal
			default:
				return &models.Invoice{ID: 12, InvoiceNumber: req.InvoiceNumber, GrandTotal: 5000000}, nil
			}
		},
	}
	r := setupInvoiceTestRouter(svc)

	// Invalid JSON -> 400
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/invoices", bytes.NewBufferString(`{invalid`)))
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// Missing required fields -> 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/invoices", bytes.NewBufferString(`{}`)))
	assert.Equal(t, http.StatusBadRequest, w.Code)

	basePayload := func(invNo string) string {
		return `{"invoice_number":"` + invNo + `","period":"Oktober 2026","client_name":"PT Test","start_date":"2026-10-01","due_date":"2026-10-31","activity_ids":[1,2]}`
	}

	// Duplicate invoice number -> 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/invoices", bytes.NewBufferString(basePayload("INV-DUP"))))
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// No activities -> 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/invoices", bytes.NewBufferString(basePayload("INV-EMPTY"))))
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// Negative grand total -> 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/invoices", bytes.NewBufferString(basePayload("INV-NEG"))))
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// Success -> 201
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/invoices", bytes.NewBufferString(basePayload("INV/2026/10/001"))))
	require.Equal(t, http.StatusCreated, w.Code)
}

func TestInvoiceHandler_List_Get_Delete(t *testing.T) {
	var capturedFilter dtos.InvoiceFilter
	svc := &mockInvoiceService{
		listFn: func(_ context.Context, filter dtos.InvoiceFilter) (*models.InvoicePagination, error) {
			capturedFilter = filter
			return &models.InvoicePagination{
				Data: []models.Invoice{{ID: 1, InvoiceNumber: "INV/2026/10/001"}},
				Total: 1,
				Page:  1,
				Limit: 20,
			}, nil
		},
		getByIDFn: func(_ context.Context, id uint) (*models.Invoice, error) {
			if id == 404 {
				return nil, services.ErrInvoiceNotFound
			}
			return &models.Invoice{ID: id, InvoiceNumber: "INV/2026/10/001"}, nil
		},
		deleteFn: func(_ context.Context, id uint, _ string) error {
			if id == 404 {
				return services.ErrInvoiceNotFound
			}
			if id == 500 {
				return errors.New("db error")
			}
			return nil
		},
	}
	r := setupInvoiceTestRouter(svc)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/invoices?invoice_number=INV/2026&period=Oktober", nil))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "INV/2026", capturedFilter.InvoiceNumber)
	assert.Equal(t, "Oktober", capturedFilter.Period)

	// Get invalid ID -> 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/invoices/abc", nil))
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// Get not found -> 404
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/invoices/404", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)

	// Get success -> 200
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/invoices/1", nil))
	assert.Equal(t, http.StatusOK, w.Code)

	// Delete not found -> 404
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/invoices/404", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)

	// Delete error -> 500
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/invoices/500", nil))
	assert.Equal(t, http.StatusInternalServerError, w.Code)

	// Delete success -> 200
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/invoices/1", nil))
	assert.Equal(t, http.StatusOK, w.Code)
}
