package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"logistic_bgs/apps/server/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestParseProformaQueryFilter_InvoiceStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name          string
		queryURL      string
		expectedStatus string
		expectedView   string
	}{
		{
			name:          "parse uninvoiced status",
			queryURL:      "/api/v1/proforma/report?client_name=TestClient&start_date=2026-06-01&due_date=2026-06-30&invoice_status=uninvoiced&view_mode=usd",
			expectedStatus: "uninvoiced",
			expectedView:   "usd",
		},
		{
			name:          "parse invoiced status",
			queryURL:      "/api/v1/proforma/report?client_name=TestClient&start_date=2026-06-01&due_date=2026-06-30&invoice_status=invoiced",
			expectedStatus: "invoiced",
			expectedView:   "",
		},
		{
			name:          "parse all status",
			queryURL:      "/api/v1/proforma/report?client_name=TestClient&start_date=2026-06-01&due_date=2026-06-30&invoice_status=all",
			expectedStatus: "all",
			expectedView:   "",
		},
		{
			name:          "empty invoice_status defaults to empty",
			queryURL:      "/api/v1/proforma/report?client_name=TestClient&start_date=2026-06-01&due_date=2026-06-30",
			expectedStatus: "",
			expectedView:   "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			req, _ := http.NewRequest(http.MethodGet, tc.queryURL, nil)
			c.Request = req

			var filter models.ProformaFilter
			parseProformaQueryFilter(c, &filter)

			assert.Equal(t, tc.expectedStatus, filter.InvoiceStatus)
			assert.Equal(t, tc.expectedView, filter.ViewMode)
			assert.Equal(t, "TestClient", filter.ClientName)
			assert.Equal(t, "2026-06-01", filter.StartDate)
			assert.Equal(t, "2026-06-30", filter.DueDate)
		})
	}
}
