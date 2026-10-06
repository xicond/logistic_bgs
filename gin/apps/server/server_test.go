package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/handlers"
	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/models"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

func setupTestServerWithDB(t *testing.T) (*gin.Engine, *jwt.JWTService, *database.DBInstance) {
	gin.SetMode(gin.TestMode)

	cfg := config.LoadTestConfig()
	if cfg.DBDriver == "sqlite" {
		cfg.DBName = filepath.Join(t.TempDir(), "test.db")
	}

	dbInstance, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("Failed to initialize test DB: %v", err)
	}

	jwtService, err := jwt.NewJWTService(cfg)
	if err != nil {
		t.Fatalf("Failed to initialize test JWT service: %v", err)
	}

	router := SetupRouter(cfg, dbInstance, jwtService, nil)
	return router, jwtService, dbInstance
}

func setupTestServer(t *testing.T) (*gin.Engine, *jwt.JWTService) {
	r, j, _ := setupTestServerWithDB(t)
	return r, j
}

func TestPingEndpoint(t *testing.T) {
	router, _ := setupTestServer(t)

	// Test root /ping
	req, _ := http.NewRequest(http.MethodGet, "/ping", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200 for /ping, got %d", w.Code)
	}

	var res map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}
	if res["message"] != "pong" {
		t.Errorf("Expected message 'pong', got %s", res["message"])
	}

	// Test /api/ping
	reqApi, _ := http.NewRequest(http.MethodGet, "/api/ping", nil)
	wApi := httptest.NewRecorder()
	router.ServeHTTP(wApi, reqApi)

	if wApi.Code != http.StatusOK {
		t.Errorf("Expected status 200 for /api/ping, got %d", wApi.Code)
	}
	var resApi map[string]string
	if err := json.Unmarshal(wApi.Body.Bytes(), &resApi); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}
	if resApi["message"] != "pong" {
		t.Errorf("Expected message 'pong', got %s", resApi["message"])
	}
}

func TestDynamicBaseURLRouting(t *testing.T) {
	_, jwtService, dbInstance := setupTestServerWithDB(t)

	// Case 1: BASE_URL = /api
	cfg1 := config.LoadTestConfig()
	cfg1.BaseURL = "/api"
	r1 := SetupRouter(cfg1, dbInstance, jwtService, nil)

	w1 := httptest.NewRecorder()
	req1, _ := http.NewRequest(http.MethodGet, "/api/ping", nil)
	r1.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Errorf("Case /api: Expected 200 for /api/ping, got %d", w1.Code)
	}

	// Case 2: BASE_URL = http://localhost:8080/api
	cfg2 := config.LoadTestConfig()
	cfg2.BaseURL = "http://localhost:8080/api"
	r2 := SetupRouter(cfg2, dbInstance, jwtService, nil)

	w2 := httptest.NewRecorder()
	req2, _ := http.NewRequest(http.MethodGet, "/api/ping", nil)
	r2.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Errorf("Case http://localhost:8080/api: Expected 200 for /api/ping, got %d", w2.Code)
	}

	// Case 3: BASE_URL = http://localhost:8080 (root)
	cfg3 := config.LoadTestConfig()
	cfg3.BaseURL = "http://localhost:8080"
	r3 := SetupRouter(cfg3, dbInstance, jwtService, nil)

	w3 := httptest.NewRecorder()
	req3, _ := http.NewRequest(http.MethodGet, "/ping", nil)
	r3.ServeHTTP(w3, req3)
	if w3.Code != http.StatusOK {
		t.Errorf("Case http://localhost:8080: Expected 200 for /ping, got %d", w3.Code)
	}

	// Case 4: BASE_URL = /
	cfg4 := config.LoadTestConfig()
	cfg4.BaseURL = "/"
	r4 := SetupRouter(cfg4, dbInstance, jwtService, nil)

	w4 := httptest.NewRecorder()
	req4, _ := http.NewRequest(http.MethodGet, "/ping", nil)
	r4.ServeHTTP(w4, req4)
	if w4.Code != http.StatusOK {
		t.Errorf("Case /: Expected 200 for /ping, got %d", w4.Code)
	}
}


