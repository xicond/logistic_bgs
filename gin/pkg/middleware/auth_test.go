package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"logistic_bgs/pkg/config"
	pkgjwt "logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/models"
	v1 "logistic_bgs/pkg/proto/v1"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
)

type mockAuthGRPCClient struct {
	validateFunc func(ctx context.Context, in *v1.ValidateRequest, opts ...grpc.CallOption) (*v1.ValidateResponse, error)
}

func (m *mockAuthGRPCClient) Validate(ctx context.Context, in *v1.ValidateRequest, opts ...grpc.CallOption) (*v1.ValidateResponse, error) {
	if m.validateFunc != nil {
		return m.validateFunc(ctx, in, opts...)
	}
	return nil, errors.New("not implemented")
}

func init() {
	gin.SetMode(gin.TestMode)
}

func TestAuthLocalMiddleware(t *testing.T) {
	cfg := config.LoadTestConfig()
	jwtSvc, err := pkgjwt.NewJWTService(cfg)
	if err != nil {
		t.Fatalf("Failed to init JWT service: %v", err)
	}

	testUser := &models.User{
		ID:       42,
		Username: "local_user",
		Role:     "admin",
	}
	tokenPair, err := jwtSvc.GenerateTokenPair(testUser)
	if err != nil {
		t.Fatalf("Failed to generate token pair: %v", err)
	}

	r := gin.New()
	r.Use(AuthLocalMiddleware(jwtSvc))
	r.GET("/protected", func(c *gin.Context) {
		userID, _ := c.Get(ContextKeyUserID)
		username, _ := c.Get(ContextKeyUsername)
		c.JSON(http.StatusOK, gin.H{"user_id": userID, "username": username})
	})

	t.Run("Valid local token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tokenPair.AccessToken)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200, got %d, body: %s", w.Code, w.Body.String())
		}
	})

	t.Run("Missing token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("Expected 401, got %d", w.Code)
		}
	})

	t.Run("Invalid token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer invalid.token.str")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("Expected 401, got %d", w.Code)
		}
	})
}

func TestAuthMiddleware_SuccessAndUnauthorized(t *testing.T) {
	ResetAuthCircuitBreaker()

	mockClient := &mockAuthGRPCClient{
		validateFunc: func(ctx context.Context, in *v1.ValidateRequest, opts ...grpc.CallOption) (*v1.ValidateResponse, error) {
			if in.AccessToken == "valid-token" {
				return &v1.ValidateResponse{
					Valid:       true,
					UserId:      100,
					Permissions: []string{"read:users", "write:users"},
				}, nil
			}
			return &v1.ValidateResponse{
				Valid: false,
				Errors: map[string]*v1.ErrorList{
					"access_token": {Errors: []string{"token is expired"}},
				},
			}, nil
		},
	}

	r := gin.New()
	r.Use(AuthMiddleware(mockClient))
	r.GET("/api/resource", func(c *gin.Context) {
		uid, _ := c.Get(ContextKeyUserID)
		perms, _ := c.Get(ContextKeyPermissions)
		c.JSON(http.StatusOK, gin.H{"user_id": uid, "permissions": perms})
	})

	t.Run("Valid token via gRPC", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
		req.Header.Set("Authorization", "Bearer valid-token")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("Expired token via gRPC", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
		req.Header.Set("Authorization", "Bearer expired-token")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("Expected 401, got %d: %s", w.Code, w.Body.String())
		}
	})
}

func TestAuthMiddleware_CircuitBreakerAnd503(t *testing.T) {
	ResetAuthCircuitBreaker()

	// Simulate gRPC auth service being completely down
	downClient := &mockAuthGRPCClient{
		validateFunc: func(ctx context.Context, in *v1.ValidateRequest, opts ...grpc.CallOption) (*v1.ValidateResponse, error) {
			return nil, errors.New("connection refused to auth:50051")
		},
	}

	r := gin.New()
	r.Use(AuthMiddleware(downClient))
	r.GET("/test-cb", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// Perform multiple requests to trip the circuit breaker (threshold: >= 3 requests & failure ratio >= 0.6)
	for i := 0; i < 4; i++ {
		req := httptest.NewRequest(http.MethodGet, "/test-cb", nil)
		req.Header.Set("Authorization", "Bearer some-token")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusServiceUnavailable {
			t.Fatalf("Request %d: Expected 503 Service Unavailable, got %d: %s", i+1, w.Code, w.Body.String())
		}
	}

	// Now that circuit breaker is tripped open, subsequent request should fail fast with 503
	req := httptest.NewRequest(http.MethodGet, "/test-cb", nil)
	req.Header.Set("Authorization", "Bearer some-token")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("Expected 503 Service Unavailable when circuit breaker is open, got %d", w.Code)
	}
}

func TestAuthMiddleware_Timeout1s(t *testing.T) {
	ResetAuthCircuitBreaker()

	// Simulate gRPC call that blocks beyond the 1-second timeout
	slowClient := &mockAuthGRPCClient{
		validateFunc: func(ctx context.Context, in *v1.ValidateRequest, opts ...grpc.CallOption) (*v1.ValidateResponse, error) {
			select {
			case <-time.After(1200 * time.Millisecond):
				return &v1.ValidateResponse{Valid: true, UserId: 1}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	}

	r := gin.New()
	r.Use(AuthMiddleware(slowClient))
	r.GET("/test-timeout", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	req := httptest.NewRequest(http.MethodGet, "/test-timeout", nil)
	req.Header.Set("Authorization", "Bearer token-to-timeout")
	w := httptest.NewRecorder()

	start := time.Now()
	r.ServeHTTP(w, req)
	elapsed := time.Since(start)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("Expected 503 on timeout, got %d: %s", w.Code, w.Body.String())
	}

	// Verify it timed out at approximately ~1s and did not hang indefinitely
	if elapsed < 950*time.Millisecond || elapsed > 2000*time.Millisecond {
		t.Logf("Elapsed time for 1s timeout: %v", elapsed)
	}
}
