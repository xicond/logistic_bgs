package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/services"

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

	authGRPCServer := services.NewAuthGRPCServer(dbInstance, jwtService, nil)
	authClient := services.NewInProcessAuthClient(authGRPCServer)

	router := SetupRouter(cfg, dbInstance, authClient, nil)
	return router, jwtService, dbInstance
}

func setupTestServer(t *testing.T) (*gin.Engine, *jwt.JWTService) {
	r, j, _ := setupTestServerWithDB(t)
	return r, j
}

func getAdminAccessToken(t *testing.T, jwtService *jwt.JWTService) string {
	user := &models.User{
		ID:       1,
		Username: "admin",
		Role:     "admin",
	}
	tokens, err := jwtService.GenerateTokenPair(user)
	if err != nil {
		t.Fatalf("Failed to generate test admin token: %v", err)
	}
	return tokens.AccessToken
}

func setTestAuth(req *http.Request, token string) {
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-User-Id", "1")
	req.Header.Set("X-User-Role", "admin")
	req.Header.Set("X-User-Name", "admin")
}

func TestPingEndpoint(t *testing.T) {
	router, _ := setupTestServer(t)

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
	authGRPCServer := services.NewAuthGRPCServer(dbInstance, jwtService, nil)
	authClient := services.NewInProcessAuthClient(authGRPCServer)

	// Case 1: BASE_URL = /api
	cfg1 := config.LoadTestConfig()
	cfg1.BaseURL = "/api"
	r1 := SetupRouter(cfg1, dbInstance, authClient, nil)

	w1 := httptest.NewRecorder()
	req1, _ := http.NewRequest(http.MethodGet, "/api/ping", nil)
	r1.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Errorf("Case /api: Expected 200 for /api/ping, got %d", w1.Code)
	}

	// Case 2: BASE_URL = http://localhost:8080/api
	cfg2 := config.LoadTestConfig()
	cfg2.BaseURL = "http://localhost:8080/api"
	r2 := SetupRouter(cfg2, dbInstance, authClient, nil)

	w2 := httptest.NewRecorder()
	req2, _ := http.NewRequest(http.MethodGet, "/api/ping", nil)
	r2.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Errorf("Case http://localhost:8080/api: Expected 200 for /api/ping, got %d", w2.Code)
	}

	// Case 3: BASE_URL = http://localhost:8080 (root)
	cfg3 := config.LoadTestConfig()
	cfg3.BaseURL = "http://localhost:8080"
	r3 := SetupRouter(cfg3, dbInstance, authClient, nil)

	w3 := httptest.NewRecorder()
	req3, _ := http.NewRequest(http.MethodGet, "/ping", nil)
	r3.ServeHTTP(w3, req3)
	if w3.Code != http.StatusOK {
		t.Errorf("Case http://localhost:8080: Expected 200 for /ping, got %d", w3.Code)
	}

	// Case 4: BASE_URL = /
	cfg4 := config.LoadTestConfig()
	cfg4.BaseURL = "/"
	r4 := SetupRouter(cfg4, dbInstance, authClient, nil)

	w4 := httptest.NewRecorder()
	req4, _ := http.NewRequest(http.MethodGet, "/ping", nil)
	r4.ServeHTTP(w4, req4)
	if w4.Code != http.StatusOK {
		t.Errorf("Case /: Expected 200 for /ping, got %d", w4.Code)
	}
}

func TestAuthDecoupling(t *testing.T) {
	router, _ := setupTestServer(t)

	// Confirm that routing auth has been completely decoupled from apps/server
	// All /api/v1/auth/* endpoints must return 404 Not Found on apps/server
	endpoints := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/auth/login"},
		{http.MethodPost, "/api/v1/auth/refresh"},
		{http.MethodGet, "/api/v1/auth/me"},
		{http.MethodPost, "/api/v1/auth/change-password"},
		{http.MethodPost, "/api/v1/auth/logout"},
		{http.MethodPost, "/api/v1/auth/validate"},
	}

	for _, ep := range endpoints {
		req, _ := http.NewRequest(ep.method, ep.path, nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("Expected 404 for decoupled auth route %s %s on apps/server, got %d", ep.method, ep.path, w.Code)
		}
	}
}