func TestAuthFlow(t *testing.T) {
	router, _ := setupTestServer(t)

	// 1. Invalid Login
	invalidBody, _ := json.Marshal(map[string]string{
		"username": "wronguser",
		"password": "wrongpassword",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(invalidBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected 401 for invalid login, got %d", w.Code)
	}

	// 2. Successful Login with seeded admin
	validBody, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "password",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(validBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 for valid login, got %d. Body: %s", w.Code, w.Body.String())
	}

	var loginRes struct {
		Success bool                       `json:"success"`
		Data    handlers.LoginResponseData `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &loginRes); err != nil {
		t.Fatalf("Failed to parse login response: %v", err)
	}

	if loginRes.Data.AccessToken == "" || loginRes.Data.RefreshToken == "" {
		t.Fatalf("Expected tokens in login response, got empty")
	}

	if len(loginRes.Data.Permissions) == 0 {
		t.Errorf("Expected RBAC permissions on login, got none")
	}

	if loginRes.Data.User == nil || len(loginRes.Data.User.Permissions) == 0 {
		t.Errorf("Expected RBAC permissions in user DTO, got %v", loginRes.Data.User)
	}

	accessToken := loginRes.Data.AccessToken
	refreshToken := loginRes.Data.RefreshToken

	// 3. Unauthorized access to /api/v1/auth/me without token
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected 401 for unauthorized me request, got %d", w.Code)
	}

	// 4. Authorized access to /api/v1/auth/me with Bearer token
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for me request with token, got %d. Body: %s", w.Code, w.Body.String())
	}

	// 5. Refresh token flow
	refreshBody, _ := json.Marshal(map[string]string{
		"refresh_token": refreshToken,
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewBuffer(refreshBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 for refresh request, got %d. Body: %s", w.Code, w.Body.String())
	}

	var refreshRes struct {
		Success bool                       `json:"success"`
		Data    handlers.LoginResponseData `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &refreshRes); err != nil {
		t.Fatalf("Failed to parse refresh response: %v", err)
	}

	if refreshRes.Data.AccessToken == "" {
		t.Fatalf("Expected new access token from refresh")
	}

	// 6. Logout
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer "+refreshRes.Data.AccessToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for logout, got %d", w.Code)
	}
}

func TestClientCRUD(t *testing.T) {
	router, _ := setupTestServer(t)

	// Step 1: Login to acquire valid Bearer access token
	validLogin, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "password",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(validLogin))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Failed to login as admin: %s", w.Body.String())
	}

	var loginRes struct {
		Data handlers.LoginResponseData `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &loginRes)
	token := loginRes.Data.AccessToken

	// Step 2: Unauthorized request should fail with 401
	unauthReq, _ := http.NewRequest(http.MethodGet, "/api/v1/clients", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, unauthReq)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected 401 for unauthorized client request, got %d", w.Code)
	}

	// Step 3: Validation Error on creation (missing nama, invalid kurs & invalid weight_type)
	invalidClient, _ := json.Marshal(map[string]string{
		"nama":        "",
		"kurs":        "invalid_kurs",
		"weight_type": "invalid_weight",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/clients", bytes.NewBuffer(invalidClient))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 for validation failure, got %d", w.Code)
	}

	var valErrRes struct {
		Status bool                `json:"status"`
		Errors map[string][]string `json:"errors"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &valErrRes); err != nil {
		t.Fatalf("Failed to decode validation error envelope: %v", err)
	}
	if valErrRes.Status != false {
		t.Errorf("Expected status false in validation error envelope, got true")
	}
	if len(valErrRes.Errors["nama"]) == 0 {
		t.Errorf("Expected errors for field 'nama', got %v", valErrRes.Errors)
	}
	if len(valErrRes.Errors["kurs"]) == 0 {
		t.Errorf("Expected errors for field 'kurs', got %v", valErrRes.Errors)
	}
	if len(valErrRes.Errors["weight_type"]) == 0 {
		t.Errorf("Expected errors for field 'weight_type', got %v", valErrRes.Errors)
	}

	// Step 4: Successful Creation
	validClient, _ := json.Marshal(map[string]string{
		"nama":   "PT Berkah Jaya Logistics",
		"npwp":   "01.234.567.8-901.000",
		"kurs":   "kmk",
		"alamat": "Jl. Sudirman No. 10 Jakarta",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/clients", bytes.NewBuffer(validClient))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("Expected 201 for client creation, got %d. Body: %s", w.Code, w.Body.String())
	}

	var createRes struct {
		Success bool          `json:"success"`
		Status  bool          `json:"status"`
		Data    models.Client `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &createRes); err != nil {
		t.Fatalf("Failed to parse create response: %v", err)
	}
	if createRes.Data.ClientID == 0 {
		t.Fatalf("Expected auto-increment client_id > 0, got 0")
	}
	if createRes.Data.Nama != "PT Berkah Jaya Logistics" {
		t.Errorf("Expected nama 'PT Berkah Jaya Logistics', got %s", createRes.Data.Nama)
	}
	if createRes.Data.ModifiedBy != "admin" {
		t.Errorf("Expected modified_by 'admin', got %s", createRes.Data.ModifiedBy)
	}
	clientID := createRes.Data.ClientID

	// Step 5: Get Client by ID
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/clients/%d", clientID), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for get client, got %d", w.Code)
	}

	var getRes struct {
		Data models.Client `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &getRes)
	if getRes.Data.ClientID != clientID {
		t.Errorf("Expected ID %d, got %d", clientID, getRes.Data.ClientID)
	}

	// Step 6: List Clients with search & filter
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/clients?page=1&limit=10&search=Berkah&kurs=kmk", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for list clients, got %d", w.Code)
	}

	var listRes struct {
		Data struct {
			Total int64           `json:"total"`
			Items []models.Client `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listRes); err != nil {
		t.Fatalf("Failed to parse list response: %v", err)
	}
	if listRes.Data.Total < 1 {
		t.Errorf("Expected total >= 1, got %d", listRes.Data.Total)
	}

	// Step 7: Update Client (PATCH)
	updatePayload, _ := json.Marshal(map[string]string{
		"nama":        "PT Berkah Jaya Abadi",
		"kurs":        "jisdor",
		"weight_type": "gross",
	})
	req, _ = http.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/clients/%d", clientID), bytes.NewBuffer(updatePayload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 for patch client, got %d. Body: %s", w.Code, w.Body.String())
	}

	var patchRes struct {
		Data models.Client `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &patchRes)
	if patchRes.Data.Nama != "PT Berkah Jaya Abadi" {
		t.Errorf("Expected updated nama 'PT Berkah Jaya Abadi', got %s", patchRes.Data.Nama)
	}
	if patchRes.Data.Kurs != models.KursJisdor {
		t.Errorf("Expected updated kurs 'jisdor', got %s", patchRes.Data.Kurs)
	}
	if patchRes.Data.WeightType != models.WeightGross {
		t.Errorf("Expected updated weight_type 'gross', got %s", patchRes.Data.WeightType)
	}

	// Step 8: Delete Client (Soft Delete)
	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/clients/%d", clientID), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 for delete client, got %d", w.Code)
	}

	// Step 9: Verify soft deletion (Should return 404)
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/clients/%d", clientID), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected 404 for deleted client, got %d", w.Code)
	}
}

