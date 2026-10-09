package middleware

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	pkgjwt "logistic_bgs/pkg/jwt"
	v1 "logistic_bgs/pkg/proto/v1"
	"logistic_bgs/pkg/response"
	"logistic_bgs/pkg/services"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/sony/gobreaker"
)

const (
	ContextKeyUserID      = "auth_user_id"
	ContextKeyUsername    = "auth_username"
	ContextKeyRole        = "auth_role"
	ContextKeyClaims      = "auth_claims"
	ContextKeyPermissions = "auth_permissions"
)

func newAuthCircuitBreaker() *gobreaker.CircuitBreaker {
	return gobreaker.NewCircuitBreaker(gobreaker.Settings{
		Name:        "AuthGRPC",
		MaxRequests: 3,                // allow 3 requests in half-open state
		Interval:    10 * time.Second, // cyclic interval to clear internal error counts
		Timeout:     5 * time.Second,  // open state cooldown before testing half-open
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			failureRatio := float64(counts.TotalFailures) / float64(counts.Requests)
			return counts.Requests >= 3 && failureRatio >= 0.6
		},
		OnStateChange: func(name string, from gobreaker.State, to gobreaker.State) {
			log.Printf("[CircuitBreaker] %s state changed from %s to %s", name, from, to)
		},
	})
}

// authCircuitBreaker monitors gRPC AuthService connection health and trips open
// to prevent cascading failure and resource exhaustion when apps/auth is unresponsive or down.
var authCircuitBreaker = newAuthCircuitBreaker()

// ResetAuthCircuitBreaker resets the internal state of the auth circuit breaker (useful for tests).
func ResetAuthCircuitBreaker() {
	authCircuitBreaker = newAuthCircuitBreaker()
}

// extractBearerToken extracts the JWT token string from Authorization header or query param.
func extractBearerToken(c *gin.Context) (string, error) {
	authHeader := c.GetHeader("Authorization")
	if authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			return "", errors.New("authorization header must be Bearer <token>")
		}
		tokenStr := strings.TrimSpace(parts[1])
		if tokenStr == "" {
			return "", errors.New("token cannot be empty")
		}
		return tokenStr, nil
	}

	if qToken := strings.TrimSpace(c.Query("token")); qToken != "" {
		return qToken, nil
	}

	return "", errors.New("missing Authorization header or token query")
}

// AuthLocalMiddleware creates an in-memory Gin middleware handler that validates Bearer JWT
// access tokens directly using asymmetric OpenSSL RSA PEM keys loaded in jwtService.
// Intended exclusively for the auth microservice (apps/auth) with zero gRPC network overhead.
//
// Params:
//   - jwtService: *pkgjwt.JWTService asymmetric RS256 token validator.
//
// Returns:
//   - gin.HandlerFunc: local authentication middleware.
func AuthLocalMiddleware(jwtService *pkgjwt.JWTService) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Check context cancellation first
		if c.Request.Context().Err() != nil {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}

		tokenStr, err := extractBearerToken(c)
		if err != nil {
			response.Error(c, http.StatusUnauthorized, "Authorization header required", err.Error())
			c.Abort()
			return
		}

		claims, err := jwtService.ValidateAccessToken(tokenStr)
		if err != nil {
			response.Error(c, http.StatusUnauthorized, "Invalid or expired access token", err.Error())
			c.Abort()
			return
		}

		c.Set(ContextKeyUserID, claims.UserID)
		c.Set(ContextKeyUsername, claims.Username)
		c.Set(ContextKeyRole, claims.Role)
		c.Set(ContextKeyClaims, claims)

		c.Next()
	}
}

// AuthMiddleware creates a Gin middleware handler that validates Bearer JWT access tokens
// by invoking the singleton gRPC v1.AuthService/Validate endpoint.
//
// Features:
//   - 1-second timeout per validation request.
//   - Circuit Breaker (sony/gobreaker) protecting against cascading outages.
//   - Returns HTTP 503 Service Unavailable if gRPC is down, times out, or circuit breaker is open.
//   - Returns HTTP 401 Unauthorized if token is invalid or expired.
//   - Populates user ID, username, role, and permissions into Gin context.
//
// Params:
//   - authClient: v1.AuthServiceClient optional gRPC client (if nil, uses singleton GetAuthGRPCClient).
//
// Returns:
//   - gin.HandlerFunc: gRPC authentication middleware.
func AuthMiddleware(authClient v1.AuthServiceClient) gin.HandlerFunc {
	if authClient == nil {
		authClient = services.GetAuthGRPCClient(nil)
	}

	parser := jwt.NewParser()

	return func(c *gin.Context) {
		// Check context cancellation first
		if c.Request.Context().Err() != nil {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}

		tokenStr, err := extractBearerToken(c)
		if err != nil {
			response.Error(c, http.StatusUnauthorized, "Authorization header required", err.Error())
			c.Abort()
			return
		}

		// 1-second response timeout context for gRPC token validation
		callCtx, cancel := context.WithTimeout(c.Request.Context(), 1*time.Second)
		defer cancel()

		// Execute through circuit breaker to prevent cascade when auth service is down
		result, cbErr := authCircuitBreaker.Execute(func() (any, error) {
			return authClient.Validate(callCtx, &v1.ValidateRequest{
				AccessToken: tokenStr,
			})
		})

		if cbErr != nil {
			var errMsg string
			if errors.Is(cbErr, gobreaker.ErrOpenState) || errors.Is(cbErr, gobreaker.ErrTooManyRequests) {
				errMsg = "Authentication circuit breaker open: auth microservice is down or unresponsive"
			} else if errors.Is(callCtx.Err(), context.DeadlineExceeded) {
				errMsg = "Authentication request timed out after 1s"
			} else {
				errMsg = "Authentication service unavailable: " + cbErr.Error()
			}
			response.Error(c, http.StatusServiceUnavailable, "Authentication service unavailable", errMsg)
			c.Abort()
			return
		}

		resp, _ := result.(*v1.ValidateResponse)
		if resp == nil || !resp.Valid {
			errMsg := "Invalid or expired access token"
			if resp != nil && resp.Errors != nil {
				if tokenErrs, ok := resp.Errors["access_token"]; ok && len(tokenErrs.Errors) > 0 {
					errMsg = tokenErrs.Errors[0]
				}
			}
			response.Error(c, http.StatusUnauthorized, "Invalid or expired access token", errMsg)
			c.Abort()
			return
		}

		// Parse token claims (unverified payload since signature was already verified by gRPC AuthService)
		// This provides Username, Role, and custom claims in < 50ns without needing the RSA private/public keys locally
		var claims pkgjwt.CustomClaims
		_, _, _ = parser.ParseUnverified(tokenStr, &claims)

		c.Set(ContextKeyUserID, uint(resp.UserId))
		if claims.Username != "" {
			c.Set(ContextKeyUsername, claims.Username)
		}
		if claims.Role != "" {
			c.Set(ContextKeyRole, claims.Role)
		}
		c.Set(ContextKeyClaims, &claims)
		c.Set(ContextKeyPermissions, resp.Permissions)

		c.Next()
	}
}

// CORSMiddleware configures cross-origin resource sharing headers for API responses,
// allowing credentials, preflight OPTIONS requests, and standard HTTP methods.
func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.Request.Header.Get("Origin")
		if origin == "" {
			origin = "*"
		}

		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS, HEAD")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With, X-Client-Version")
		c.Header("Access-Control-Expose-Headers", "Content-Length, Authorization, Location, X-Server-Version")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
