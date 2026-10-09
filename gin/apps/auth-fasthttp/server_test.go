package main

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"testing"
	"time"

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

	t.Run("Missing Authorization header returns 401", func(t *testing.T) {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusUnauthorized {
			t.Fatalf("expected 401 Unauthorized, got %d", ctx.Response.StatusCode())
		}
	})

	t.Run("Empty token returns 401", func(t *testing.T) {
		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer ")

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusUnauthorized {
			t.Fatalf("expected 401 Unauthorized, got %d", ctx.Response.StatusCode())
		}
	})

	t.Run("Token signed with wrong key returns 401", func(t *testing.T) {
		token := createTestToken(t, wrongPrivKey, 42, "hacker", "admin", "access", 1*time.Hour)

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer "+token)

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusUnauthorized {
			t.Fatalf("expected 401 Unauthorized, got %d", ctx.Response.StatusCode())
		}
	})

	t.Run("Expired token returns 401", func(t *testing.T) {
		token := createTestToken(t, privKey, 42, "user", "admin", "access", -1*time.Hour)

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer "+token)

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusUnauthorized {
			t.Fatalf("expected 401 Unauthorized, got %d", ctx.Response.StatusCode())
		}
	})

	t.Run("Refresh token instead of access token returns 401", func(t *testing.T) {
		token := createTestToken(t, privKey, 42, "user", "admin", "refresh", 1*time.Hour)

		ctx := &fasthttp.RequestCtx{}
		ctx.Request.Header.SetMethod("GET")
		ctx.Request.SetRequestURI("/api/v1/auth/validate-token")
		ctx.Request.Header.Set("Authorization", "Bearer "+token)

		server.HandleRequest(ctx)

		if ctx.Response.StatusCode() != fasthttp.StatusUnauthorized {
			t.Fatalf("expected 401 Unauthorized, got %d", ctx.Response.StatusCode())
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