func TestChangePassword(t *testing.T) {
	router, _ := setupTestServer(t)

	// Step 1: Login to get token
	loginBody, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "password",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(loginBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Login failed: %d", w.Code)
	}

	var loginRes struct {
		Data handlers.LoginResponseData `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &loginRes)
	token := loginRes.Data.AccessToken

	// Step 2: Unauthorized change password (no token) -> 401
	chReq, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewBuffer([]byte(`{}`)))
	chReq.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, chReq)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected 401 without auth, got %d", w.Code)
	}

	// Step 3: Validation failure (mismatched password) -> 400
	mismatchBody, _ := json.Marshal(map[string]string{
		"old_password":     "password",
		"new_password":     "newsecret123",
		"confirm_password": "differentpassword",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewBuffer(mismatchBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 for password mismatch, got %d", w.Code)
	}

	// Step 4: Invalid old password -> 400
	wrongOldBody, _ := json.Marshal(map[string]string{
		"old_password":     "wrongoldpass",
		"new_password":     "newsecret123",
		"confirm_password": "newsecret123",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewBuffer(wrongOldBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 for wrong old password, got %d", w.Code)
	}

	// Step 5: Successful password change -> 200
	validChangeBody, _ := json.Marshal(map[string]string{
		"old_password":     "password",
		"new_password":     "newsecretpass123",
		"confirm_password": "newsecretpass123",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewBuffer(validChangeBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 for valid change password, got %d: %s", w.Code, w.Body.String())
	}

	// Step 6: Verify login with old password fails
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(loginBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected 401 with old password after change, got %d", w.Code)
	}

	// Step 7: Verify login with new password succeeds
	newLoginBody, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "newsecretpass123",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(newLoginBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 with new password, got %d", w.Code)
	}
}

func TestRBACEndpoints(t *testing.T) {
	router, _, db := setupTestServerWithDB(t)

	// Create test role "Staff" and test user "staff_user"
	staffRole := models.Role{Name: "Staff", Description: "Support staff"}
	if err := db.DB.Create(&staffRole).Error; err != nil {
		t.Fatalf("Failed to create staff role: %v", err)
	}

	staffUser := models.User{Username: "staff_user", FullName: "Staff User", PasswordHash: "hashed", Role: "user"}
	if err := db.DB.Create(&staffUser).Error; err != nil {
		t.Fatalf("Failed to create staff user: %v", err)
	}

	// Step 1: Login to get admin token
	loginBody, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "password",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(loginBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Failed to login as admin: %s", w.Body.String())
	}
	var loginRes struct {
		Data handlers.LoginResponseData `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &loginRes)
	token := loginRes.Data.AccessToken

	// Step 2: GET /api/v1/roles
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/roles", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for GET /api/v1/roles, got %d", w.Code)
	}

	// Step 3: GET /api/v1/permissions
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/permissions", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for GET /api/v1/permissions, got %d", w.Code)
	}

	// Step 4: GET /api/v1/role-permissions
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/role-permissions", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for GET /api/v1/role-permissions, got %d", w.Code)
	}

	// Step 5: POST /api/v1/role-permissions validation error (missing role_id)
	badRolePerm, _ := json.Marshal(map[string]interface{}{
		"permission_id": 1,
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/role-permissions", bytes.NewBuffer(badRolePerm))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 for invalid role permission payload, got %d", w.Code)
	}

	// Step 6: POST /api/v1/role-permissions assign role permission
	assignBody, _ := json.Marshal(map[string]interface{}{
		"role_id":       staffRole.ID,
		"permission_id": 1,
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/role-permissions", bytes.NewBuffer(assignBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK && w.Code != http.StatusCreated {
		t.Errorf("Expected 200/201 for assign role permission, got %d: %s", w.Code, w.Body.String())
	}

	// Step 7: POST /api/v1/role-permissions/sync batch sync
	syncRoleBody, _ := json.Marshal(map[string]interface{}{
		"role_id":        staffRole.ID,
		"permission_ids": []uint{1, 2},
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/role-permissions/sync", bytes.NewBuffer(syncRoleBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for sync role permissions, got %d: %s", w.Code, w.Body.String())
	}

	// Step 8: DELETE /api/v1/role-permissions/:role_id/:permission_id
	delRolePermURL := fmt.Sprintf("/api/v1/role-permissions/%d/1", staffRole.ID)
	req, _ = http.NewRequest(http.MethodDelete, delRolePermURL, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for delete role permission, got %d: %s", w.Code, w.Body.String())
	}

	// Step 9: GET /api/v1/user-roles
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/user-roles", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for GET /api/v1/user-roles, got %d", w.Code)
	}

	// Step 10: POST /api/v1/user-roles validation error
	badUserRole, _ := json.Marshal(map[string]interface{}{
		"user_id": 0,
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/user-roles", bytes.NewBuffer(badUserRole))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 for invalid user role payload, got %d", w.Code)
	}

	// Step 11: POST /api/v1/user-roles assign user role
	assignUserRoleBody, _ := json.Marshal(map[string]interface{}{
		"user_id": staffUser.ID,
		"role_id": staffRole.ID,
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/user-roles", bytes.NewBuffer(assignUserRoleBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK && w.Code != http.StatusCreated {
		t.Errorf("Expected 200/201 for assign user role, got %d: %s", w.Code, w.Body.String())
	}

	// Step 12: POST /api/v1/user-roles/sync batch sync
	syncUserRoleBody, _ := json.Marshal(map[string]interface{}{
		"user_id":  staffUser.ID,
		"role_ids": []uint{staffRole.ID},
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/user-roles/sync", bytes.NewBuffer(syncUserRoleBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for sync user roles, got %d: %s", w.Code, w.Body.String())
	}

	// Step 13: DELETE /api/v1/user-roles/:user_id/:role_id
	delUserRoleURL := fmt.Sprintf("/api/v1/user-roles/%d/%d", staffUser.ID, staffRole.ID)
	req, _ = http.NewRequest(http.MethodDelete, delUserRoleURL, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for delete user role, got %d: %s", w.Code, w.Body.String())
	}
}

