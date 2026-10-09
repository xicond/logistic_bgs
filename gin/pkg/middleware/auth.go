package middleware

import (
	"net/http"
	"strings"

	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/response"

	"github.com/gin-gonic/gin"
)

const (
	ContextKeyUserID   = "auth_user_id"
	ContextKeyUsername = "auth_username"
	ContextKeyRole     = "auth_role"
	ContextKeyClaims   = "auth_claims"
)

// AuthMiddleware creates a Gin middleware handler that validates Bearer JWT access tokens,
// checks for request context cancellation, and stores user identification claims into the context.
func AuthMiddleware(jwtService *jwt.JWTService) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Check context cancellation first
		if c.Request.Context().Err() != nil {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}

		authHeader := c.GetHeader("Authorization")
		var tokenStr string
		if authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				response.Error(c, http.StatusForbidden, "Invalid authorization format", "Authorization header must be Bearer <token>")
				c.Abort()
				return
			}
			tokenStr = parts[1]
		} else if qToken := c.Query("token"); qToken != "" {
			tokenStr = qToken
		} else {
			response.Error(c, http.StatusForbidden, "Authorization header required", "Missing Authorization header or token query")
			c.Abort()
			return
		}

		claims, err := jwtService.ValidateAccessToken(tokenStr)
		if err != nil {
			response.Error(c, http.StatusForbidden, "Invalid or expired access token", err.Error())
			c.Abort()
			return
		}

<<<<<<< Updated upstream
		c.Set(ContextKeyUserID, claims.UserID)
		c.Set(ContextKeyUsername, claims.Username)
		c.Set(ContextKeyRole, claims.Role)
		c.Set(ContextKeyClaims, claims)

		c.Next()
=======
		response.Error(c, http.StatusForbidden, "Missing authentication headers", "X-User-Id and X-User-Role headers are required")
		c.Abort()
>>>>>>> Stashed changes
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
