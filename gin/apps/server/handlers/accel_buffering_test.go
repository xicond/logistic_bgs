package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"logistic_bgs/apps/server/models"
	"logistic_bgs/apps/server/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

type mockQuotationServiceForBufferingTest struct {
	services.QuotationService
}

func (m *mockQuotationServiceForBufferingTest) List(ctx context.Context, filter models.QuotationFilter) (*models.QuotationPagination, error) {
	return &models.QuotationPagination{
		Data:  []models.Quotation{},
		Total: 0,
	}, nil
}

func (m *mockQuotationServiceForBufferingTest) GenerateExcelTemplate() ([]byte, string, error) {
	return []byte("dummy-template-bytes"), "template.xlsx", nil
}

func (m *mockQuotationServiceForBufferingTest) ExportExcel(ctx context.Context, id uint) ([]byte, string, error) {
	return []byte("dummy-excel-bytes"), "quotation.xlsx", nil
}

type mockProformaServiceForBufferingTest struct {
	services.ProformaService
}

func (m *mockProformaServiceForBufferingTest) GenerateExcel(ctx context.Context, filter models.ProformaFilter) ([]byte, string, error) {
	return []byte("dummy-proforma-excel"), "proforma.xlsx", nil
}

func (m *mockProformaServiceForBufferingTest) FilterBillTo(ctx context.Context, startDate, endDate string) ([]string, error) {
	return []string{"Client A"}, nil
}

func TestXAccelBuffering_NonExportEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("Ping endpoint sets X-Accel-Buffering: no", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req, _ := http.NewRequest(http.MethodGet, "/api/ping", nil)
		c.Request = req

		Ping(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "no", w.Header().Get("X-Accel-Buffering"))
	})

	t.Run("Quotation List sets X-Accel-Buffering: no", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req, _ := http.NewRequest(http.MethodGet, "/api/v1/quotations", nil)
		c.Request = req

		handler := NewQuotationHandler(&mockQuotationServiceForBufferingTest{})
		handler.List(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "no", w.Header().Get("X-Accel-Buffering"))
	})

	t.Run("Proforma FilterBillTo sets X-Accel-Buffering: no", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req, _ := http.NewRequest(http.MethodGet, "/api/v1/proforma/filter-billto", nil)
		c.Request = req

		handler := NewProformaHandler(&mockProformaServiceForBufferingTest{})
		handler.FilterBillTo(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "no", w.Header().Get("X-Accel-Buffering"))
	})
}

func TestXAccelBuffering_ExportExcelEndpointsExcluded(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("Quotation ExportTemplate does NOT set X-Accel-Buffering", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req, _ := http.NewRequest(http.MethodGet, "/api/v1/quotations/xls-template", nil)
		c.Request = req

		handler := NewQuotationHandler(&mockQuotationServiceForBufferingTest{})
		handler.ExportTemplate(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Empty(t, w.Header().Get("X-Accel-Buffering"))
		assert.Equal(t, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", w.Header().Get("Content-Type"))
	})

	t.Run("Quotation ExportExcel does NOT set X-Accel-Buffering", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req, _ := http.NewRequest(http.MethodGet, "/api/v1/quotations/1/xlsx", nil)
		c.Request = req
		c.Params = gin.Params{{Key: "id", Value: "1"}}

		handler := NewQuotationHandler(&mockQuotationServiceForBufferingTest{})
		handler.ExportExcel(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Empty(t, w.Header().Get("X-Accel-Buffering"))
		assert.Equal(t, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", w.Header().Get("Content-Type"))
	})

	t.Run("Proforma Report does NOT set X-Accel-Buffering", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req, _ := http.NewRequest(http.MethodGet, "/api/v1/proforma/report?start_date=2026-06-01&due_date=2026-06-30", nil)
		c.Request = req

		handler := NewProformaHandler(&mockProformaServiceForBufferingTest{})
		handler.Report(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Empty(t, w.Header().Get("X-Accel-Buffering"))
		assert.Equal(t, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", w.Header().Get("Content-Type"))
	})
}