func TestUserEndpoints(t *testing.T) {
	router, jwtService, dbInstance := setupTestServerWithDB(t)

	// Step 1: Login as admin
	loginBody, _ := json.Marshal(handlers.LoginRequest{
		Username: "admin",
		Password: "password",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(loginBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Admin login failed: %d: %s", w.Code, w.Body.String())
	}

	var loginResp struct {
		Data handlers.LoginResponseData `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &loginResp); err != nil {
		t.Fatalf("Failed to parse login response: %v", err)
	}
	token := loginResp.Data.AccessToken

	// Fetch seeded Admin role
	var adminRole models.Role
	if err := dbInstance.DB.Where("name = ?", "Admin").First(&adminRole).Error; err != nil {
		t.Fatalf("Admin role not found: %v", err)
	}

	// 1. GET /api/v1/users - List users
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/users?page=1&limit=10", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for list users, got %d: %s", w.Code, w.Body.String())
	}

	// 2. POST /api/v1/users - Validation error (short password)
	invalidBody, _ := json.Marshal(map[string]interface{}{
		"username": "tester",
		"password": "123", // too short (min=6)
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewBuffer(invalidBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 for short password, got %d", w.Code)
	}

	// 3. POST /api/v1/users - Create valid user with roles
	createBody, _ := json.Marshal(map[string]interface{}{
		"username":  "john_doe",
		"password":  "Secret123!",
		"full_name": "John Doe",
		"role":      "manager",
		"is_active": true,
		"role_ids":  []uint{adminRole.ID},
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewBuffer(createBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Expected 201 for create user, got %d: %s", w.Code, w.Body.String())
	}

	var createdUserResp struct {
		Data struct {
			ID       uint          `json:"id"`
			Username string        `json:"username"`
			Roles    []models.Role `json:"roles"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &createdUserResp)
	newUserID := createdUserResp.Data.ID
	if newUserID == 0 {
		t.Fatalf("Created user ID should not be 0")
	}
	if len(createdUserResp.Data.Roles) != 1 {
		t.Errorf("Expected 1 assigned role, got %d", len(createdUserResp.Data.Roles))
	}

	// 4. GET /api/v1/users/:id - Read user by ID
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/users/%d", newUserID), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for get user by ID, got %d: %s", w.Code, w.Body.String())
	}

	// 5. PATCH /api/v1/users/:id - Update user
	newName := "John Updated"
	updateBody, _ := json.Marshal(map[string]interface{}{
		"full_name": newName,
	})
	req, _ = http.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/users/%d", newUserID), bytes.NewBuffer(updateBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for update user, got %d: %s", w.Code, w.Body.String())
	}

	// 6. POST /api/v1/users/:id/roles - Assign user roles
	assignRolesBody, _ := json.Marshal(map[string]interface{}{
		"role_ids": []uint{adminRole.ID},
	})
	req, _ = http.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/users/%d/roles", newUserID), bytes.NewBuffer(assignRolesBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for assign roles, got %d: %s", w.Code, w.Body.String())
	}

	// 7. DELETE /api/v1/users/1 - Prohibit deleting admin user
	req, _ = http.NewRequest(http.MethodDelete, "/api/v1/users/1", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 when attempting to delete admin user, got %d", w.Code)
	}

	// 8. DELETE /api/v1/users/:id - Delete created user
	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/users/%d", newUserID), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for delete user, got %d: %s", w.Code, w.Body.String())
	}

	_ = jwtService
}

