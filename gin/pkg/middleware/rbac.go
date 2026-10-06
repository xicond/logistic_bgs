package middleware

import (
	"net/http"

	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/response"

	"github.com/gin-gonic/gin"
)

// RequirePermission ensures the authenticated user possesses the specific RBAC permission slug.
//
// Params:
//   - dbInstance: *database.DBInstance active database handle.
//   - slug: string permission slug (e.g. 'client:read').
//
// Returns:
//   - gin.HandlerFunc: middleware handler function.
func RequirePermission(dbInstance *database.DBInstance, slug string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Context().Err() != nil {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}

		userIDVal, exists := c.Get(ContextKeyUserID)
		if !exists {
			response.Error(c, http.StatusUnauthorized, "Unauthorized", "User context missing")
			c.Abort()
			return
		}

		userID, ok := userIDVal.(uint)
		if !ok {
			response.Error(c, http.StatusUnauthorized, "Unauthorized", "Invalid user context")
			c.Abort()
			return
		}

		hasPerm, err := dbInstance.UserHasPermission(c.Request.Context(), userID, slug)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "Permission check failure", err.Error())
			c.Abort()
			return
		}

		if !hasPerm {
			response.Error(c, http.StatusForbidden, "Forbidden", map[string][]string{
				"permission": {"Permission denied: requires " + slug},
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// RequireAnyPermission ensures the authenticated user possesses at least one of the specified permission slugs.
//
// Params:
//   - dbInstance: *database.DBInstance active database handle.
//   - slugs: ...string permission slugs to check.
//
// Returns:
//   - gin.HandlerFunc: middleware handler function.
func RequireAnyPermission(dbInstance *database.DBInstance, slugs ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Context().Err() != nil {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}

		userIDVal, exists := c.Get(ContextKeyUserID)
		if !exists {
			response.Error(c, http.StatusUnauthorized, "Unauthorized", "User context missing")
			c.Abort()
			return
		}

		userID, ok := userIDVal.(uint)
		if !ok {
			response.Error(c, http.StatusUnauthorized, "Unauthorized", "Invalid user context")
			c.Abort()
			return
		}

		for _, slug := range slugs {
			hasPerm, err := dbInstance.UserHasPermission(c.Request.Context(), userID, slug)
			if err == nil && hasPerm {
				c.Next()
				return
			}
		}

		response.Error(c, http.StatusForbidden, "Forbidden", map[string][]string{
			"permission": {"Permission denied: requires one of granted permissions"},
		})
		c.Abort()
	}
}
