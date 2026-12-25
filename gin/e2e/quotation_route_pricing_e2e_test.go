package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	authDatabase "logistic_bgs/apps/auth/database"
	authModels "logistic_bgs/apps/auth/models"
	serverDatabase "logistic_bgs/apps/server/database"
	serverModels "logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/jwt"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestE2E_QuotationRoutesAndPricingsLifecycle(t *testing.T) {
	cfg := config.LoadTestConfig()
	if cfg.DBDriver == "sqlite" {
		cfg.DBName = filepath.Join(t.TempDir(), "e2e_quotation_subresource.db")
	}

	dbInstance, err := database.Connect(cfg)
	require.NoError(t, err)
	require.NoError(t, authDatabase.AutoMigrate(context.Background(), dbInstance))
	require.NoError(t, serverDatabase.AutoMigrate(context.Background(), dbInstance, cfg.DBDriver))

	jwtService, err := jwt.NewJWTService(cfg)
	require.NoError(t, err)

	engine := SetupRouter(cfg, dbInstance, jwtService, nil)
	ts := httptest.NewServer(engine)
	defer ts.Close()

	var adminUser authModels.User
	require.NoError(t, dbInstance.DB.First(&adminUser, "username = ?", "admin").Error)
	tokPair, err := jwtService.GenerateTokenPair(&adminUser)
	require.NoError(t, err)
	token := tokPair.AccessToken
	client := newGatewayTestClient(jwtService)

	doReq := func(method, url string, payload any) *http.Response {
		t.Helper()
		var body bytes.Buffer
		if payload != nil {
			require.NoError(t, json.NewEncoder(&body).Encode(payload))
		}
		req, reqErr := http.NewRequest(method, url, &body)
		require.NoError(t, reqErr)
		req.Header.Set("Authorization", "Bearer "+token)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, doErr := client.Do(req)
		require.NoError(t, doErr)
		return resp
	}

	// Create parent Draft quotation
	q := serverModels.Quotation{
		ClientName:     "PT E2E SubResource Client",
		QuotationNo:    "QT-E2E-SUB-001",
		ShippingMethod: "Air Domestic",
		Status:         serverModels.QuotationStatusDraft,
	}
	require.NoError(t, dbInstance.DB.Create(&q).Error)
	baseURL := fmt.Sprintf("%s/api/v1/quotations/%d/routes", ts.URL, q.QuotationID)

	// 1. POST route validation error (400)
	resp := doReq(http.MethodPost, baseURL, map[string]any{"route_name": ""})
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	_ = resp.Body.Close()

	// 2. POST route (201)
	resp = doReq(http.MethodPost, baseURL, map[string]any{
		"route_name":       "Jakarta - Surabaya",
		"route_type":       "domestic",
		"origin_name":      "Jakarta",
		"destination_name": "Surabaya",
		"carrier_code":     "GA",
	})
	assert.Equal(t, http.StatusCreated, resp.StatusCode)
	var routeRes struct {
		Status bool                        `json:"status"`
		Data   serverModels.QuotationRoute `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&routeRes))
	_ = resp.Body.Close()
	assert.True(t, routeRes.Status)
	routeID := routeRes.Data.RouteID
	require.NotZero(t, routeID)

	// 3. GET routes (200)
	resp = doReq(http.MethodGet, baseURL, nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var listRoutesRes struct {
		Data []serverModels.QuotationRoute `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&listRoutesRes))
	_ = resp.Body.Close()
	assert.Len(t, listRoutesRes.Data, 1)

	// 4. PATCH route in-place (200, keeps route_id)
	routeURL := fmt.Sprintf("%s/%d", baseURL, routeID)
	resp = doReq(http.MethodPatch, routeURL, map[string]any{
		"route_name":       "Jakarta - Surabaya Express",
		"route_type":       "domestic",
		"origin_name":      "Jakarta",
		"destination_name": "Surabaya",
		"carrier_code":     "SQ",
	})
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&routeRes))
	_ = resp.Body.Close()
	assert.Equal(t, routeID, routeRes.Data.RouteID)
	assert.Equal(t, "Jakarta - Surabaya Express", routeRes.Data.RouteName)

	// 5. POST pricing validation error (400: missing charge_name)
	pricingsURL := routeURL + "/pricings"
	resp = doReq(http.MethodPost, pricingsURL, map[string]any{"charge_denom": "IDR"})
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	_ = resp.Body.Close()

	// 6. POST pricing (201)
	resp = doReq(http.MethodPost, pricingsURL, map[string]any{
		"charge_name":   "Base Charge",
		"charge_denom":  "IDR",
		"charge_matrix": "per_shipment",
		"rate_amount":   1000000,
	})
	assert.Equal(t, http.StatusCreated, resp.StatusCode)
	var itemRes struct {
		Status bool                              `json:"status"`
		Data   serverModels.QuotationPricingItem `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&itemRes))
	_ = resp.Body.Close()
	itemID := itemRes.Data.ItemID
	require.NotZero(t, itemID)

	// 7. GET pricings (200)
	resp = doReq(http.MethodGet, pricingsURL, nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var listItemsRes struct {
		Data []serverModels.QuotationPricingItem `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&listItemsRes))
	_ = resp.Body.Close()
	assert.Len(t, listItemsRes.Data, 1)

	// 8. PATCH pricing in-place (200, keeps item_id)
	itemURL := fmt.Sprintf("%s/%d", pricingsURL, itemID)
	resp = doReq(http.MethodPatch, itemURL, map[string]any{
		"charge_name":   "Base Charge Updated",
		"charge_denom":  "IDR",
		"charge_matrix": "per_shipment",
		"rate_amount":   1250000,
	})
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&itemRes))
	_ = resp.Body.Close()
	assert.Equal(t, itemID, itemRes.Data.ItemID)
	assert.Equal(t, "Base Charge Updated", itemRes.Data.ChargeName)

	// 9. DELETE pricing (200)
	resp = doReq(http.MethodDelete, itemURL, nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	// 10. DELETE route blocked with non-blocking warning when referenced by invoice_details
	inv := serverModels.Invoice{InvoiceNumber: "INV-E2E-SUB-001", Period: "Des 2026", BillTo: "PT E2E", Charges: []byte("{}")}
	require.NoError(t, dbInstance.DB.Create(&inv).Error)
	rid := routeID
	detail := serverModels.InvoiceDetail{InvoiceID: inv.ID, InstructionNo: "INS-E2E-1", QuotationRouteID: &rid, Charges: []byte("{}")}
	require.NoError(t, dbInstance.DB.Create(&detail).Error)

	resp = doReq(http.MethodDelete, routeURL, nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var delWarnRes struct {
		Data struct {
			Deleted bool   `json:"deleted"`
			Warning string `json:"warning"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&delWarnRes))
	_ = resp.Body.Close()
	assert.False(t, delWarnRes.Data.Deleted)
	assert.Contains(t, delWarnRes.Data.Warning, "still referenced")

	// 11. Remove invoice_detail ref and DELETE route succeeds
	require.NoError(t, dbInstance.DB.Unscoped().Delete(&detail).Error)
	resp = doReq(http.MethodDelete, routeURL, nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&delWarnRes))
	_ = resp.Body.Close()
	assert.True(t, delWarnRes.Data.Deleted)
}