func TestActivityEndpoints(t *testing.T) {
	router, _, dbInstance := setupTestServerWithDB(t)

	// Step 1: Login to acquire valid Bearer access token
	validLogin, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "password",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(validLogin))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Failed to login as admin: %s", w.Body.String())
	}

	var loginRes struct {
		Data handlers.LoginResponseData `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &loginRes)
	token := loginRes.Data.AccessToken

	// 1. Seed a client for lookup test
	client := models.Client{
		Nama:   "PT. Bank CIMB Niaga, Tbk",
		NPWP:   "01.234.567.8-123.000",
		Kurs:   models.KursKMK,
		Alamat: "Jakarta",
	}
	if err := dbInstance.DB.Create(&client).Error; err != nil {
		t.Fatalf("Failed to seed client: %v", err)
	}

	// 2. POST /api/v1/activities - Create activity with matching client name
	// Client lookup: client and client name match -> ClientID set, client becomes client.Nama
	createBody, _ := json.Marshal(map[string]interface{}{
		"client":         "Bank CIMB Niaga, PT. Tbk",
		"instruction_no": "CGO01260706070",
		"or_number":      "106300335771",
		"from":           "Jakarta",
		"to":             "Medan",
		"method":         "Air Cargo",
		"shipment":       "Domestic",
		"start":          "2026-07-06",
		"due":            "2026-07-07",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/activities", bytes.NewBuffer(createBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Expected 201 for create activity, got %d: %s", w.Code, w.Body.String())
	}

	var createResp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &createResp)
	actData := createResp["data"].(map[string]interface{})
	actID := uint(actData["id"].(float64))

	if actData["client_id"] == nil || uint(actData["client_id"].(float64)) != client.ClientID {
		t.Errorf("Expected ClientID %d, got %v", client.ClientID, actData["client_id"])
	}
	if actData["client"] != client.Nama {
		t.Errorf("Expected client %s, got %v", client.Nama, actData["client"])
	}

	// 3. POST /api/v1/activities - Create activity with UNMATCHED client name
	// ClientId should be null, client remains as provided
	unmatchedBody, _ := json.Marshal(map[string]interface{}{
		"client":         "Independent Client Pte Ltd",
		"instruction_no": "CGO99900011122",
		"or_number":      "999888777666",
		"from":           "Surabaya",
		"to":             "Makassar",
		"start":          "2026-07-20",
		"due":            "2026-07-21",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/activities", bytes.NewBuffer(unmatchedBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Expected 201 for unmatched create activity, got %d: %s", w.Code, w.Body.String())
	}
	var unmatchedResp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &unmatchedResp)
	unmatchedActData := unmatchedResp["data"].(map[string]interface{})
	if unmatchedActData["client_id"] != nil {
		t.Errorf("Expected client_id to be null for unmatched client, got %v", unmatchedActData["client_id"])
	}

	// 4. GET /api/v1/activities with filters (client, instruction_no, or_number, start, due, from, to)
	filterEndpoints := []string{
		"/api/v1/activities?client=CIMB",
		"/api/v1/activities?instruction_no=CGO01260706070",
		"/api/v1/activities?or_number=106300335771",
		"/api/v1/activities?from=Jakarta",
		"/api/v1/activities?to=Medan",
		"/api/v1/activities?start=2026-07-06&due=2026-07-07",
	}
	for _, ep := range filterEndpoints {
		req, _ = http.NewRequest(http.MethodGet, ep, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w = httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("Expected 200 for %s, got %d: %s", ep, w.Code, w.Body.String())
		}
		var listResp map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &listResp)
		data := listResp["data"].(map[string]interface{})
		if data["total"].(float64) < 1 {
			t.Errorf("Expected at least 1 record for %s, got %v", ep, data["total"])
		}
	}

	// 5. GET /api/v1/activities/:id
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/activities/%d", actID), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for get activity, got %d", w.Code)
	}

	// 6. PATCH /api/v1/activities/:id
	updateBody, _ := json.Marshal(map[string]interface{}{
		"category": "Updated Category",
	})
	req, _ = http.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/activities/%d", actID), bytes.NewBuffer(updateBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for update activity, got %d", w.Code)
	}

	// 7. DELETE /api/v1/activities/:id
	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/activities/%d", actID), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for delete activity, got %d", w.Code)
	}

	// 8. POST /api/v1/activities/import - Excelize Import endpoint
	f := excelize.NewFile()
	sheet := "Cargo Activity"
	f.SetSheetName("Sheet1", sheet)
	// Header row
	f.SetCellValue(sheet, "B3", "Client")
	f.SetCellValue(sheet, "P3", "Instruction No.")
	f.SetCellValue(sheet, "Q3", "OR Number")
	// Row 6 (Index 5) - Valid matched
	f.SetCellValue(sheet, "B6", "PT. Bank CIMB Niaga, Tbk")
	f.SetCellValue(sheet, "P6", "CGO_EXCEL_001")
	f.SetCellValue(sheet, "Q6", "OR_EXCEL_001")
	// Row 7 - Valid unmatched
	f.SetCellValue(sheet, "B7", "Totally Unknown Client")
	f.SetCellValue(sheet, "P7", "CGO_EXCEL_002")
	f.SetCellValue(sheet, "Q7", "OR_EXCEL_002")
	// Row 8 - Invalid (missing instruction no) -> warning collected
	f.SetCellValue(sheet, "B8", "Faulty Client")

	var excelBuf bytes.Buffer
	f.Write(&excelBuf)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile("file", "test_import.xlsx")
	part.Write(excelBuf.Bytes())
	writer.Close()

	req, _ = http.NewRequest(http.MethodPost, "/api/v1/activities/import", body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 for Excel import, got %d: %s", w.Code, w.Body.String())
	}

	var importResp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &importResp)
	importData := importResp["data"].(map[string]interface{})
	if importData["imported_count"].(float64) != 2 {
		t.Errorf("Expected 2 imported records, got %v", importData["imported_count"])
	}
	if importData["error_count"].(float64) != 1 {
		t.Errorf("Expected 1 error/warning record, got %v", importData["error_count"])
	}

	// 9. Manual duplicate instruction_no check (Create should return 400)
	dupCreateBody, _ := json.Marshal(map[string]interface{}{
		"client":         "Another Client",
		"instruction_no": "CGO_EXCEL_001", // already imported above
		"or_number":      "OR_DUP_TEST",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/activities", bytes.NewBuffer(dupCreateBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 for duplicate instruction_no creation, got %d: %s", w.Code, w.Body.String())
	}

	// 10. Re-upload Excel with same Instruction No. (CGO_EXCEL_001) with updated values -> should update
	fUpdate := excelize.NewFile()
	fUpdate.SetSheetName("Sheet1", sheet)
	fUpdate.SetCellValue(sheet, "B3", "Client")
	fUpdate.SetCellValue(sheet, "P3", "Instruction No.")
	fUpdate.SetCellValue(sheet, "Q3", "OR Number")
	fUpdate.SetCellValue(sheet, "J3", "To")
	fUpdate.SetCellValue(sheet, "B6", "PT. Bank CIMB Niaga, Tbk")
	fUpdate.SetCellValue(sheet, "P6", "CGO_EXCEL_001")
	fUpdate.SetCellValue(sheet, "Q6", "OR_EXCEL_001_UPDATED")
	fUpdate.SetCellValue(sheet, "J6", "Semarang")

	var excelUpdBuf bytes.Buffer
	fUpdate.Write(&excelUpdBuf)

	updBody := &bytes.Buffer{}
	writerUpd := multipart.NewWriter(updBody)
	partUpd, _ := writerUpd.CreateFormFile("file", "test_update.xlsx")
	partUpd.Write(excelUpdBuf.Bytes())
	writerUpd.Close()

	req, _ = http.NewRequest(http.MethodPost, "/api/v1/activities/import", updBody)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", writerUpd.FormDataContentType())
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 for Excel re-upload update, got %d: %s", w.Code, w.Body.String())
	}

	var actUpdated models.Activity
	if err := dbInstance.DB.First(&actUpdated, "instruction_no = ?", "CGO_EXCEL_001").Error; err != nil {
		t.Fatalf("Failed to fetch upserted activity: %v", err)
	}
	if actUpdated.ORNumber != "OR_EXCEL_001_UPDATED" {
		t.Errorf("Expected ORNumber 'OR_EXCEL_001_UPDATED', got '%s'", actUpdated.ORNumber)
	}
	if actUpdated.ToLocation != "Semarang" {
		t.Errorf("Expected ToLocation 'Semarang', got '%s'", actUpdated.ToLocation)
	}
}

func TestQuotationEndpoints_CompleteFlow(t *testing.T) {
	router, _, dbInstance := setupTestServerWithDB(t)

	// Login as admin
	loginBody, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "password",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(loginBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Admin login failed: %d", w.Code)
	}
	var loginRes struct {
		Data handlers.LoginResponseData `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &loginRes)
	token := loginRes.Data.AccessToken

	// 1. Create Client
	clientBody, _ := json.Marshal(map[string]string{
		"nama": "PT Amman Mineral Nusa Tenggara",
		"kurs": "kmk",
		"npwp": "01.234.567.8-901.000",
	})
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/clients", bytes.NewBuffer(clientBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Failed to create client: %d %s", w.Code, w.Body.String())
	}
	var clientRes struct {
		Data models.Client `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &clientRes)
	clientID := clientRes.Data.ClientID

	// 2. Create Quotation with routes and pricing items (matching the PDF structure)
	rateBase := 3000.0
	rateFreight := 10.55
	rateVault := 64.65
	rateSecurity := 500.0
	quoPayload := map[string]interface{}{
		"client_id":          clientID,
		"client_name":        "PT Amman Mineral Nusa Tenggara",
		"quotation_no":       "449/COM-DOM/III2025/AMNT",
		"shipping_method":    "Air Domestic",
		"commodity":          "Silver",
		"quotation_validity": "20th May 2025",
		"validity_date":      "2025-05-20",
		"status":             "Draft",
		"routes": []map[string]interface{}{
			{
				"route_name":       "Shipment by Air (Seaplane + Garuda) From Benete-Lombok/Bali-Jakarta/Surabaya",
				"carrier_code":     "GA",
				"route_type":       "domestic",
				"origin_name":      "Benete",
				"destination_name": "Jakarta/Surabaya",
				"sort_order":       1,
				"pricing_items": []map[string]interface{}{
					{
						"charge_name":   "Base price (per shipment)",
						"rate_amount":   rateBase,
						"charge_denom":  "USD",
						"charge_matrix": "per_shipment",
						"sort_order":    1,
					},
					{
						"charge_name":   "Airfreight/kg",
						"rate_amount":   rateFreight,
						"charge_denom":  "USD",
						"charge_matrix": "per_kg",
						"sort_order":    2,
					},
					{
						"charge_name":   "Insurance",
						"rate_amount":   0.01,
						"charge_denom":  "Percent",
						"charge_matrix": "per_base",
						"sort_order":    3,
					},
					{
						"charge_name":   "Vaulting/shipment/night",
						"rate_amount":   rateVault,
						"charge_denom":  "USD",
						"charge_matrix": "per_night",
						"sort_order":    4,
					},
					{
						"charge_name":   "Additional Charge Security (Optional)",
						"rate_amount":   rateSecurity,
						"charge_denom":  "USD",
						"charge_matrix": "per_shipment",
						"sort_order":    5,
					},
				},
			},
		},
	}
	quoBytes, _ := json.Marshal(quoPayload)
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/quotations", bytes.NewBuffer(quoBytes))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Expected 201 Created for quotation, got %d: %s", w.Code, w.Body.String())
	}

	var createRes struct {
		Data models.Quotation `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &createRes)
	quoID := createRes.Data.QuotationID
	if quoID == 0 {
		t.Fatalf("Expected valid QuotationID, got 0")
	}

	// 3. Duplicate quotation_no rejection
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/quotations", bytes.NewBuffer(quoBytes))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("Expected 400 Bad Request for duplicate quotation_no, got %d: %s", w.Code, w.Body.String())
	}

	// 4. List Quotations with search
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/quotations?search=Amman&shipping_method=Air+Domestic", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for list quotations, got %d: %s", w.Code, w.Body.String())
	}
	var listRes struct {
		Data models.QuotationPagination `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &listRes)
	if listRes.Data.Total != 1 {
		t.Errorf("Expected total 1 quotation, got %d", listRes.Data.Total)
	}

	// 5. Get Quotation by ID
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/quotations/%d", quoID), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for get quotation by id, got %d: %s", w.Code, w.Body.String())
	}
	var getRes struct {
		Data models.Quotation `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &getRes)
	if getRes.Data.QuotationNo != "449/COM-DOM/III2025/AMNT" {
		t.Errorf("Expected QuotationNo '449/COM-DOM/III2025/AMNT', got '%s'", getRes.Data.QuotationNo)
	}
	if len(getRes.Data.Routes) != 1 || len(getRes.Data.Routes[0].PricingItems) != 5 {
		t.Fatalf("Expected 1 route with 5 pricing items, got routes=%d items=%d",
			len(getRes.Data.Routes), len(getRes.Data.Routes[0].PricingItems))
	}

	// 6. List by Client (1 to Many per client)
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/quotations/client/%d", clientID), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for list quotations by client, got %d: %s", w.Code, w.Body.String())
	}
	var clientQuos struct {
		Data []models.Quotation `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &clientQuos)
	if len(clientQuos.Data) != 1 {
		t.Errorf("Expected 1 quotation for client %d, got %d", clientID, len(clientQuos.Data))
	}

	// 7. Update Quotation
	updBody, _ := json.Marshal(map[string]interface{}{
		"status": "Accepted",
	})
	req, _ = http.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/quotations/%d", quoID), bytes.NewBuffer(updBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for update quotation, got %d: %s", w.Code, w.Body.String())
	}
	var updRes struct {
		Data models.Quotation `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &updRes)
	if updRes.Data.Status != "Accepted" {
		t.Errorf("Expected status 'Accepted', got '%s'", updRes.Data.Status)
	}

	// 8. Delete Quotation
	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/quotations/%d", quoID), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for delete quotation, got %d: %s", w.Code, w.Body.String())
	}

	// 9. Verify 404 after delete
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/quotations/%d", quoID), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("Expected 404 Not Found after deletion, got %d", w.Code)
	}

	// 10. Test PDF Import endpoint
	pdfCandidates := []string{
		filepath.Join("..", "..", "..", "python", "quotation_449.pdf"),
		filepath.Join("python", "quotation_449.pdf"),
	}
	var validPdfPath string
	for _, p := range pdfCandidates {
		if _, err := os.Stat(p); err == nil {
			validPdfPath = p
			break
		}
	}

	if validPdfPath != "" {
		fileBytes, err := os.ReadFile(validPdfPath)
		if err == nil {
			body := &bytes.Buffer{}
			writer := multipart.NewWriter(body)
			part, _ := writer.CreateFormFile("file", filepath.Base(validPdfPath))
			part.Write(fileBytes)
			_ = writer.WriteField("client_id", fmt.Sprintf("%d", clientID))
			writer.Close()

			req, _ = http.NewRequest(http.MethodPost, "/api/v1/quotations/import-pdf", body)
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", writer.FormDataContentType())
			w = httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusCreated {
				t.Fatalf("Expected 201 Created for PDF import, got %d: %s", w.Code, w.Body.String())
			}

			// Verify re-import replaces existing quotation without unique violation
			body2 := &bytes.Buffer{}
			writer2 := multipart.NewWriter(body2)
			part2, _ := writer2.CreateFormFile("file", filepath.Base(validPdfPath))
			part2.Write(fileBytes)
			_ = writer2.WriteField("client_id", fmt.Sprintf("%d", clientID))
			writer2.Close()

			req2, _ := http.NewRequest(http.MethodPost, "/api/v1/quotations/import-pdf", body2)
			req2.Header.Set("Authorization", "Bearer "+token)
			req2.Header.Set("Content-Type", writer2.FormDataContentType())
			w2 := httptest.NewRecorder()
			router.ServeHTTP(w2, req2)
			if w2.Code != http.StatusCreated {
				t.Fatalf("Expected 201 Created for PDF re-import replacement, got %d: %s", w2.Code, w2.Body.String())
			}
		}
	}

	_ = dbInstance
}

