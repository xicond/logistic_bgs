package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/middleware"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadAfterWriteMiddleware_MutationSetsStickyWriter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	cfg := &config.Config{
		DBReplicationLagWindowSec: 2,
	}

	r.Use(middleware.ReadAfterWriteMiddleware(cfg))

	r.POST("/api/quotations", func(c *gin.Context) {
		// Verify context has write tracker
		tracker := database.WriteTrackerFromContext(c.Request.Context())
		require.NotNil(t, tracker)
		c.JSON(http.StatusCreated, gin.H{"id": 123})
	})

	req := httptest.NewRequest(http.MethodPost, "/api/quotations", nil)
	req.Header.Set("X-User-Id", "42")
	w := httptest.NewRecorder()

	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)
	// Response should have sticky writer header
	assert.Equal(t, "active", w.Header().Get("X-Read-After-Write"))

	// Should have sticky_writer cookie
	cookies := w.Result().Cookies()
	var foundCookie *http.Cookie
	for _, ck := range cookies {
		if ck.Name == "sticky_writer" {
			foundCookie = ck
			break
		}
	}
	require.NotNil(t, foundCookie)
	assert.Equal(t, "1", foundCookie.Value)

	// User 42 should now be pinned in sticky writer window
	assert.True(t, database.IsWriterPinnedForUser(req.Context(), 42))

	// Clean up
	database.ClearWriterPinForUser(req.Context(), 42)
}

func TestReadAfterWriteMiddleware_PinnedUserRoutesToWriter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	cfg := &config.Config{
		DBReplicationLagWindowSec: 2,
	}

	r.Use(middleware.ReadAfterWriteMiddleware(cfg))

	r.GET("/api/quotations", func(c *gin.Context) {
		// Verify ShouldRouteToWriter is true because user is pinned
		assert.True(t, database.ShouldRouteToWriter(c.Request.Context()))
		c.JSON(http.StatusOK, gin.H{"data": []any{}})
	})

	// Pre-pin user 88
	database.PinWriterForUser(context.Background(), 88, 1*time.Second)
	defer database.ClearWriterPinForUser(context.Background(), 88)

	req := httptest.NewRequest(http.MethodGet, "/api/quotations", nil)
	req.Header.Set("X-User-Id", "88")
	w := httptest.NewRecorder()

	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestReadAfterWriteMiddleware_HeaderRoutesToWriter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	cfg := &config.Config{
		DBReplicationLagWindowSec: 2,
	}

	r.Use(middleware.ReadAfterWriteMiddleware(cfg))

	r.GET("/api/quotations", func(c *gin.Context) {
		assert.True(t, database.ShouldRouteToWriter(c.Request.Context()))
		c.JSON(http.StatusOK, gin.H{"data": []any{}})
	})

	req := httptest.NewRequest(http.MethodGet, "/api/quotations", nil)
	req.Header.Set("X-Read-After-Write", "true")
	w := httptest.NewRecorder()

	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}
