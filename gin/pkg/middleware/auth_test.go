package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestAuthMiddleware_Unified(t *testing.T) {
	r := gin.New()
	r.Use(AuthMiddleware())
	r.GET("/api/resource", func(c *gin.Context) {
		uid, _ := c.Get(ContextKeyUserID)
		role, _ := c.Get(ContextKeyRole)
		username, _ := c.Get(ContextKeyUsername)
		c.JSON(http.StatusOK, gin.H{
			"user_id":  uid,
			"role":     role,
			"username": username,
		})
	})

	t.Run("Valid Gateway Headers (X-User-Id & X-User-Role)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
		req.Header.Set("X-User-Id", "42")
		req.Header.Set("X-User-Role", "admin")
		req.Header.Set("X-User-Name", "superadmin")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200 OK, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("Missing X-User-Id Header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
		req.Header.Set("X-User-Role", "admin")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("Expected 401 Unauthorized, got %d", w.Code)
		}
	})

	t.Run("Missing X-User-Role Header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
		req.Header.Set("X-User-Id", "42")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("Expected 401 Unauthorized, got %d", w.Code)
		}
	})

	t.Run("Invalid Non-Integer X-User-Id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
		req.Header.Set("X-User-Id", "not-a-number")
		req.Header.Set("X-User-Role", "admin")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("Expected 401 Unauthorized, got %d", w.Code)
		}
	})

	t.Run("Zero X-User-Id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
		req.Header.Set("X-User-Id", "0")
		req.Header.Set("X-User-Role", "admin")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("Expected 401 Unauthorized, got %d", w.Code)
		}
	})
}

func TestNewAuthCircuitBreaker(t *testing.T) {
	cb := newAuthCircuitBreaker()
	if cb == nil {
		t.Fatal("Expected newAuthCircuitBreaker() to return non-nil instance")
	}
	if cb.Name() != "AuthGRPC" {
		t.Errorf("Expected circuit breaker name 'AuthGRPC', got '%s'", cb.Name())
	}
}

func TestCORSMiddleware(t *testing.T) {
	r := gin.New()
	r.Use(CORSMiddleware())
	r.GET("/test-cors", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	t.Run("OPTIONS preflight returns 204", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/test-cors", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusNoContent {
			t.Fatalf("Expected 204 No Content, got %d", w.Code)
		}
		if got := w.Header().Get("Access-Control-Allow-Methods"); got == "" {
			t.Errorf("Expected Access-Control-Allow-Methods header to be set")
		}
	})

	t.Run("GET request includes CORS headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/test-cors", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200 OK, got %d", w.Code)
		}
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != "*" {
			t.Errorf("Expected Access-Control-Allow-Origin '*', got '%s'", got)
		}
	})
}