func TestClientCRUD(t *testing.T) {
	router, jwtService := setupTestServer(t)

	// Step 1: Acquire valid Bearer access token for admin
	token := getAdminAccessToken(t, jwtService)

	// Step 2: Forbidden request should fail with 403
	unauthReq, _ := http.NewRequest(http.MethodGet, "/api/v1/clients", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, unauthReq)
	if w.Code != http.StatusForbidden {
		t.Errorf("Expected 403 for Forbidden client request, got %d", w.Code)
	}

	// Step 3: Validation Error on creation (missing nama, invalid kurs & invalid weight_type)
	invalidClient, _ := json.Marshal(map[string]string{
		"nama":        "",
		"kurs":        "invalid_kurs",
		"weight_type": "invalid_weight",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/clients", bytes.NewBuffer(invalidClient))
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 for delete client, got %d", w.Code)
	}

	// Step 9: Verify soft deletion (Should return 404)
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/clients/%d", clientID), nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected 404 for deleted client, got %d", w.Code)
	}
}

func TestRBACEndpoints(t *testing.T) {
	router, jwtService, db := setupTestServerWithDB(t)

	// Create test role "Staff" and test user "staff_user"
	staffRole := models.Role{Name: "Staff", Description: "Support staff"}
	if err := db.DB.Create(&staffRole).Error; err != nil {
		t.Fatalf("Failed to create staff role: %v", err)
	}

	staffUser := models.User{Username: "staff_user", FullName: "Staff User", PasswordHash: "hashed", Role: "user"}
	if err := db.DB.Create(&staffUser).Error; err != nil {
		t.Fatalf("Failed to create staff user: %v", err)
	}

	// Step 1: Acquire valid Bearer access token for admin
	token := getAdminAccessToken(t, jwtService)

	// Step 2: GET /api/v1/roles
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/roles", nil)
	setTestAuth(req, token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for GET /api/v1/roles, got %d", w.Code)
	}

	// Step 3: GET /api/v1/permissions
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/permissions", nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for GET /api/v1/permissions, got %d", w.Code)
	}

	// Step 4: GET /api/v1/role-permissions
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/role-permissions", nil)
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for sync role permissions, got %d: %s", w.Code, w.Body.String())
	}

	// Step 8: DELETE /api/v1/role-permissions/:role_id/:permission_id
	delRolePermURL := fmt.Sprintf("/api/v1/role-permissions/%d/1", staffRole.ID)
	req, _ = http.NewRequest(http.MethodDelete, delRolePermURL, nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for delete role permission, got %d: %s", w.Code, w.Body.String())
	}

	// Step 9: GET /api/v1/user-roles
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/user-roles", nil)
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for sync user roles, got %d: %s", w.Code, w.Body.String())
	}

	// Step 13: DELETE /api/v1/user-roles/:user_id/:role_id
	delUserRoleURL := fmt.Sprintf("/api/v1/user-roles/%d/%d", staffUser.ID, staffRole.ID)
	req, _ = http.NewRequest(http.MethodDelete, delUserRoleURL, nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for delete user role, got %d: %s", w.Code, w.Body.String())
	}
}

func TestUserEndpoints(t *testing.T) {
	router, jwtService, dbInstance := setupTestServerWithDB(t)

	// Step 1: Acquire valid Bearer access token for admin
	token := getAdminAccessToken(t, jwtService)

	// Fetch seeded Admin role
	var adminRole models.Role
	if err := dbInstance.DB.Where("name = ?", "Admin").First(&adminRole).Error; err != nil {
		t.Fatalf("Admin role not found: %v", err)
	}

	// 1. GET /api/v1/users - List users
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/users?page=1&limit=10", nil)
	setTestAuth(req, token)
	w := httptest.NewRecorder()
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for assign roles, got %d: %s", w.Code, w.Body.String())
	}

	// 7. DELETE /api/v1/users/1 - Prohibit deleting admin user
	req, _ = http.NewRequest(http.MethodDelete, "/api/v1/users/1", nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400 when attempting to delete admin user, got %d", w.Code)
	}

	// 8. DELETE /api/v1/users/:id - Delete created user
	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/users/%d", newUserID), nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for delete user, got %d: %s", w.Code, w.Body.String())
	}

	_ = jwtService
}