func TestHierarchicalWildcardPermissions_Integration(t *testing.T) {
	router, jwtSvc, dbInstance := setupTestServerWithDB(t)

	// Setup Helper to create user, role, permission, and generate token
	createUserWithPerm := func(username, permSlug string) string {
		u := models.User{Username: username, FullName: username, Role: "custom", IsActive: true}
		_ = u.SetPassword("password")
		dbInstance.DB.Create(&u)

		r := models.Role{Name: "Role_" + username}
		dbInstance.DB.Create(&r)
		dbInstance.DB.Create(&models.UserRole{UserID: u.ID, RoleID: r.ID})

		var p models.Permission
		if err := dbInstance.DB.Where("slug = ?", permSlug).First(&p).Error; err != nil {
			p = models.Permission{Resource: "custom", Action: "custom", Slug: permSlug}
			dbInstance.DB.Create(&p)
		}
		dbInstance.DB.Create(&models.RolePermission{RoleID: r.ID, PermissionID: p.ID})

		tokPair, err := jwtSvc.GenerateTokenPair(&u)
		if err != nil {
			t.Fatalf("Failed to generate token pair: %v", err)
		}
		return tokPair.AccessToken
	}

	// 1. User with "*" has full access
	starToken := createUserWithPerm("star_user", "*")
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/quotations", nil)
	req.Header.Set("Authorization", "Bearer "+starToken)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 OK for '*' token accessing GET /quotations, got %d: %s", w.Code, w.Body.String())
	}

	// 2. User with "quotation:*" has access to quotation read and write, but NOT client endpoints
	quoStarToken := createUserWithPerm("quo_star_user", "quotation:*")
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/quotations", nil)
	req.Header.Set("Authorization", "Bearer "+quoStarToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 OK for 'quotation:*' accessing GET /quotations, got %d", w.Code)
	}

	// Try accessing clients with quotation:* -> must be 403 Forbidden
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/clients", bytes.NewBuffer([]byte(`{}`)))
	req.Header.Set("Authorization", "Bearer "+quoStarToken)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("Expected 403 Forbidden for 'quotation:*' accessing POST /clients, got %d", w.Code)
	}

	// 3. User with "report:*" accessing quotations -> must be 403 Forbidden
	reportStarToken := createUserWithPerm("report_star_user", "report:*")
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/quotations", nil)
	req.Header.Set("Authorization", "Bearer "+reportStarToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("Expected 403 Forbidden for 'report:*' accessing GET /quotations, got %d", w.Code)
	}

	// 4. User with "quotation:read" can read but CANNOT write
	readToken := createUserWithPerm("quo_reader_user", "quotation:read")
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/quotations", nil)
	req.Header.Set("Authorization", "Bearer "+readToken)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 OK for 'quotation:read' accessing GET /quotations, got %d", w.Code)
	}

	req, _ = http.NewRequest(http.MethodPost, "/api/v1/quotations", bytes.NewBuffer([]byte(`{}`)))
	req.Header.Set("Authorization", "Bearer "+readToken)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("Expected 403 Forbidden for 'quotation:read' accessing POST /quotations, got %d", w.Code)
	}
}
