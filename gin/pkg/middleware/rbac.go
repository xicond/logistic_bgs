package middleware

import (
	"log"
	"net/http"

	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/models"
	"logistic_bgs/pkg/response"

	"github.com/gin-gonic/gin"
)

// RequirePermission ensures the authenticated user possesses the specific RBAC permission slug.
// Evaluates context-cached permissions first (0ms latency fast-path) before querying database.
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
			response.Error(c, http.StatusForbidden, "Forbidden", "User context missing")
			c.Abort()
			return
		}

		userID, ok := userIDVal.(uint)
		if !ok {
			response.Error(c, http.StatusForbidden, "Forbidden", "Invalid user context")
			c.Abort()
			return
		}

		// Fast Path: Check in-memory permissions returned from gRPC AuthService (0ms latency!)
		if permsVal, ok := c.Get(ContextKeyPermissions); ok {
			if perms, ok := permsVal.([]string); ok && len(perms) > 0 {
				candidates := models.GetHierarchicalPermissionCandidates(slug)
				permMap := make(map[string]struct{}, len(perms))
				for _, p := range perms {
					permMap[p] = struct{}{}
				}
				for _, cand := range candidates {
					if _, found := permMap[cand]; found {
						c.Next()
						return
					}
				}
				log.Printf("[WARN] [RBAC] Access denied (memory cache): user=%d (role=%v) lacks required permission %q for %s %s",
					userID, c.MustGet(ContextKeyRole), slug, c.Request.Method, c.Request.URL.Path)
				response.Error(c, http.StatusForbidden, "Forbidden", map[string][]string{
					"permission": {"Permission denied: requires " + slug},
				})
				c.Abort()
				return
			}
		}

		hasPerm, err := dbInstance.UserHasPermission(c.Request.Context(), userID, slug)
		if err != nil {
			log.Printf("[ERROR] [RBAC] Permission check failure: user=%d, perm=%q, error: %v", userID, slug, err)
			response.Error(c, http.StatusInternalServerError, "Permission check failure", err.Error())
			c.Abort()
			return
		}

		if !hasPerm {
			log.Printf("[WARN] [RBAC] Access denied (DB/Redis): user=%d (role=%v) lacks required permission %q for %s %s",
				userID, c.MustGet(ContextKeyRole), slug, c.Request.Method, c.Request.URL.Path)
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
// Evaluates context-cached permissions first before querying database.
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
			response.Error(c, http.StatusForbidden, "Forbidden", "User context missing")
			c.Abort()
			return
		}

		userID, ok := userIDVal.(uint)
		if !ok {
			response.Error(c, http.StatusForbidden, "Forbidden", "Invalid user context")
			c.Abort()
			return
		}

		// Fast Path: Check in-memory permissions returned from gRPC AuthService
		if permsVal, ok := c.Get(ContextKeyPermissions); ok {
			if perms, ok := permsVal.([]string); ok && len(perms) > 0 {
				permMap := make(map[string]struct{}, len(perms))
				for _, p := range perms {
					permMap[p] = struct{}{}
				}
				for _, slug := range slugs {
					candidates := models.GetHierarchicalPermissionCandidates(slug)
					for _, cand := range candidates {
						if _, found := permMap[cand]; found {
							c.Next()
							return
						}
					}
				}
				log.Printf("[WARN] [RBAC] Access denied (memory cache): user=%d (role=%v) lacks required permissions %v for %s %s",
					userID, c.MustGet(ContextKeyRole), slugs, c.Request.Method, c.Request.URL.Path)
				response.Error(c, http.StatusForbidden, "Forbidden", map[string][]string{
					"permission": {"Permission denied: requires one of granted permissions"},
				})
				c.Abort()
				return
			}
		}

		for _, slug := range slugs {
			hasPerm, err := dbInstance.UserHasPermission(c.Request.Context(), userID, slug)
			if err == nil && hasPerm {
				c.Next()
				return
			}
		}

		log.Printf("[WARN] [RBAC] Access denied (DB/Redis): user=%d (role=%v) lacks required permissions %v for %s %s",
			userID, c.MustGet(ContextKeyRole), slugs, c.Request.Method, c.Request.URL.Path)
		response.Error(c, http.StatusForbidden, "Forbidden", map[string][]string{
			"permission": {"Permission denied: requires one of granted permissions"},
		})
		c.Abort()
	}
}
