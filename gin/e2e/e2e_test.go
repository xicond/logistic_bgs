package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	authDatabase "logistic_bgs/apps/auth/database"
	authDtos "logistic_bgs/apps/auth/dtos"
	authHandlers "logistic_bgs/apps/auth/handlers"
	authModels "logistic_bgs/apps/auth/models"
	authServices "logistic_bgs/apps/auth/services"
	serverDatabase "logistic_bgs/apps/server/database"
	serverModels "logistic_bgs/apps/server/models"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	_ "logistic_bgs/pkg/database/sqlite"
	"logistic_bgs/pkg/jwt"
	v1 "logistic_bgs/pkg/proto/v1"

	"github.com/xuri/excelize/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// gatewayTransport simulates an API Gateway edge proxy by extracting valid JWT claims
// and injecting X-User-Id, X-User-Role, and X-User-Name upstream headers, avoiding any
// fallback logic inside microservices or routers.
type gatewayTransport struct {
	base       http.RoundTripper
	jwtService *jwt.JWTService
}

func (g *gatewayTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	if clone.Header.Get("X-User-Id") == "" {
		authHeader := strings.TrimSpace(clone.Header.Get("Authorization"))
		if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			tokenStr := strings.TrimSpace(authHeader[7:])
			claims, err := g.jwtService.ValidateAccessToken(tokenStr)
			if err == nil && claims != nil && claims.UserID > 0 {
				clone.Header.Set("X-User-Id", strconv.FormatUint(uint64(claims.UserID), 10))
				clone.Header.Set("X-User-Role", claims.Role)
				if claims.Username != "" {
					clone.Header.Set("X-User-Name", claims.Username)
				}
			}
		}
	}
	base := g.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(clone)
}

func newGatewayTestClient(jwtService *jwt.JWTService) *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &gatewayTransport{
			base:       http.DefaultTransport,
			jwtService: jwtService,
		},
	}
}

