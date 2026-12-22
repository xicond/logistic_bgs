package main

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	_ "logistic_bgs/pkg/database/sqlite"
	"logistic_bgs/apps/auth/models"

	"github.com/golang-jwt/jwt/v5"
	"github.com/valyala/fasthttp"
)

func generateTestRSAKey(t *testing.T) (*rsa.PrivateKey, *rsa.PublicKey) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA test key: %v", err)
	}
	return priv, &priv.PublicKey
}

func createTestToken(t *testing.T, priv *rsa.PrivateKey, userID uint, username, role, tokenType string, expiry time.Duration) string {
	t.Helper()
	claims := CustomClaims{
		UserID:    userID,
		Username:  username,
		Role:      role,
		TokenType: tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(expiry)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tokenStr, err := token.SignedString(priv)
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}
	return tokenStr
}

func TestAuthFastHTTPServer_ValidateToken(t *testing.T) {
	privKey, pubKey := generateTestRSAKey(t)
	wrongPrivKey, _ := generateTestRSAKey(t)

	cfg := &Config{
		Port:            "8082",
		AppEnv:          "test",
		ParsedPublicKey: pubKey,
	}
	server := NewAuthFastHTTPServer(cfg)

	t.Run("Valid access token returns 200 and upstream headers", func(t *testing.T) {
		token := createTestToken(t, privKey, 42, "admin_user", "admin", "access", 1*time.Hour)

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer "+token)

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusOK {
			t.Fatalf("expected 200 OK, got %d. Body: %s", ctx.Response.StatusCode(), string(ctx.Response.Body()))
		}

		if got := string(ctx.Response.Header.Peek("X-User-Id")); got != "42" {
			t.Errorf("expected X-User-Id '42', got '%s'", got)
		}
		if got := string(ctx.Response.Header.Peek("X-User-Role")); got != "admin" {
			t.Errorf("expected X-User-Role 'admin', got '%s'", got)
		}
		if got := string(ctx.Response.Header.Peek("X-User-Name")); got != "admin_user" {
			t.Errorf("expected X-User-Name 'admin_user', got '%s'", got)
		}

		var res map[string]interface{}
		if err := json.Unmarshal(ctx.Response.Body(), &res); err != nil {
			t.Fatalf("failed to parse json response: %v", err)
		}
		if res["status"] != true {
			t.Errorf("expected status true, got %v", res["status"])
		}
	})

	t.Run("Valid token with lowercase bearer prefix", func(t *testing.T) {
		token := createTestToken(t, privKey, 99, "driver1", "driver", "access", 1*time.Hour)

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "bearer "+token)

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusOK {
			t.Fatalf("expected 200 OK, got %d", ctx.Response.StatusCode())
		}
		if got := string(ctx.Response.Header.Peek("X-User-Id")); got != "99" {
			t.Errorf("expected X-User-Id '99', got '%s'", got)
		}
		if got := string(ctx.Response.Header.Peek("X-User-Role")); got != "driver" {
			t.Errorf("expected X-User-Role 'driver', got '%s'", got)
		}
	})

	t.Run("Valid token via _check_auth subrequest path", func(t *testing.T) {
		token := createTestToken(t, privKey, 88, "operator1", "operator", "access", 1*time.Hour)

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/_check_auth")
		ctx.Request.Header.Set("authorization", "Bearer "+token)

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusOK {
			t.Fatalf("expected 200 OK, got %d", ctx.Response.StatusCode())
		}
		if got := string(ctx.Response.Header.Peek("X-User-Id")); got != "88" {
			t.Errorf("expected X-User-Id '88', got '%s'", got)
		}
		if got := string(ctx.Response.Header.Peek("X-User-Role")); got != "operator" {
			t.Errorf("expected X-User-Role 'operator', got '%s'", got)
		}
	})

	t.Run("Valid token via X-Token header fallback", func(t *testing.T) {
		token := createTestToken(t, privKey, 101, "client1", "client", "access", 1*time.Hour)

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/validate-token")
		ctx.Request.Header.Set("X-Token", token)

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusOK {
			t.Fatalf("expected 200 OK, got %d", ctx.Response.StatusCode())
		}
		if got := string(ctx.Response.Header.Peek("X-User-Id")); got != "101" {
			t.Errorf("expected X-User-Id '101', got '%s'", got)
		}
	})

	t.Run("Missing Authorization header returns 403", func(t *testing.T) {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d", ctx.Response.StatusCode())
		}
	})

	t.Run("Empty token returns 403", func(t *testing.T) {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer ")

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d", ctx.Response.StatusCode())
		}
	})

	t.Run("Token signed with wrong key returns 403", func(t *testing.T) {
		token := createTestToken(t, wrongPrivKey, 42, "hacker", "admin", "access", 1*time.Hour)

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer "+token)

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d", ctx.Response.StatusCode())
		}
	})

	t.Run("Expired token returns 403", func(t *testing.T) {
		token := createTestToken(t, privKey, 42, "user", "admin", "access", -1*time.Hour)

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer "+token)

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d", ctx.Response.StatusCode())
		}
	})

	t.Run("Refresh token instead of access token returns 403", func(t *testing.T) {
		token := createTestToken(t, privKey, 42, "user", "admin", "refresh", 1*time.Hour)

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer "+token)

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d", ctx.Response.StatusCode())
		}
	})
}