func TestActivityEndpoints(t *testing.T) {
	router, jwtService, dbInstance := setupTestServerWithDB(t)

	// Step 1: Acquire valid Bearer access token for admin
	token := getAdminAccessToken(t, jwtService)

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
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/activities", bytes.NewBuffer(createBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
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
	setTestAuth(req, token)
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
		setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200 for update activity, got %d", w.Code)
	}

	// 7. DELETE /api/v1/activities/:id
	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/activities/%d", actID), nil)
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	router, jwtService, dbInstance := setupTestServerWithDB(t)

	// Step 1: Acquire valid Bearer access token for admin
	token := getAdminAccessToken(t, jwtService)

	// 1. Create Client
	clientBody, _ := json.Marshal(map[string]string{
		"nama": "PT Amman Mineral Nusa Tenggara",
		"kurs": "kmk",
		"npwp": "01.234.567.8-901.000",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/clients", bytes.NewBuffer(clientBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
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
		"quotation_validity": "20th May 2030",
		"validity_date":      "2030-05-20",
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
	setTestAuth(req, token)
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
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("Expected 400 Bad Request for duplicate quotation_no, got %d: %s", w.Code, w.Body.String())
	}

	// 4. List Quotations with search
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/quotations?search=Amman&shipping_method=Air+Domestic", nil)
	setTestAuth(req, token)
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
	setTestAuth(req, token)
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
	if getRes.Data.ValidityDate == nil || getRes.Data.ValidityDate.String() != "2030-05-20" {
		t.Errorf("Expected ValidityDate '2030-05-20', got '%v'", getRes.Data.ValidityDate)
	}
	if !strings.Contains(w.Body.String(), `"validity_date":"2030-05-20"`) {
		t.Errorf("Expected raw JSON to contain '\"validity_date\":\"2030-05-20\"', got %s", w.Body.String())
	}
	if getRes.Data.AcceptedDate != nil {
		t.Errorf("Expected AcceptedDate nil for Draft quotation, got %v", getRes.Data.AcceptedDate)
	}

	// 6. List by Client (1 to Many per client)
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/quotations/client/%d", clientID), nil)
	setTestAuth(req, token)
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

	// 7. Update Quotation and transition to Accepted
	updBody, _ := json.Marshal(map[string]interface{}{
		"remark": "Updated Note Reference",
		"status": "Accepted",
	})
	req, _ = http.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/quotations/%d", quoID), bytes.NewBuffer(updBody))
	setTestAuth(req, token)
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
	if updRes.Data.Remark != "Updated Note Reference" {
		t.Errorf("Expected remark 'Updated Note Reference', got '%s'", updRes.Data.Remark)
	}
	if updRes.Data.Status != "Accepted" {
		t.Errorf("Expected status 'Accepted', got '%s'", updRes.Data.Status)
	}
	if updRes.Data.AcceptedDate == nil {
		t.Error("Expected AcceptedDate to be populated when quotation is changed to Accepted")
	}

	// 7a. Download Quotation Excel Template
	req, _ = http.NewRequest(http.MethodGet, "/api/v1/quotations/xls-template", nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for xls-template, got %d: %s", w.Code, w.Body.String())
	}
	templateBytes := w.Body.Bytes()
	if len(templateBytes) == 0 {
		t.Fatal("Expected non-empty template bytes from /api/v1/quotations/xls-template")
	}

	// 7b. Export Quotation to Excel
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/quotations/%d/xlxs", quoID), nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for export quotation xlxs, got %d: %s", w.Code, w.Body.String())
	}
	exportedBytes := w.Body.Bytes()
	if len(exportedBytes) == 0 {
		t.Fatal("Expected non-empty exported quotation bytes")
	}

	// 7c. Import Quotation from Excel (PUT /api/v1/quotations/xls)
	importBody := &bytes.Buffer{}
	importWriter := multipart.NewWriter(importBody)
	part, _ := importWriter.CreateFormFile("file", "quotation_import.xlsx")
	part.Write(exportedBytes)
	importWriter.Close()

	req, _ = http.NewRequest(http.MethodPut, "/api/v1/quotations/xls", importBody)
	setTestAuth(req, token)
	req.Header.Set("Content-Type", importWriter.FormDataContentType())
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for import quotation xls, got %d: %s", w.Code, w.Body.String())
	}

	// 7c-2. Test max 3 files validation: uploading 4 files must fail with 400 Bad Request
	fourFilesBody := &bytes.Buffer{}
	fourWriter := multipart.NewWriter(fourFilesBody)
	for i := 1; i <= 4; i++ {
		p, _ := fourWriter.CreateFormFile("files", fmt.Sprintf("quote_%d.xlsx", i))
		p.Write(exportedBytes)
	}
	fourWriter.Close()
	req, _ = http.NewRequest(http.MethodPut, "/api/v1/quotations/xls", fourFilesBody)
	setTestAuth(req, token)
	req.Header.Set("Content-Type", fourWriter.FormDataContentType())
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("Expected 400 Bad Request when uploading 4 files, got %d: %s", w.Code, w.Body.String())
	}

	// 7c-3. Test multiple files upload (2 files) sequentially
	twoFilesBody := &bytes.Buffer{}
	twoWriter := multipart.NewWriter(twoFilesBody)
	for i := 1; i <= 2; i++ {
		p, _ := twoWriter.CreateFormFile("files", fmt.Sprintf("quote_multi_%d.xlsx", i))
		p.Write(exportedBytes)
	}
	twoWriter.Close()
	req, _ = http.NewRequest(http.MethodPut, "/api/v1/quotations/xls", twoFilesBody)
	setTestAuth(req, token)
	req.Header.Set("Content-Type", twoWriter.FormDataContentType())
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for uploading 2 Excel files, got %d: %s", w.Code, w.Body.String())
	}

	// 7c-4. Test cancelled context aborts processing with 408
	cancelCtx, cancelFn := context.WithCancel(context.Background())
	cancelFn() // cancel immediately
	cancelBody := &bytes.Buffer{}
	cancelWriter := multipart.NewWriter(cancelBody)
	p, _ := cancelWriter.CreateFormFile("files", "quote_cancel.xlsx")
	p.Write(exportedBytes)
	cancelWriter.Close()
	req, _ = http.NewRequestWithContext(cancelCtx, http.MethodPut, "/api/v1/quotations/xls", cancelBody)
	setTestAuth(req, token)
	req.Header.Set("Content-Type", cancelWriter.FormDataContentType())
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusRequestTimeout {
		t.Fatalf("Expected 408 Request Timeout when context is cancelled, got %d", w.Code)
	}

	// 7d. Revert to Draft before deletion test (since Accepted quotations are locked from deletion)
	revertBody, _ := json.Marshal(map[string]interface{}{
		"status": "Draft",
	})
	req, _ = http.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/quotations/%d", quoID), bytes.NewBuffer(revertBody))
	setTestAuth(req, token)
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for reverting quotation to Draft, got %d: %s", w.Code, w.Body.String())
	}

	// 8. Delete Quotation
	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/quotations/%d", quoID), nil)
	setTestAuth(req, token)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for delete quotation, got %d: %s", w.Code, w.Body.String())
	}

	// 9. Verify 404 after delete
	req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/quotations/%d", quoID), nil)
	setTestAuth(req, token)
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
			setTestAuth(req, token)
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
			setTestAuth(req2, token)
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