func TestEndToEndApiFlow(t *testing.T) {
	// Setup isolated test database using .env.test configuration
	cfg := config.LoadTestConfig()
	cfg.AppEnv = "development" // enables pprof profiling endpoints for E2E assertions
	if cfg.DBDriver == "sqlite" {
		cfg.DBName = filepath.Join(t.TempDir(), "e2e_test.db")
	}

	dbInstance, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("E2E database connection failed: %v", err)
	}
	_ = authDatabase.AutoMigrate(context.Background(), dbInstance)
	_ = serverDatabase.AutoMigrate(context.Background(), dbInstance, cfg.DBDriver)

	jwtService, err := jwt.NewJWTService(cfg)
	if err != nil {
		t.Fatalf("E2E JWT service initialization failed: %v", err)
	}

	// Setup Router with nil Redis client (fallback mode for isolated e2e tests)
	engine := SetupRouter(cfg, dbInstance, jwtService, nil)

	// Launch live test server
	ts := httptest.NewServer(engine)
	defer ts.Close()

	client := newGatewayTestClient(jwtService)

	// 1. E2E Ping
	t.Run("E2E GET /api/ping", func(t *testing.T) {
		resp, err := client.Get(ts.URL + cfg.GetBasePath() + "/ping")
		if err != nil {
			t.Fatalf("Ping request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected 200, got %d", resp.StatusCode)
		}

		bodyBytes, _ := io.ReadAll(resp.Body)
		var res map[string]string
		if err := json.Unmarshal(bodyBytes, &res); err != nil {
			t.Fatalf("Unmarshal ping response failed: %v", err)
		}

		if res["message"] != "pong" {
			t.Errorf("Expected message 'pong', got '%s'", res["message"])
		}
	})

	// 2. E2E Development pprof check
	t.Run("E2E GET /api/debug/pprof/", func(t *testing.T) {
		resp, err := client.Get(ts.URL + "/api/debug/pprof/")
		if err != nil {
			t.Fatalf("pprof request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 for pprof index in development, got %d", resp.StatusCode)
		}
	})

	var accessToken string
	var refreshToken string

	// 3. E2E Login - Invalid Credentials
	t.Run("E2E Login Failure", func(t *testing.T) {
		payload, _ := json.Marshal(map[string]string{
			"username": "admin",
			"password": "wrong-password-123",
		})
		resp, err := client.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewBuffer(payload))
		if err != nil {
			t.Fatalf("Login request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("Expected 403 for bad password, got %d", resp.StatusCode)
		}
	})

	// 4. E2E Login - Success
	t.Run("E2E Login Success", func(t *testing.T) {
		payload, _ := json.Marshal(map[string]string{
			"username": "admin",
			"password": "password",
		})
		resp, err := client.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewBuffer(payload))
		if err != nil {
			t.Fatalf("Login request failed: %v", err)
		}
		defer resp.Body.Close()

		bodyBytes, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("Expected 200, got %d. Body: %s", resp.StatusCode, string(bodyBytes))
		}

		var loginRes struct {
			Success bool                       `json:"success"`
			Data    authHandlers.LoginResponseData `json:"data"`
		}
		if err := json.Unmarshal(bodyBytes, &loginRes); err != nil {
			t.Fatalf("Parse login body error: %v", err)
		}

		if !loginRes.Success || loginRes.Data.AccessToken == "" || loginRes.Data.RefreshToken == "" {
			t.Fatalf("Invalid login payload received: %v", loginRes)
		}

		accessToken = loginRes.Data.AccessToken
		refreshToken = loginRes.Data.RefreshToken
	})

	// 4.1 E2E Validate Token (gRPC-Gateway REST endpoint) - Valid Token
	t.Run("E2E Validate Token - Valid Token", func(t *testing.T) {
		payload, _ := json.Marshal(map[string]string{
			"access_token": accessToken,
		})
		resp, err := client.Post(ts.URL+"/api/v1/auth/validate", "application/json", bytes.NewBuffer(payload))
		if err != nil {
			t.Fatalf("Validate request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("Expected 200, got %d", resp.StatusCode)
		}

		var validateRes struct {
			Valid       bool           `json:"valid"`
			UserID      string         `json:"user_id"`
			Permissions []string       `json:"permissions"`
			ExpiresIn   string         `json:"expires_in"`
			Errors      map[string]any `json:"errors"`
		}
		bodyBytes, _ := io.ReadAll(resp.Body)
		if err := json.Unmarshal(bodyBytes, &validateRes); err != nil {
			t.Fatalf("Parse validate response failed: %v", err)
		}

		if !validateRes.Valid {
			t.Fatalf("Expected valid=true, got false")
		}
		if validateRes.UserID != "1" {
			t.Errorf("Expected user_id='1', got '%s'", validateRes.UserID)
		}
		if validateRes.ExpiresIn == "" || validateRes.ExpiresIn == "0" {
			t.Errorf("Expected expires_in > 0, got '%s'", validateRes.ExpiresIn)
		}
		if len(validateRes.Permissions) == 0 {
			t.Errorf("Expected permissions slice to contain elements, got empty")
		}
	})

	// 4.2 E2E Validate Token - Bearer prefix
	t.Run("E2E Validate Token - Bearer prefix", func(t *testing.T) {
		payload, _ := json.Marshal(map[string]string{
			"access_token": "Bearer " + accessToken,
		})
		resp, err := client.Post(ts.URL+"/api/v1/auth/validate", "application/json", bytes.NewBuffer(payload))
		if err != nil {
			t.Fatalf("Validate request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("Expected 200, got %d", resp.StatusCode)
		}

		var validateRes struct {
			Valid  bool   `json:"valid"`
			UserID string `json:"user_id"`
		}
		bodyBytes, _ := io.ReadAll(resp.Body)
		_ = json.Unmarshal(bodyBytes, &validateRes)
		if !validateRes.Valid || validateRes.UserID != "1" {
			t.Errorf("Expected valid=true and user_id='1', got valid=%v user_id=%s", validateRes.Valid, validateRes.UserID)
		}
	})

	// 4.3 E2E Validate Token - Invalid Token
	t.Run("E2E Validate Token - Invalid Token", func(t *testing.T) {
		payload, _ := json.Marshal(map[string]string{
			"access_token": "invalid.jwt.token",
		})
		resp, err := client.Post(ts.URL+"/api/v1/auth/validate", "application/json", bytes.NewBuffer(payload))
		if err != nil {
			t.Fatalf("Validate request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("Expected 200, got %d", resp.StatusCode)
		}

		var validateRes struct {
			Valid  bool           `json:"valid"`
			Errors map[string]any `json:"errors"`
		}
		bodyBytes, _ := io.ReadAll(resp.Body)
		_ = json.Unmarshal(bodyBytes, &validateRes)
		if validateRes.Valid {
			t.Errorf("Expected valid=false for bad token, got true")
		}
		if validateRes.Errors == nil || validateRes.Errors["access_token"] == nil {
			t.Errorf("Expected access_token structured error, got %v", validateRes.Errors)
		}
	})

	// 4.4 E2E Validate Token - Missing Token
	t.Run("E2E Validate Token - Missing Token", func(t *testing.T) {
		payload, _ := json.Marshal(map[string]string{
			"access_token": "",
		})
		resp, err := client.Post(ts.URL+"/api/v1/auth/validate", "application/json", bytes.NewBuffer(payload))
		if err != nil {
			t.Fatalf("Validate request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("Expected 200, got %d", resp.StatusCode)
		}

		var validateRes struct {
			Valid  bool           `json:"valid"`
			Errors map[string]any `json:"errors"`
		}
		bodyBytes, _ := io.ReadAll(resp.Body)
		_ = json.Unmarshal(bodyBytes, &validateRes)
		if validateRes.Valid {
			t.Errorf("Expected valid=false for empty token, got true")
		}
	})

	// 4.5 E2E Direct gRPC Transport Validate Flow
	t.Run("E2E Direct gRPC Validate Transport", func(t *testing.T) {
		grpcLis, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("Failed to start test gRPC listener: %v", err)
		}
		defer grpcLis.Close()

		grpcServer := grpc.NewServer()
		authGRPCServer := authServices.NewAuthGRPCServer(dbInstance, jwtService, nil)
		v1.RegisterAuthServiceServer(grpcServer, authGRPCServer)

		go func() {
			_ = grpcServer.Serve(grpcLis)
		}()
		defer grpcServer.Stop()

		conn, err := grpc.NewClient(grpcLis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatalf("Failed to dial test gRPC server: %v", err)
		}
		defer conn.Close()

		grpcClient := v1.NewAuthServiceClient(conn)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		grpcResp, err := grpcClient.Validate(ctx, &v1.ValidateRequest{
			AccessToken: accessToken,
		})
		if err != nil {
			t.Fatalf("Direct gRPC Validate failed: %v", err)
		}

		if !grpcResp.Valid {
			t.Fatalf("Expected gRPC valid=true, got false")
		}
		if grpcResp.UserId != 1 {
			t.Errorf("Expected gRPC user_id=1, got %d", grpcResp.UserId)
		}
		if len(grpcResp.Permissions) == 0 {
			t.Errorf("Expected gRPC permissions > 0, got empty")
		}
	})

	// 5. E2E Protected Profile /me
	t.Run("E2E Protected /api/v1/auth/me", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/auth/me", nil)
		req.Header.Set("Authorization", "Bearer "+accessToken)

		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("/me request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 for authenticated /me, got %d", resp.StatusCode)
		}

		var meRes struct {
			Success bool             `json:"success"`
			Data    authDtos.UserDTO `json:"data"`
		}
		bodyBytes, _ := io.ReadAll(resp.Body)
		_ = json.Unmarshal(bodyBytes, &meRes)

		if meRes.Data.Username != "admin" {
			t.Errorf("Expected username 'admin', got '%s'", meRes.Data.Username)
		}
	})

	// 6. E2E Refresh Token Flow
	t.Run("E2E Refresh Token", func(t *testing.T) {
		payload, _ := json.Marshal(map[string]string{
			"refresh_token": refreshToken,
		})
		resp, err := client.Post(ts.URL+"/api/v1/auth/refresh", "application/json", bytes.NewBuffer(payload))
		if err != nil {
			t.Fatalf("Refresh request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("Expected 200 for refresh, got %d", resp.StatusCode)
		}

		var refreshRes struct {
			Success bool                       `json:"success"`
			Data    authHandlers.LoginResponseData `json:"data"`
		}
		bodyBytes, _ := io.ReadAll(resp.Body)
		_ = json.Unmarshal(bodyBytes, &refreshRes)

		if refreshRes.Data.AccessToken == "" {
			t.Fatalf("Empty access token after refresh")
		}

		// Update tokens
		accessToken = refreshRes.Data.AccessToken
		refreshToken = refreshRes.Data.RefreshToken
	})

	// 7. E2E Logout Flow
	t.Run("E2E Logout and Revocation", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/auth/logout", nil)
		req.Header.Set("Authorization", "Bearer "+accessToken)

		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("Logout request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 for logout, got %d", resp.StatusCode)
		}

		// Attempting to refresh using revoked token must return 403
		refreshPayload, _ := json.Marshal(map[string]string{
			"refresh_token": refreshToken,
		})
		revokedResp, err := client.Post(ts.URL+"/api/v1/auth/refresh", "application/json", bytes.NewBuffer(refreshPayload))
		if err != nil {
			t.Fatalf("Refresh after logout request failed: %v", err)
		}
		defer revokedResp.Body.Close()

		if revokedResp.StatusCode != http.StatusForbidden {
			t.Errorf("Expected 403 when using revoked refresh token, got %d", revokedResp.StatusCode)
		}
	})

	// 8. Context Cancellation Handling
	t.Run("E2E Context Cancellation Abort", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel() // immediately cancel context

		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+cfg.GetBasePath()+"/ping", nil)
		_, err := client.Do(req)
		if err == nil {
			t.Errorf("Expected error due to cancelled context, got nil")
		}
	})

	// 9. Re-login to get active session token
	var asymAccessToken string
	t.Run("E2E Login for Protected Operations", func(t *testing.T) {
		loginPayload, _ := json.Marshal(map[string]string{
			"username": "admin",
			"password": "password",
		})
		resp, err := client.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewBuffer(loginPayload))
		if err != nil {
			t.Fatalf("Login request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("Expected 200 for login, got %d", resp.StatusCode)
		}

		var res struct {
			Data authHandlers.LoginResponseData `json:"data"`
		}
		bodyBytes, _ := io.ReadAll(resp.Body)
		_ = json.Unmarshal(bodyBytes, &res)
		asymAccessToken = res.Data.AccessToken
	})

	// 10. E2E Protected Change Password Flow
	t.Run("E2E Change Password Flow", func(t *testing.T) {
		// Forbidden without token -> 403
		unauthReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/auth/change-password", bytes.NewBuffer([]byte(`{}`)))
		unauthReq.Header.Set("Content-Type", "application/json")
		unauthResp, err := client.Do(unauthReq)
		if err != nil {
			t.Fatalf("Unauth change password failed: %v", err)
		}
		unauthResp.Body.Close()
		if unauthResp.StatusCode != http.StatusForbidden {
			t.Errorf("Expected 403 without auth, got %d", unauthResp.StatusCode)
		}

		// Password confirmation mismatch -> 400
		mismatchPayload, _ := json.Marshal(map[string]string{
			"old_password":     "password",
			"new_password":     "newsecret123",
			"confirm_password": "mismatchpassword",
		})
		mismatchReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/auth/change-password", bytes.NewBuffer(mismatchPayload))
		mismatchReq.Header.Set("Authorization", "Bearer "+asymAccessToken)
		mismatchReq.Header.Set("Content-Type", "application/json")
		mismatchResp, err := client.Do(mismatchReq)
		if err != nil {
			t.Fatalf("Mismatch change password failed: %v", err)
		}
		mismatchResp.Body.Close()
		if mismatchResp.StatusCode != http.StatusBadRequest {
			t.Errorf("Expected 400 for password mismatch, got %d", mismatchResp.StatusCode)
		}

		// Wrong old password -> 400
		wrongPayload, _ := json.Marshal(map[string]string{
			"old_password":     "wrongoldpass",
			"new_password":     "newsecret123",
			"confirm_password": "newsecret123",
		})
		wrongReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/auth/change-password", bytes.NewBuffer(wrongPayload))
		wrongReq.Header.Set("Authorization", "Bearer "+asymAccessToken)
		wrongReq.Header.Set("Content-Type", "application/json")
		wrongResp, err := client.Do(wrongReq)
		if err != nil {
			t.Fatalf("Wrong old password request failed: %v", err)
		}
		wrongResp.Body.Close()
		if wrongResp.StatusCode != http.StatusBadRequest {
			t.Errorf("Expected 400 for wrong old password, got %d", wrongResp.StatusCode)
		}

		// Valid change password -> 200
		validPayload, _ := json.Marshal(map[string]string{
			"old_password":     "password",
			"new_password":     "newsecret123",
			"confirm_password": "newsecret123",
		})
		validReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/auth/change-password", bytes.NewBuffer(validPayload))
		validReq.Header.Set("Authorization", "Bearer "+asymAccessToken)
		validReq.Header.Set("Content-Type", "application/json")
		validResp, err := client.Do(validReq)
		if err != nil {
			t.Fatalf("Valid change password request failed: %v", err)
		}
		validResp.Body.Close()
		if validResp.StatusCode != http.StatusOK {
			t.Fatalf("Expected 200 for valid change password, got %d", validResp.StatusCode)
		}

		// Revert password back to "password" for downstream tests
		revertPayload, _ := json.Marshal(map[string]string{
			"old_password":     "newsecret123",
			"new_password":     "password",
			"confirm_password": "password",
		})
		revertReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/auth/change-password", bytes.NewBuffer(revertPayload))
		revertReq.Header.Set("Authorization", "Bearer "+asymAccessToken)
		revertReq.Header.Set("Content-Type", "application/json")
		revertResp, err := client.Do(revertReq)
		if err != nil {
			t.Fatalf("Revert change password request failed: %v", err)
		}
		revertResp.Body.Close()
		if revertResp.StatusCode != http.StatusOK {
			t.Fatalf("Expected 200 for revert change password, got %d", revertResp.StatusCode)
		}
	})

	// 11. PATCH /api/v1/auth/me (Update Profile)
	t.Run("E2E PATCH /api/v1/auth/me", func(t *testing.T) {
		patchPayload, _ := json.Marshal(map[string]string{
			"full_name": "Updated System Admin",
		})
		req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/auth/me", bytes.NewBuffer(patchPayload))
		req.Header.Set("Authorization", "Bearer "+asymAccessToken)
		req.Header.Set("Content-Type", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("PATCH request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 for profile update, got %d", resp.StatusCode)
		}

		var updateRes struct {
			Data authDtos.UserDTO `json:"data"`
		}
		bodyBytes, _ := io.ReadAll(resp.Body)
		_ = json.Unmarshal(bodyBytes, &updateRes)

		if updateRes.Data.FullName != "Updated System Admin" {
			t.Errorf("Expected updated full name, got '%s'", updateRes.Data.FullName)
		}
	})

	// 12. E2E Client CRUD Flow
	t.Run("E2E Client CRUD Lifecycle", func(t *testing.T) {
		// A. Create Client Validation Failure
		badPayload, _ := json.Marshal(map[string]any{
			"nama": "",
			"kurs": "invalid_kurs",
			"shipments": []map[string]any{
				{"shipment": "domestic", "weight_type": "invalid_weight"},
			},
		})
		badReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/clients", bytes.NewBuffer(badPayload))
		badReq.Header.Set("Authorization", "Bearer "+asymAccessToken)
		badReq.Header.Set("Content-Type", "application/json")
		badResp, err := client.Do(badReq)
		if err != nil {
			t.Fatalf("Validation test request failed: %v", err)
		}
		defer badResp.Body.Close()

		if badResp.StatusCode != http.StatusBadRequest {
			t.Errorf("Expected 400 for bad client payload, got %d", badResp.StatusCode)
		}

		var valErrRes struct {
			Status bool                `json:"status"`
			Errors map[string][]string `json:"errors"`
		}
		badBytes, _ := io.ReadAll(badResp.Body)
		_ = json.Unmarshal(badBytes, &valErrRes)
		if valErrRes.Status != false {
			t.Errorf("Expected validation status false, got true")
		}
		if len(valErrRes.Errors["nama"]) == 0 {
			t.Errorf("Expected error for 'nama', got %v", valErrRes.Errors)
		}
		if len(valErrRes.Errors["kurs"]) == 0 {
			t.Errorf("Expected error for 'kurs', got %v", valErrRes.Errors)
		}
		if len(valErrRes.Errors["shipments[0].weight_type"]) == 0 && len(valErrRes.Errors["weight_type"]) == 0 {
			t.Errorf("Expected error for 'shipments[0].weight_type', got %v", valErrRes.Errors)
		}

		// B. Create Valid Client
		createPayload, _ := json.Marshal(map[string]string{
			"nama":   "PT Global Forwarding Indonesia",
			"npwp":   "02.345.678.9-012.000",
			"kurs":   "ondemand",
			"alamat": "Tanjung Priok, Jakarta Utara",
		})
		createReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/clients", bytes.NewBuffer(createPayload))
		createReq.Header.Set("Authorization", "Bearer "+asymAccessToken)
		createReq.Header.Set("Content-Type", "application/json")
		createResp, err := client.Do(createReq)
		if err != nil {
			t.Fatalf("Create client request failed: %v", err)
		}
		defer createResp.Body.Close()

		if createResp.StatusCode != http.StatusCreated {
			createBytes, _ := io.ReadAll(createResp.Body)
			t.Fatalf("Expected 201 for client create, got %d. Body: %s", createResp.StatusCode, string(createBytes))
		}

		var createRes struct {
			Data serverModels.Client `json:"data"`
		}
		createBytes, _ := io.ReadAll(createResp.Body)
		_ = json.Unmarshal(createBytes, &createRes)
		clientID := createRes.Data.ClientID
		if clientID == 0 {
			t.Fatalf("Expected clientID > 0, got 0")
		}
		if createRes.Data.Kurs != serverModels.KursOnDemand {
			t.Errorf("Expected kurs 'ondemand', got '%s'", createRes.Data.Kurs)
		}

		// C. List Clients
		listReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/clients?page=1&limit=10&search=Global", nil)
		listReq.Header.Set("Authorization", "Bearer "+asymAccessToken)
		listResp, err := client.Do(listReq)
		if err != nil {
			t.Fatalf("List client request failed: %v", err)
		}
		defer listResp.Body.Close()

		if listResp.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 for list client, got %d", listResp.StatusCode)
		}

		// C.2 List Reference Clients (GET /api/v1/clients/list)
		refReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/clients/list?nama=Global", nil)
		refReq.Header.Set("Authorization", "Bearer "+asymAccessToken)
		refResp, err := client.Do(refReq)
		if err != nil {
			t.Fatalf("List reference client request failed: %v", err)
		}
		defer refResp.Body.Close()

		if refResp.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 for list reference client, got %d", refResp.StatusCode)
		}

		var refRes struct {
			Data []struct {
				ClientID uint   `json:"client_id"`
				Nama     string `json:"nama"`
				Kurs     string `json:"kurs"`
			} `json:"data"`
		}
		refBytes, _ := io.ReadAll(refResp.Body)
		_ = json.Unmarshal(refBytes, &refRes)
		if len(refRes.Data) == 0 {
			t.Errorf("Expected at least 1 reference item, got 0")
		} else {
			found := false
			for _, item := range refRes.Data {
				if item.ClientID == clientID {
					found = true
					if item.Nama != "PT Global Forwarding Indonesia" {
						t.Errorf("Expected nama 'PT Global Forwarding Indonesia', got '%s'", item.Nama)
					}
					if item.Kurs != "ondemand" {
						t.Errorf("Expected kurs 'ondemand', got '%s'", item.Kurs)
					}
				}
			}
			if !found {
				t.Errorf("Created client with ID %d not found in reference list", clientID)
			}
		}

		// Verify filtering by client_id
		refByIDReq, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/clients/list?client_id=%d", ts.URL, clientID), nil)
		refByIDReq.Header.Set("Authorization", "Bearer "+asymAccessToken)
		refByIDResp, err := client.Do(refByIDReq)
		if err != nil {
			t.Fatalf("List reference client by ID request failed: %v", err)
		}
		defer refByIDResp.Body.Close()
		if refByIDResp.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 for list reference by ID, got %d", refByIDResp.StatusCode)
		}
		var refByIDRes struct {
			Data []struct {
				ClientID uint   `json:"client_id"`
				Nama     string `json:"nama"`
				Kurs     string `json:"kurs"`
			} `json:"data"`
		}
		refByIDBytes, _ := io.ReadAll(refByIDResp.Body)
		_ = json.Unmarshal(refByIDBytes, &refByIDRes)
		if len(refByIDRes.Data) != 1 || refByIDRes.Data[0].ClientID != clientID {
			t.Errorf("Expected exactly 1 item for client_id=%d, got %+v", clientID, refByIDRes.Data)
		}

		// D. Update Client (PATCH)
		patchPayload, _ := json.Marshal(map[string]any{
			"kurs":           "ondemand",
			"shipments": []map[string]any{
				{"shipment": "domestic", "weight_type": "troyounce", "troyounce_rate": 32.151},
			},
		})
		patchReq, _ := http.NewRequest(http.MethodPatch, fmt.Sprintf("%s/api/v1/clients/%d", ts.URL, clientID), bytes.NewBuffer(patchPayload))
		patchReq.Header.Set("Authorization", "Bearer "+asymAccessToken)
		patchReq.Header.Set("Content-Type", "application/json")
		patchResp, err := client.Do(patchReq)
		if err != nil {
			t.Fatalf("Update client request failed: %v", err)
		}
		defer patchResp.Body.Close()

		if patchResp.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 for update client, got %d", patchResp.StatusCode)
		}

		var patchRes struct {
			Data serverModels.Client `json:"data"`
		}
		patchBytes, _ := io.ReadAll(patchResp.Body)
		_ = json.Unmarshal(patchBytes, &patchRes)
		if patchRes.Data.Kurs != serverModels.KursOnDemand {
			t.Errorf("Expected Kurs=ondemand, got %s", patchRes.Data.Kurs)
		}
		dom := patchRes.Data.ShipmentConfig(serverModels.ShipmentDomestic)
		if dom == nil || dom.WeightType != serverModels.WeightTroyounce {
			t.Errorf("Expected domestic WeightType=troyounce, got %+v", dom)
		}
		if dom == nil || dom.TroyounceRate == nil || *dom.TroyounceRate != 32.151 {
			t.Errorf("Expected domestic TroyounceRate=32.151, got %+v", dom)
		}

		// E. Delete Client (Soft delete)
		delReq, _ := http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/v1/clients/%d", ts.URL, clientID), nil)
		delReq.Header.Set("Authorization", "Bearer "+asymAccessToken)
		delResp, err := client.Do(delReq)
		if err != nil {
			t.Fatalf("Delete client request failed: %v", err)
		}
		defer delResp.Body.Close()

		if delResp.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 for delete client, got %d", delResp.StatusCode)
		}

		// F. Verify deleted client returns 404
		getReq, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/clients/%d", ts.URL, clientID), nil)
		getReq.Header.Set("Authorization", "Bearer "+asymAccessToken)
		getResp, err := client.Do(getReq)
		if err != nil {
			t.Fatalf("Get deleted client request failed: %v", err)
		}
		defer getResp.Body.Close()

		if getResp.StatusCode != http.StatusNotFound {
			t.Errorf("Expected 404 for deleted client, got %d", getResp.StatusCode)
		}
	})

	// 13. DELETE /api/v1/auth/me (Soft Delete)
	t.Run("E2E DELETE /api/v1/auth/me (Soft Delete)", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/auth/me", nil)
		req.Header.Set("Authorization", "Bearer "+asymAccessToken)

		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("DELETE request failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 for account soft-delete, got %d", resp.StatusCode)
		}

		// Subsequent login must now fail because user has been soft-deleted!
		loginPayload, _ := json.Marshal(map[string]string{
			"username": "admin",
			"password": "password",
		})
		subsequentResp, err := client.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewBuffer(loginPayload))
		if err != nil {
			t.Fatalf("Subsequent login request failed: %v", err)
		}
		defer subsequentResp.Body.Close()

		if subsequentResp.StatusCode != http.StatusForbidden {
			t.Errorf("Expected 403 for deleted user login, got %d", subsequentResp.StatusCode)
		}

		// Restore admin user so development environment and manual logins remain functional
		_ = dbInstance.DB.Unscoped().Model(&authModels.User{}).Where("username = ?", "admin").Update("deleted_at", nil).Error
	})
}