func TestAuthFastHTTPServer_HealthAndPing(t *testing.T) {
	_, pubKey := generateTestRSAKey(t)
	cfg := &Config{
		Port:            "8082",
		AppEnv:          "test",
		ParsedPublicKey: pubKey,
	}
	server := NewAuthFastHTTPServer(cfg)

	endpoints := []string{"/ping", "/healthz"}
	for _, ep := range endpoints {
		t.Run(fmt.Sprintf("Endpoint %s returns 200 pong", ep), func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			ctx.Request.Header.SetMethod("GET")
			ctx.Request.SetRequestURI(ep)

			server.HandleRequest(ctx)

			if ctx.Response.StatusCode() != fasthttp.StatusOK {
				t.Fatalf("expected 200 OK, got %d", ctx.Response.StatusCode())
			}
			if string(ctx.Response.Body()) != `{"status":true,"message":"pong"}` {
				t.Errorf("unexpected body: %s", string(ctx.Response.Body()))
			}
		})
	}

	t.Run("Unknown endpoint returns 404", func(t *testing.T) {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/nonexistent")

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusNotFound {
			t.Fatalf("expected 404 Not Found, got %d", ctx.Response.StatusCode())
		}
	})
}

func TestAuthFastHTTPServer_PermissionValidation(t *testing.T) {
	privKey, pubKey := generateTestRSAKey(t)

	cfg := config.LoadTestConfig()
	if cfg.DBDriver == "sqlite" {
		cfg.DBName = filepath.Join(t.TempDir(), "auth_test.db")
	}

	dbInstance, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("Failed to initialize test DB: %v", err)
	}
	_ = dbInstance.AutoMigrate(&models.User{}, &models.Role{}, &models.Permission{}, &models.UserRole{}, &models.RolePermission{})

	fastCfg := &Config{
		Port:            "8082",
		AppEnv:          "test",
		ParsedPublicKey: pubKey,
	}
	server := NewAuthFastHTTPServer(fastCfg, dbInstance)

	createUserWithPerm := func(username, permSlug string) (uint, string) {
		u := models.User{Username: username, FullName: username, Role: "staff", IsActive: true}
		_ = u.SetPassword("password")
		dbInstance.DB.Create(&u)

		r := models.Role{Name: "Role_" + username}
		dbInstance.DB.Create(&r)
		dbInstance.DB.Create(&models.UserRole{UserID: u.ID, RoleID: r.ID})

		var p models.Permission
		if err := dbInstance.DB.Where("slug = ?", permSlug).First(&p).Error; err != nil {
			p = models.Permission{Resource: "test", Action: "test", Slug: permSlug}
			dbInstance.DB.Create(&p)
		}
		dbInstance.DB.Create(&models.RolePermission{RoleID: r.ID, PermissionID: p.ID})

		token := createTestToken(t, privKey, u.ID, username, "staff", "access", 1*time.Hour)
		return u.ID, token
	}

	_, starToken := createUserWithPerm("star_user", "*")
	_, quoToken := createUserWithPerm("quo_user", "quotation:*")
	_, clientReadToken := createUserWithPerm("client_reader", "client:read")

	t.Run("Wildcard * user allowed on GET /api/v1/quotations", func(t *testing.T) {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer "+starToken)
		ctx.Request.Header.Set("X-Original-Method", "GET")
		ctx.Request.Header.Set("X-Original-URI", "/api/v1/quotations")

		server.HandleRequest(ctx)
		if ctx.Response.StatusCode() != fasthttp.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", ctx.Response.StatusCode(), string(ctx.Response.Body()))
		}
	})

	t.Run("quotation:* user allowed on GET /api/v1/quotations", func(t *testing.T) {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer "+quoToken)
		ctx.Request.Header.Set("X-Original-Method", "GET")
		ctx.Request.Header.Set("X-Original-URI", "/api/v1/quotations")

		server.HandleRequest(ctx)
		if ctx.Response.StatusCode() != fasthttp.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", ctx.Response.StatusCode(), string(ctx.Response.Body()))
		}
	})

	t.Run("quotation:* user forbidden 403 on POST /api/v1/clients", func(t *testing.T) {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer "+quoToken)
		ctx.Request.Header.Set("X-Original-Method", "POST")
		ctx.Request.Header.Set("X-Original-URI", "/api/v1/clients")

		server.HandleRequest(ctx)
		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d: %s", ctx.Response.StatusCode(), string(ctx.Response.Body()))
		}
	})

	t.Run("client:read user allowed on GET /api/v1/clients", func(t *testing.T) {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer "+clientReadToken)
		ctx.Request.Header.Set("X-Original-Method", "GET")
		ctx.Request.Header.Set("X-Original-URI", "/api/v1/clients/123")

		server.HandleRequest(ctx)
		if ctx.Response.StatusCode() != fasthttp.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", ctx.Response.StatusCode(), string(ctx.Response.Body()))
		}
	})

	t.Run("client:read user forbidden 403 on DELETE /api/v1/clients", func(t *testing.T) {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer "+clientReadToken)
		ctx.Request.Header.Set("X-Original-Method", "DELETE")
		ctx.Request.Header.Set("X-Original-URI", "/api/v1/clients/123")

		server.HandleRequest(ctx)
		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d: %s", ctx.Response.StatusCode(), string(ctx.Response.Body()))
		}
	})

	t.Run("DB disconnected fail-closed: returns 503 Service Unavailable when DB is nil on protected route", func(t *testing.T) {
		cfgNoDB := &Config{
			Port:            "8082",
			AppEnv:          "test",
			ParsedPublicKey: pubKey,
		}
		serverNoDB := NewAuthFastHTTPServer(cfgNoDB)
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/_check_auth")
		ctx.Request.Header.Set("Authorization", "Bearer "+clientReadToken)
		ctx.Request.Header.Set("X-Original-Method", "POST")
		ctx.Request.Header.Set("X-Original-URI", "/api/v1/quotations")

		serverNoDB.HandleRequest(ctx)
		if ctx.Response.StatusCode() != fasthttp.StatusServiceUnavailable {
			t.Fatalf("expected 503 Service Unavailable when DB is disconnected, got %d: %s", ctx.Response.StatusCode(), string(ctx.Response.Body()))
		}
	})
}