func TestCommoditiesLookupEndpoint(t *testing.T) {
	router, jwtService, _ := setupTestServerWithDB(t)
	token := getAdminAccessToken(t, jwtService)

	// 1. GET /api/v1/commodities
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/commodities", nil)
	setTestAuth(req, token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for commodities list, got %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Success bool               `json:"success"`
		Message string             `json:"message"`
		Data    []models.Commodity `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse JSON: %v", err)
	}

	if len(resp.Data) != len(database.DefaultCommodities) {
		t.Fatalf("Expected %d commodities, got %d", len(database.DefaultCommodities), len(resp.Data))
	}

	// 2. GET /api/v1/commodities/lookup?search=silver
	reqLookup, _ := http.NewRequest(http.MethodGet, "/api/v1/commodities/lookup?search=silver", nil)
	setTestAuth(reqLookup, token)
	wLookup := httptest.NewRecorder()
	router.ServeHTTP(wLookup, reqLookup)

	if wLookup.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for commodities lookup, got %d: %s", wLookup.Code, wLookup.Body.String())
	}

	var lookupResp struct {
		Success bool               `json:"success"`
		Data    []models.Commodity `json:"data"`
	}
	if err := json.Unmarshal(wLookup.Body.Bytes(), &lookupResp); err != nil {
		t.Fatalf("Failed to parse lookup JSON: %v", err)
	}
	if len(lookupResp.Data) == 0 {
		t.Fatalf("Expected filtered commodities for 'silver', got 0")
	}
}