func TestRBACE2EFlow(t *testing.T) {
	// Setup isolated test database
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "rbac_e2e_test.db")

	cfg := config.LoadTestConfig()
	cfg.AppEnv = "development"
	cfg.DBDriver = "sqlite"
	cfg.DBName = dbPath

	dbInstance, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("RBAC E2E database connection failed: %v", err)
	}
	_ = authDatabase.AutoMigrate(context.Background(), dbInstance)
	_ = serverDatabase.AutoMigrate(context.Background(), dbInstance, cfg.DBDriver)

	jwtService, err := jwt.NewJWTService(cfg)
	if err != nil {
		t.Fatalf("RBAC E2E JWT service initialization failed: %v", err)
	}

	router := SetupRouter(cfg, dbInstance, jwtService, nil)
	ts := httptest.NewServer(router)
	defer ts.Close()

	client := newGatewayTestClient(jwtService)

	// Seed test role "Staff" and test user "staff_user"
	staffRole := authModels.Role{Name: "Staff", Description: "Support staff"}
	if err := dbInstance.DB.Create(&staffRole).Error; err != nil {
		t.Fatalf("Failed to create staff role: %v", err)
	}

	staffUser := authModels.User{Username: "staff_user", FullName: "Staff User", PasswordHash: "hashed", Role: "user"}
	if err := dbInstance.DB.Create(&staffUser).Error; err != nil {
		t.Fatalf("Failed to create staff user: %v", err)
	}

	// 1. Authenticate as seeded admin user
	loginBody, _ := json.Marshal(map[string]string{
		"username": "admin",
		"password": "password",
	})
	resp, err := client.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewBuffer(loginBody))
	if err != nil {
		t.Fatalf("Admin login request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Admin login returned status %d", resp.StatusCode)
	}

	var loginData struct {
		Data authHandlers.LoginResponseData `json:"data"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&loginData)
	token := loginData.Data.AccessToken

	// 2. GET /api/v1/roles
	t.Run("E2E List Roles", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/roles", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err := client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("List roles failed: %v, status: %d", err, r.StatusCode)
		}
		defer r.Body.Close()
	})

	// 3. GET /api/v1/permissions
	t.Run("E2E List Permissions", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/permissions", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err := client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("List permissions failed: %v, status: %d", err, r.StatusCode)
		}
		defer r.Body.Close()
	})

	// 4. Role Permissions CRUD: Assign, List, Sync, Delete
	t.Run("E2E Role Permissions CRUD", func(t *testing.T) {
		// A. Assign role permission
		assignPayload, _ := json.Marshal(map[string]interface{}{
			"role_id":       staffRole.ID,
			"permission_id": 1,
		})
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/role-permissions", bytes.NewBuffer(assignPayload))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err := client.Do(req)
		if err != nil || (r.StatusCode != http.StatusOK && r.StatusCode != http.StatusCreated) {
			t.Fatalf("Assign role-permission failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()

		// B. List role permissions with filter
		req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/role-permissions?role_id=%d", ts.URL, staffRole.ID), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("List role-permissions failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()

		// C. Sync role permissions
		syncPayload, _ := json.Marshal(map[string]interface{}{
			"role_id":        staffRole.ID,
			"permission_ids": []uint{1, 2},
		})
		req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/role-permissions/sync", bytes.NewBuffer(syncPayload))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Sync role-permissions failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()

		// D. Delete role permission
		delURL := fmt.Sprintf("%s/api/v1/role-permissions/%d/1", ts.URL, staffRole.ID)
		req, _ = http.NewRequest(http.MethodDelete, delURL, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Delete role-permission failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()
	})

	// 5. User Roles CRUD: Assign, List, Sync, Delete
	t.Run("E2E User Roles CRUD", func(t *testing.T) {
		// A. Assign user role
		assignPayload, _ := json.Marshal(map[string]interface{}{
			"user_id": staffUser.ID,
			"role_id": staffRole.ID,
		})
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/user-roles", bytes.NewBuffer(assignPayload))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err := client.Do(req)
		if err != nil || (r.StatusCode != http.StatusOK && r.StatusCode != http.StatusCreated) {
			t.Fatalf("Assign user-role failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()

		// B. List user roles with filter
		req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/user-roles?user_id=%d", ts.URL, staffUser.ID), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("List user-roles failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()

		// C. Sync user roles
		syncPayload, _ := json.Marshal(map[string]interface{}{
			"user_id":  staffUser.ID,
			"role_ids": []uint{staffRole.ID},
		})
		req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/user-roles/sync", bytes.NewBuffer(syncPayload))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Sync user-roles failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()

		// D. Delete user role
		delUserRoleURL := fmt.Sprintf("%s/api/v1/user-roles/%d/%d", ts.URL, staffUser.ID, staffRole.ID)
		req, _ = http.NewRequest(http.MethodDelete, delUserRoleURL, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Delete user-role failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()
	})

	// 6. User Management CRUD: List, Create, Read, Update, Assign Roles, Delete
	t.Run("E2E User Management CRUD", func(t *testing.T) {
		// A. List users
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/users?page=1&limit=10", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err := client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("List users failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()

		// B. Create user with role assignment
		createBody, _ := json.Marshal(map[string]interface{}{
			"username":  "e2e_worker",
			"password":  "WorkerPass123!",
			"full_name": "E2E Worker",
			"role":      "operator",
			"is_active": true,
			"role_ids":  []uint{staffRole.ID},
		})
		req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/users", bytes.NewBuffer(createBody))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusCreated {
			t.Fatalf("Create user failed: %v, status: %d", err, r.StatusCode)
		}

		var createResp struct {
			Data struct {
				ID uint `json:"id"`
			} `json:"data"`
		}
		_ = json.NewDecoder(r.Body).Decode(&createResp)
		_ = r.Body.Close()
		newUID := createResp.Data.ID
		if newUID == 0 {
			t.Fatalf("Created user ID should not be 0")
		}

		// C. Read user by ID
		req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/users/%d", ts.URL, newUID), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Get user by ID failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()

		// D. Update user
		updBody, _ := json.Marshal(map[string]interface{}{
			"full_name": "E2E Worker Updated",
		})
		req, _ = http.NewRequest(http.MethodPatch, fmt.Sprintf("%s/api/v1/users/%d", ts.URL, newUID), bytes.NewBuffer(updBody))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Update user failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()

		// E. Assign roles to user
		assignBody, _ := json.Marshal(map[string]interface{}{
			"role_ids": []uint{staffRole.ID},
		})
		req, _ = http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/v1/users/%d/roles", ts.URL, newUID), bytes.NewBuffer(assignBody))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Assign roles to user failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()

		// F. Delete user
		req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/v1/users/%d", ts.URL, newUID), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Delete user failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()
	})

	// 9. Activity Module E2E CRUD, Filter & Excel Import Flow
	t.Run("Activity Module E2E CRUD, Filter & Excel Import Flow", func(t *testing.T) {
		// A. Seed Client
		custPayload, _ := json.Marshal(map[string]interface{}{
			"nama": "PT. Luvitasindo",
			"kurs": "kmk",
		})
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/clients", bytes.NewBuffer(custPayload))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err := client.Do(req)
		if err != nil || r.StatusCode != http.StatusCreated {
			t.Fatalf("Failed to seed client for activity test: %v, status: %d", err, r.StatusCode)
		}
		var custRes map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&custRes)
		_ = r.Body.Close()
		cData := custRes["data"].(map[string]interface{})
		clientID := uint(cData["client_id"].(float64))

		// B. Create Activity with Matching Client
		actPayload, _ := json.Marshal(map[string]interface{}{
			"client":         "Luvitasindo, PT",
			"instruction_no": "CGO01260712002",
			"or_number":      "106300360827,106733152112",
			"from":           "Jakarta",
			"to":             "Medan",
			"method":         "Air Cargo",
			"shipment":       "Domestic",
			"start":          "2026-07-13",
			"due":            "2026-07-14",
		})
		req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/activities", bytes.NewBuffer(actPayload))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusCreated {
			t.Fatalf("Failed to create activity: %v, status: %d", err, r.StatusCode)
		}
		var actRes map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&actRes)
		_ = r.Body.Close()
		actData := actRes["data"].(map[string]interface{})
		actID := uint(actData["id"].(float64))

		if actData["client_id"] == nil || uint(actData["client_id"].(float64)) != clientID {
			t.Errorf("Expected client_id=%d, got %v", clientID, actData["client_id"])
		}

		// C. Create Activity with Unmatched Client (should leave client_id null)
		unmatchedPayload, _ := json.Marshal(map[string]interface{}{
			"client":         "Independent Cargo Nonmember",
			"instruction_no": "CGO09999999999",
			"or_number":      "109999999999",
			"from":           "Semarang",
			"to":             "Bali",
			"start":          "2026-07-20",
			"due":            "2026-07-21",
		})
		req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/activities", bytes.NewBuffer(unmatchedPayload))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusCreated {
			t.Fatalf("Failed to create unmatched activity: %v, status: %d", err, r.StatusCode)
		}
		var unmatchedRes map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&unmatchedRes)
		_ = r.Body.Close()
		unmatchedData := unmatchedRes["data"].(map[string]interface{})
		if unmatchedData["client_id"] != nil {
			t.Errorf("Expected nil client_id, got %v", unmatchedData["client_id"])
		}

		// D. Filter Activities
		filters := []string{
			"?client=Luvitasindo",
			"?instruction_no=CGO01260712002",
			"?or_number=106300360827",
			"?from=Jakarta",
			"?to=Medan",
			"?start=2026-07-13&due=2026-07-14",
		}
		for _, q := range filters {
			req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/activities"+q, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			r, err = client.Do(req)
			if err != nil || r.StatusCode != http.StatusOK {
				t.Fatalf("Filter %s failed: %v, status: %d", q, err, r.StatusCode)
			}
			var listRes struct {
				Data       []map[string]interface{} `json:"data"`
				Pagination struct {
					Total int64 `json:"total"`
				} `json:"pagination"`
			}
			_ = json.NewDecoder(r.Body).Decode(&listRes)
			_ = r.Body.Close()
			if listRes.Pagination.Total < 1 {
				t.Errorf("Expected results for filter %s, got 0", q)
			}
		}

		// E. Update Activity
		updPayload, _ := json.Marshal(map[string]interface{}{
			"category": "Precious Metals",
		})
		req, _ = http.NewRequest(http.MethodPatch, fmt.Sprintf("%s/api/v1/activities/%d", ts.URL, actID), bytes.NewBuffer(updPayload))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Update activity failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()

		// F. Delete Activity
		req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/v1/activities/%d", ts.URL, actID), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Delete activity failed: %v, status: %d", err, r.StatusCode)
		}
		_ = r.Body.Close()

		// G. Excelize Import Endpoint Test
		f := excelize.NewFile()
		sheet := "Cargo Activity"
		f.SetSheetName("Sheet1", sheet)
		f.SetCellValue(sheet, "B3", "Client")
		f.SetCellValue(sheet, "I3", "From")
		f.SetCellValue(sheet, "J3", "To")
		f.SetCellValue(sheet, "P3", "Instruction No.")
		f.SetCellValue(sheet, "Q3", "OR Number")
		// Row 6 (Matched)
		f.SetCellValue(sheet, "B6", "PT. Luvitasindo")
		f.SetCellValue(sheet, "I6", "Jakarta")
		f.SetCellValue(sheet, "J6", "Medan")
		f.SetCellValue(sheet, "P6", "CGO_E2E_001")
		f.SetCellValue(sheet, "Q6", "OR_E2E_001")
		// Row 7 (Unmatched)
		f.SetCellValue(sheet, "B7", "Unregistered E2E Client")
		f.SetCellValue(sheet, "I7", "Surabaya")
		f.SetCellValue(sheet, "J7", "Bali")
		f.SetCellValue(sheet, "P7", "CGO_E2E_002")
		f.SetCellValue(sheet, "Q7", "OR_E2E_002")
		// Row 8 (Missing instruction no -> warning collected)
		f.SetCellValue(sheet, "B8", "Faulty E2E Client")

		var excelBuf bytes.Buffer
		f.Write(&excelBuf)

		body := &bytes.Buffer{}
		writer := multipart.NewWriter(body)
		part, _ := writer.CreateFormFile("file", "e2e_import.xlsx")
		part.Write(excelBuf.Bytes())
		writer.Close()

		req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/activities/import", body)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Excel import failed: %v, status: %d", err, r.StatusCode)
		}
		var importRes map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&importRes)
		_ = r.Body.Close()

		resData := importRes["data"].(map[string]interface{})
		if resData["imported_count"].(float64) != 2 {
			t.Errorf("Expected 2 imported records, got %v", resData["imported_count"])
		}
		if resData["error_count"].(float64) != 1 {
			t.Errorf("Expected 1 warning record, got %v", resData["error_count"])
		}

		// Re-upload with same Instruction No. (CGO_E2E_001) to verify update behavior
		fUpd := excelize.NewFile()
		fUpd.SetSheetName("Sheet1", sheet)
		fUpd.SetCellValue(sheet, "B3", "Client")
		fUpd.SetCellValue(sheet, "I3", "From")
		fUpd.SetCellValue(sheet, "J3", "To")
		fUpd.SetCellValue(sheet, "P3", "Instruction No.")
		fUpd.SetCellValue(sheet, "Q3", "OR Number")
		fUpd.SetCellValue(sheet, "B6", "PT. Bank CIMB Niaga, Tbk")
		fUpd.SetCellValue(sheet, "I6", "Jakarta")
		fUpd.SetCellValue(sheet, "J6", "Balikpapan")
		fUpd.SetCellValue(sheet, "P6", "CGO_E2E_001")
		fUpd.SetCellValue(sheet, "Q6", "OR_E2E_001_UPDATED")

		var excelUpdBuf bytes.Buffer
		fUpd.Write(&excelUpdBuf)

		bodyUpd := &bytes.Buffer{}
		writerUpd := multipart.NewWriter(bodyUpd)
		partUpd, _ := writerUpd.CreateFormFile("file", "e2e_update.xlsx")
		partUpd.Write(excelUpdBuf.Bytes())
		writerUpd.Close()

		req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/activities/import", bodyUpd)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", writerUpd.FormDataContentType())
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Excel re-upload update failed: %v, status: %d", err, r.StatusCode)
		}
		var importUpdRes map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&importUpdRes)
		_ = r.Body.Close()

		resUpdData := importUpdRes["data"].(map[string]interface{})
		if resUpdData["imported_count"].(float64) != 1 {
			t.Errorf("Expected 1 imported/updated record on re-upload, got %v", resUpdData["imported_count"])
		}

		var actCheck serverModels.Activity
		if err := dbInstance.DB.First(&actCheck, "instruction_no = ?", "CGO_E2E_001").Error; err != nil {
			t.Fatalf("Failed to fetch upserted activity in e2e: %v", err)
		}
		if actCheck.ORNumber != "OR_E2E_001_UPDATED" {
			t.Errorf("Expected ORNumber 'OR_E2E_001_UPDATED', got '%s'", actCheck.ORNumber)
		}
		if actCheck.ToLocation != "Balikpapan" {
			t.Errorf("Expected ToLocation 'Balikpapan', got '%s'", actCheck.ToLocation)
		}
	})

	t.Run("Quotations E2E & Hierarchical Wildcard Permissions Flow", func(t *testing.T) {
		// 1. Create Client for Quotation
		clientBody, _ := json.Marshal(map[string]string{
			"nama": "PT Amman Mineral Nusa Tenggara (E2E)",
			"kurs": "kmk",
			"npwp": "02.345.678.9-012.000",
		})
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/clients", bytes.NewBuffer(clientBody))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err := client.Do(req)
		if err != nil || r.StatusCode != http.StatusCreated {
			t.Fatalf("Failed to create client in E2E: %v, status: %d", err, r.StatusCode)
		}
		var clientRes map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&clientRes)
		_ = r.Body.Close()
		clientData := clientRes["data"].(map[string]interface{})
		clientID := uint(clientData["client_id"].(float64))

		// 2. Create International Quotation (PDF 2 structure: Jakarta - Hongkong by SQ & CX)
		rateHandling1 := 2805.00
		rateFreight1 := 5.78
		rateMAWB := 52.59
		rateTerminal := 0.95

		quoPayload := map[string]interface{}{
			"client_id":          clientID,
			"client_name":        "PT Amman Mineral Nusa Tenggara (E2E)",
			"quotation_no":       "447/COM-EX/III2025/AMNT",
			"shipping_method":    "Air International",
			"commodity":          []string{"Silver"},
			"quotation_validity": "20th May 2099",
			"validity_date":      "2099-12-31",
			"remark":             "E2E Note Reference #001",
			"status":             "Draft",
			"routes": []map[string]interface{}{
				{
					"route_name":       "Jakarta - Hongkong by SQ",
					"carrier_code":     "SQ",
					"route_type":       "export",
					"origin_name":      "Jakarta",
					"destination_name": "Hongkong",
					"sort_order":       1,
					"pricing_items": []map[string]interface{}{
						{
							"charge_name":   "Handling Charge",
							"rate_amount":   rateHandling1,
							"charge_denom":  "USD",
							"charge_matrix": "per_shipment",
							"sort_order":    1,
						},
						{
							"charge_name":   "Cargo Terminal / kg",
							"rate_amount":   rateTerminal,
							"charge_denom":  "USD",
							"charge_matrix": "per_kg",
							"sort_order":    2,
						},
						{
							"charge_name":    "Airfreight 10Kg-99Kg",
							"min_value_tier": 10,
							"max_value_tier": 99,
							"rate_amount":    rateFreight1,
							"charge_denom":   "USD",
							"charge_matrix":  "per_kg",
							"sort_order":     3,
						},
						{
							"charge_name":   "MAWB Fee",
							"rate_amount":   rateMAWB,
							"charge_denom":  "USD",
							"charge_matrix": "per_shipment",
							"sort_order":    4,
						},
					},
				},
				{
					"route_name":       "Jakarta - Hongkong by CX",
					"carrier_code":     "CX",
					"route_type":       "export",
					"origin_name":      "Jakarta",
					"destination_name": "Hongkong",
					"sort_order":       2,
					"pricing_items": []map[string]interface{}{
						{
							"charge_name":   "Handling Charge",
							"rate_amount":   2805.15,
							"charge_denom":  "USD",
							"charge_matrix": "per_shipment",
							"sort_order":    1,
						},
						{
							"charge_name":    "Secure Transport Asuransi",
							"min_value_tier": 10000,
							"max_value_tier": 500000,
							"rate_amount":    0.005,
							"charge_denom":   "Percent",
							"charge_matrix":  "per_value",
							"sort_order":     2,
						},
					},
				},
			},
		}

		// 2.a Reject invalid tiering on per_shipment
		invalidQuoPayload := map[string]interface{}{
			"client_id":       clientID,
			"client_name":     "PT AMNT",
			"quotation_no":    "INVALID-TIER-TEST",
			"shipping_method": "Air International",
			"commodity":       []string{"Silver"},
			"routes": []map[string]interface{}{
				{
					"route_name": "Jakarta - Bali",
					"pricing_items": []map[string]interface{}{
						{
							"charge_name":    "Handling with invalid tier",
							"min_value_tier": 100,
							"max_value_tier": 500,
							"rate_amount":    100.0,
							"charge_denom":   "USD",
							"charge_matrix":  "per_shipment", // Not allowed to have tiers!
							"sort_order":     1,
						},
					},
				},
			},
		}
		invBytes, _ := json.Marshal(invalidQuoPayload)
		req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/quotations", bytes.NewBuffer(invBytes))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusBadRequest {
			t.Fatalf("Expected 400 Bad Request when setting tiers on per_shipment, got status: %d", r.StatusCode)
		}
		_ = r.Body.Close()

		quoBytes, _ := json.Marshal(quoPayload)
		req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/quotations", bytes.NewBuffer(quoBytes))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusCreated {
			t.Fatalf("Failed to create quotation in E2E: %v, status: %d", err, r.StatusCode)
		}
		var quoRes map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&quoRes)
		_ = r.Body.Close()
		quoData := quoRes["data"].(map[string]interface{})
		quoID := uint(quoData["quotation_id"].(float64))

		// 3. Verify Get by ID
		req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/quotations/%d", ts.URL, quoID), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Failed to get quotation by id in E2E: %v, status: %d", err, r.StatusCode)
		}
		var quoDetail map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&quoDetail)
		_ = r.Body.Close()
		detailData := quoDetail["data"].(map[string]interface{})
		if detailData["remark"] != "E2E Note Reference #001" {
			t.Errorf("Expected remark 'E2E Note Reference #001', got '%v'", detailData["remark"])
		}
		routesList := detailData["routes"].([]interface{})
		if len(routesList) != 2 {
			t.Errorf("Expected 2 routes in quotation, got %d", len(routesList))
		}
		r2 := routesList[1].(map[string]interface{})
		if _, hasDesc := r2["description"]; hasDesc {
			t.Errorf("QuotationRoute must not have description property")
		}
		piList := r2["pricing_items"].([]interface{})
		if len(piList) < 2 {
			t.Fatalf("Expected at least 2 pricing items in route 2")
		}
		insItem := piList[1].(map[string]interface{})
		if insItem["charge_name"] != "Secure Transport Asuransi" {
			t.Errorf("Expected charge_name 'Secure Transport Asuransi', got %v", insItem["charge_name"])
		}
		if insRate, ok := insItem["rate_amount"].(float64); !ok || insRate != 0.005 {
			t.Errorf("Expected rate_amount 0.005, got %v", insItem["rate_amount"])
		}
		if insItem["charge_denom"] != "Percent" {
			t.Errorf("Expected charge_denom 'Percent', got %v", insItem["charge_denom"])
		}

		// 4. Verify List By Client (1 to Many per client)
		req, _ = http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/quotations/client/%d", ts.URL, clientID), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("Failed to get client quotations in E2E: %v, status: %d", err, r.StatusCode)
		}
		var clientQuoRes map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&clientQuoRes)
		_ = r.Body.Close()
		clientQuos := clientQuoRes["data"].([]interface{})
		if len(clientQuos) != 1 {
			t.Errorf("Expected 1 quotation for client %d, got %d", clientID, len(clientQuos))
		}

		// 5. Test Hierarchical Permission Matching in E2E:
		// Create a user with role granted "quotation:*"
		userWildcard := authModels.User{Username: "wildcard_quo_e2e", Role: "officer", IsActive: true}
		_ = userWildcard.SetPassword("password")
		dbInstance.DB.Create(&userWildcard)
		roleQuo := authModels.Role{Name: "QuotationAllRole"}
		dbInstance.DB.Create(&roleQuo)
		dbInstance.DB.Create(&authModels.UserRole{UserID: userWildcard.ID, RoleID: roleQuo.ID})

		var pQuoStar authModels.Permission
		if err := dbInstance.DB.Where("slug = ?", "quotation:*").First(&pQuoStar).Error; err != nil {
			pQuoStar = authModels.Permission{Resource: "quotation", Action: "all", Slug: "quotation:*"}
			dbInstance.DB.Create(&pQuoStar)
		}
		dbInstance.DB.Create(&authModels.RolePermission{RoleID: roleQuo.ID, PermissionID: pQuoStar.ID})

		tokPair, _ := jwtService.GenerateTokenPair(&userWildcard)
		wildcardToken := tokPair.AccessToken

		// Wildcard token can access GET /quotations
		req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/quotations", nil)
		req.Header.Set("Authorization", "Bearer "+wildcardToken)
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 OK for wildcard quotation:* token on GET /quotations, got status %d", r.StatusCode)
		}
		_ = r.Body.Close()

		// Wildcard token can update PATCH /quotations/:id
		updPayload, _ := json.Marshal(map[string]interface{}{
			"status": "Accepted",
			"remark": "Updated E2E Note Reference #002",
		})
		req, _ = http.NewRequest(http.MethodPatch, fmt.Sprintf("%s/api/v1/quotations/%d", ts.URL, quoID), bytes.NewBuffer(updPayload))
		req.Header.Set("Authorization", "Bearer "+wildcardToken)
		req.Header.Set("Content-Type", "application/json")
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 OK for wildcard quotation:* token on PATCH /quotations/:id, got status %d", r.StatusCode)
		}
		var patchRes map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&patchRes)
		_ = r.Body.Close()
		patchData, _ := patchRes["data"].(map[string]interface{})
		if patchData != nil && patchData["remark"] != "Updated E2E Note Reference #002" {
			t.Errorf("Expected updated remark 'Updated E2E Note Reference #002', got '%v'", patchData["remark"])
		}

		// Wildcard token CANNOT access GET /users (no user_login:read permission) -> 403 Forbidden
		req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/users", nil)
		req.Header.Set("Authorization", "Bearer "+wildcardToken)
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusForbidden {
			t.Errorf("Expected 403 Forbidden for wildcard quotation:* token on GET /users, got status %d", r.StatusCode)
		}
		_ = r.Body.Close()

		// Revert to Draft before Delete test (since Accepted quotations are locked from deletion)
		revertPayload, _ := json.Marshal(map[string]interface{}{
			"status": "Draft",
		})
		req, _ = http.NewRequest(http.MethodPatch, fmt.Sprintf("%s/api/v1/quotations/%d", ts.URL, quoID), bytes.NewBuffer(revertPayload))
		req.Header.Set("Authorization", "Bearer "+wildcardToken)
		req.Header.Set("Content-Type", "application/json")
		r, _ = client.Do(req)
		_ = r.Body.Close()

		// 6. Delete Quotation
		req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/v1/quotations/%d", ts.URL, quoID), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		r, err = client.Do(req)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 OK for delete quotation in E2E, got status %d", r.StatusCode)
		}
		_ = r.Body.Close()

		// 7. Test PDF Import
		pdfCandidates := []string{
			filepath.Join("..", "..", "python", "quotation_449.pdf"),
			filepath.Join("..", "python", "quotation_449.pdf"),
			filepath.Join("python", "quotation_449.pdf"),
		}
		var validPdf string
		for _, p := range pdfCandidates {
			if _, err := os.Stat(p); err == nil {
				validPdf = p
				break
			}
		}

		if validPdf != "" {
			fileBytes, err := os.ReadFile(validPdf)
			if err == nil {
				body := &bytes.Buffer{}
				writer := multipart.NewWriter(body)
				part, _ := writer.CreateFormFile("file", filepath.Base(validPdf))
				part.Write(fileBytes)
				_ = writer.WriteField("client_id", fmt.Sprintf("%d", clientID))
				writer.Close()

				req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/quotations/import-pdf", body)
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", writer.FormDataContentType())
				pdfClient := &http.Client{Timeout: 30 * time.Second, Transport: client.Transport}
				r, err = pdfClient.Do(req)
				if err != nil {
					t.Fatalf("Failed to execute request for PDF import: %v", err)
				}
				if r.StatusCode != http.StatusCreated {
					t.Fatalf("Expected 201 Created for PDF import in E2E, got status %d", r.StatusCode)
				}
				_ = r.Body.Close()
			}
		}

		// 8. Test Proforma Generation
		t.Run("Generate Proforma API", func(t *testing.T) {
			profStart := "2026-07-01"
			profDue := "2026-07-05"

			// Create a dedicated activity for proforma test
			actPayload := map[string]any{
				"client_id":      clientID,
				"client":         "PT Amman Mineral Nusa Tenggara (E2E)",
				"instruction_no": fmt.Sprintf("CGO-PROF-%d", time.Now().UnixNano()),
				"or_number":      "OR-PROF-001",
				"from":           "Benete",
				"to":             "Jakarta",
				"shipment":       "Domestic",
				"start":          profStart,
				"due":            profDue,
				"weight_netto":   500.0,
				"weight_gross":   520.0,
				"value_usd":      1000000.0,
			}
			actBody, _ := json.Marshal(actPayload)
			actReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/activities", bytes.NewBuffer(actBody))
			actReq.Header.Set("Authorization", "Bearer "+token)
			actReq.Header.Set("Content-Type", "application/json")
			actResp, actErr := client.Do(actReq)
			if actErr != nil || actResp.StatusCode != http.StatusCreated {
				t.Fatalf("Failed to create activity for proforma test: %v", actErr)
			}
			_ = actResp.Body.Close()

			// Query proforma endpoint
			profURL := fmt.Sprintf("%s/api/v1/proforma/generate?client_id=%d&start_date=%s&due_date=%s&exchange_rate=17000", ts.URL, clientID, profStart, profDue)
			profReq, _ := http.NewRequest(http.MethodGet, profURL, nil)
			profReq.Header.Set("Authorization", "Bearer "+token)
			profResp, profErr := client.Do(profReq)
			if profErr != nil {
				t.Fatalf("Proforma request failed: %v", profErr)
			}
			defer profResp.Body.Close()

			if profResp.StatusCode != http.StatusOK {
				bodyBytes, _ := io.ReadAll(profResp.Body)
				t.Fatalf("Expected 200 OK for proforma generate, got %d. Body: %s", profResp.StatusCode, string(bodyBytes))
			}

			var res map[string]any
			if err := json.NewDecoder(profResp.Body).Decode(&res); err != nil {
				t.Fatalf("Failed to decode proforma response: %v", err)
			}

			if res["status"] != true {
				t.Fatalf("Expected response status true, got %v", res["status"])
			}

			// Query proforma report (Excel download)
			reportURL := fmt.Sprintf("%s/api/v1/proforma/report?client_id=%d&start_date=%s&due_date=%s&exchange_rate=17000", ts.URL, clientID, profStart, profDue)
			repReq, _ := http.NewRequest(http.MethodGet, reportURL, nil)
			repReq.Header.Set("Authorization", "Bearer "+token)
			repResp, repErr := client.Do(repReq)
			if repErr != nil {
				t.Fatalf("Proforma report request failed: %v", repErr)
			}
			defer repResp.Body.Close()

			if repResp.StatusCode != http.StatusOK {
				bodyBytes, _ := io.ReadAll(repResp.Body)
				t.Fatalf("Expected 200 OK for proforma report, got %d. Body: %s", repResp.StatusCode, string(bodyBytes))
			}

			repBytes, err := io.ReadAll(repResp.Body)
			if err != nil {
				t.Fatalf("Failed to read report body: %v", err)
			}
			if len(repBytes) == 0 {
				t.Fatalf("Expected non-empty excel report bytes")
			}
			fRep, err := excelize.OpenReader(bytes.NewReader(repBytes))
			if err != nil {
				t.Fatalf("Failed to open downloaded excel report with excelize: %v", err)
			}
			_ = fRep.Close()
		})

		// 9. Validator Rules E2E Validation (linked table ID, type date, min/max date, numbers/strings)
		t.Run("Validator Comprehensive Rules", func(t *testing.T) {
			// 9.a Linked table ID validation: non-existent client_id on Activity
			badClientActPayload := map[string]any{
				"client_id":      999999, // Non-existent client ID
				"client":         "Non Existent Client Corp",
				"instruction_no": fmt.Sprintf("CGO-VAL-CLIENT-%d", time.Now().UnixNano()),
				"start":          "2026-08-01",
				"due":            "2026-08-05",
			}
			actBody, _ := json.Marshal(badClientActPayload)
			req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/activities", bytes.NewBuffer(actBody))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("Request failed: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("Expected 400 for non-existent client_id, got %d", resp.StatusCode)
			}
			var valErr struct {
				Status bool                `json:"status"`
				Errors map[string][]string `json:"errors"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&valErr)
			if len(valErr.Errors["client_id"]) == 0 {
				t.Errorf("Expected validation error for 'client_id', got: %v", valErr.Errors)
			}

			// 9.b Type date validation: invalid date string
			badDateActPayload := map[string]any{
				"client":         "PT Amman Mineral",
				"instruction_no": fmt.Sprintf("CGO-VAL-DATE-%d", time.Now().UnixNano()),
				"start":          "invalid-date-format",
				"due":            "2026-08-05",
			}
			actBody, _ = json.Marshal(badDateActPayload)
			req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/activities", bytes.NewBuffer(actBody))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err = client.Do(req)
			if err != nil {
				t.Fatalf("Request failed: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("Expected 400 for invalid date format, got %d", resp.StatusCode)
			}
			var valDateErr struct {
				Errors map[string][]string `json:"errors"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&valDateErr)
			if len(valDateErr.Errors["start"]) == 0 {
				t.Errorf("Expected validation error for 'start', got: %v", valDateErr.Errors)
			}

			// 9.c Min/max date range validation: due date before start date
			badRangeActPayload := map[string]any{
				"client":         "PT Amman Mineral",
				"instruction_no": fmt.Sprintf("CGO-VAL-RANGE-%d", time.Now().UnixNano()),
				"start":          "2026-08-10",
				"due":            "2026-08-05", // Due is before Start!
			}
			actBody, _ = json.Marshal(badRangeActPayload)
			req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/activities", bytes.NewBuffer(actBody))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err = client.Do(req)
			if err != nil {
				t.Fatalf("Request failed: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("Expected 400 for due before start, got %d", resp.StatusCode)
			}
			var valRangeErr struct {
				Errors map[string][]string `json:"errors"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&valRangeErr)
			if len(valRangeErr.Errors["due"]) == 0 {
				t.Errorf("Expected validation error for 'due', got: %v", valRangeErr.Errors)
			}

			// 9.d Number min/max validation: negative weight
			badNumActPayload := map[string]any{
				"client":         "PT Amman Mineral",
				"instruction_no": fmt.Sprintf("CGO-VAL-NUM-%d", time.Now().UnixNano()),
				"start":          "2026-08-01",
				"due":            "2026-08-05",
				"weight_netto":   -50.0, // Negative weight not allowed
			}
			actBody, _ = json.Marshal(badNumActPayload)
			req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/activities", bytes.NewBuffer(actBody))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err = client.Do(req)
			if err != nil {
				t.Fatalf("Request failed: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("Expected 400 for negative weight, got %d", resp.StatusCode)
			}
			var valNumErr struct {
				Errors map[string][]string `json:"errors"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&valNumErr)
			if len(valNumErr.Errors["weight_netto"]) == 0 {
				t.Errorf("Expected validation error for 'weight_netto', got: %v", valNumErr.Errors)
			}

			// 9.e Proforma date range validation: due_date before start_date
			badProfURL := fmt.Sprintf("%s/api/v1/proforma/generate?client_id=%d&start_date=2026-08-15&due_date=2026-08-10&exchange_rate=17000", ts.URL, clientID)
			req, _ = http.NewRequest(http.MethodGet, badProfURL, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			resp, err = client.Do(req)
			if err != nil {
				t.Fatalf("Request failed: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("Expected 400 for proforma due_date before start_date, got %d", resp.StatusCode)
			}
		})
	})
}