func TestAuthFastHTTPServer_LogOn401Or403(t *testing.T) {
	privKey, pubKey := generateTestRSAKey(t)
	cfg := config.LoadTestConfig()
	if cfg.DBDriver == "sqlite" {
		cfg.DBName = filepath.Join(t.TempDir(), "auth_log_test.db")
	}

	dbInstance, err := database.Connect(cfg)
	if err != nil {
		t.Fatalf("failed to connect to test db: %v", err)
	}
	_ = dbInstance.AutoMigrate(&models.User{}, &models.Role{}, &models.Permission{}, &models.UserRole{}, &models.RolePermission{})

	// Seed user with role "staff" and only "client:read" permission
	u := models.User{Username: "log_user", FullName: "Log User", Role: "staff", IsActive: true}
	_ = u.SetPassword("password")
	dbInstance.DB.Create(&u)

	r := models.Role{Name: "staff"}
	dbInstance.DB.FirstOrCreate(&r, models.Role{Name: "staff"})
	dbInstance.DB.Create(&models.UserRole{UserID: u.ID, RoleID: r.ID})

	var p models.Permission
	if err := dbInstance.DB.Where("slug = ?", "client:read").First(&p).Error; err != nil {
		p = models.Permission{Resource: "client", Action: "read", Slug: "client:read"}
		dbInstance.DB.Create(&p)
	}
	dbInstance.DB.Create(&models.RolePermission{RoleID: r.ID, PermissionID: p.ID})

	fastCfg := &Config{
		Port:            "8082",
		AppEnv:          "test",
		ParsedPublicKey: pubKey,
	}
	server := NewAuthFastHTTPServer(fastCfg, dbInstance)

	t.Run("Valid token with missing permission logs [INFO] time ip status url_plus_query referer", func(t *testing.T) {
		token := createTestToken(t, privKey, u.ID, u.Username, u.Role, "access", 1*time.Hour)

		var buf strings.Builder
		origLogOut := log.Writer()
		log.SetOutput(&buf)
		defer log.SetOutput(origLogOut)

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/_check_auth")
		ctx.Request.Header.Set("Authorization", "Bearer "+token)
		ctx.Request.Header.Set("X-Original-Method", "POST")
		ctx.Request.Header.Set("X-Original-URI", "/api/v1/quotations?type=import&format=xls")
		ctx.Request.Header.Set("X-Forwarded-For", "10.228.72.4, 192.168.1.1")
		ctx.Request.Header.Set("Referer", "https://erp.bgs.com/quotations/import")

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d", ctx.Response.StatusCode())
		}

		output := buf.String()
		expectedLogPart := "[INFO]"
		if !strings.Contains(output, expectedLogPart) {
			t.Errorf("expected log output to contain %q, got: %s", expectedLogPart, output)
		}
		if !strings.Contains(output, "10.228.72.4 403 /api/v1/quotations?type=import&format=xls https://erp.bgs.com/quotations/import") {
			t.Errorf("expected log output to contain IP, status, full URI, and referer, got: %s", output)
		}
	})

	t.Run("Expired token does not output [INFO] auth rejection log", func(t *testing.T) {
		token := createTestToken(t, privKey, u.ID, u.Username, u.Role, "access", -1*time.Hour)

		var buf strings.Builder
		origLogOut := log.Writer()
		log.SetOutput(&buf)
		defer log.SetOutput(origLogOut)

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/_check_auth")
		ctx.Request.Header.Set("Authorization", "Bearer "+token)
		ctx.Request.Header.Set("X-Original-Method", "POST")
		ctx.Request.Header.Set("X-Original-URI", "/api/v1/quotations?type=import")

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d", ctx.Response.StatusCode())
		}

		output := buf.String()
		if strings.Contains(output, "[INFO]") {
			t.Errorf("expected expired token to NOT log [INFO] auth rejection, got: %s", output)
		}
	})

	t.Run("Missing token does not output [INFO] auth rejection log", func(t *testing.T) {
		var buf strings.Builder
		origLogOut := log.Writer()
		log.SetOutput(&buf)
		defer log.SetOutput(origLogOut)

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/_check_auth")
		ctx.Request.Header.Set("X-Original-Method", "POST")
		ctx.Request.Header.Set("X-Original-URI", "/api/v1/quotations?type=import")

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d", ctx.Response.StatusCode())
		}

		output := buf.String()
		if strings.Contains(output, "[INFO]") {
			t.Errorf("expected missing token to NOT log [INFO] auth rejection, got: %s", output)
		}
	})
}
