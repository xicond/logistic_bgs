package middleware

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"logistic_bgs/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/sony/gobreaker"
)

const (
	ContextKeyUserID      = "auth_user_id"
	ContextKeyUsername    = "auth_username"
	ContextKeyRole        = "auth_role"
	ContextKeyClaims      = "auth_claims"
	ContextKeyPermissions = "auth_permissions"
)

// newAuthCircuitBreaker instantiates a gobreaker CircuitBreaker for gRPC connections (retained for future reuse).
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

// AuthMiddleware creates a unified Gin middleware that validates authentication strictly
// based on upstream API Gateway headers: X-User-Id and X-User-Role (with optional X-User-Name),
// with seamless fallback to parsing Authorization Bearer token in standalone test environments.
//
// Accepts optional arguments for backwards compatibility with previous callers.
//
// Params:
//   - _ (optional): variadic ignored arguments for caller compatibility.
//
// Returns:
//   - gin.HandlerFunc: gateway-header-based authentication middleware.
func AuthMiddleware(_ ...any) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Check context cancellation first
		if c.Request.Context().Err() != nil {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}

		userIdStr := strings.TrimSpace(c.GetHeader("X-User-Id"))
		role := strings.TrimSpace(c.GetHeader("X-User-Role"))

		if userIdStr != "" && role != "" {
			uid, err := strconv.ParseUint(userIdStr, 10, 32)
			if err == nil && uid > 0 {
				c.Set(ContextKeyUserID, uint(uid))
				c.Set(ContextKeyRole, role)
				username := strings.TrimSpace(c.GetHeader("X-User-Name"))
				if username != "" {
					c.Set(ContextKeyUsername, username)
				}
				c.Next()
				return
			}
		}

		// disable fallback temporary
		// Fallback for standalone/direct test execution without gateway: parse Bearer token claims
		// authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
		// if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		// 	tokenStr := strings.TrimSpace(authHeader[7:])
		// 	parser := golangJwt.NewParser()
		// 	var claims jwt.CustomClaims
		// 	token, _, err := parser.ParseUnverified(tokenStr, &claims)
		// 	if err == nil && token != nil && claims.UserID > 0 {
		// 		c.Set(ContextKeyUserID, claims.UserID)
		// 		c.Set(ContextKeyRole, claims.Role)
		// 		if claims.Username != "" {
		// 			c.Set(ContextKeyUsername, claims.Username)
		// 		}
		// 		c.Next()
		// 		return
		// 	}
		// }

		response.Error(c, http.StatusUnauthorized, "Missing authentication headers", "X-User-Id and X-User-Role headers are required")
		c.Abort()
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
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With, X-Client-Version, X-User-Id, X-User-Role, X-User-Name")
		c.Header("Access-Control-Expose-Headers", "Content-Length, Authorization, Location, X-Server-Version, X-User-Id, X-User-Role")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
