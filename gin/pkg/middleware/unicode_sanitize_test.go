package middleware_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"unicode/utf8"

	"logistic_bgs/pkg/middleware"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSanitizeJSONMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.SanitizeJSONMiddleware(1 << 20))
	r.POST("/test", func(c *gin.Context) {
		var body map[string]any
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, body)
	})

	t.Run("strips null bytes, zero-width, and bidi RLO from JSON strings", func(t *testing.T) {
		raw := `{"nama":"PT\u0000 ABC\u200b\u202e","amount":123.45,"tags":["ok\u0000"]}`
		req := httptest.NewRequest(http.MethodPost, "/test", bytes.NewBufferString(raw))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		var got map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		assert.Equal(t, "PT ABC", got["nama"])
		assert.Equal(t, 123.45, got["amount"])
		assert.Equal(t, []any{"ok"}, got["tags"])
	})

	t.Run("strips invalid UTF-8 bytes in JSON payload", func(t *testing.T) {
		raw := append([]byte(`{"nama":"Bad`), 0xff, 0xfe)
		raw = append(raw, []byte(`Name"}`)...)
		req := httptest.NewRequest(http.MethodPost, "/test", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		var got map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		assert.True(t, utf8.ValidString(got["nama"].(string)))
		assert.Equal(t, "BadName", got["nama"])
	})

	t.Run("passes clean ASCII JSON untouched", func(t *testing.T) {
		raw := `{"nama":"PT Clean","count":5}`
		req := httptest.NewRequest(http.MethodPost, "/test", bytes.NewBufferString(raw))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
	})
}
