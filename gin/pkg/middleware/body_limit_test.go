package middleware

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestLimitBody(t *testing.T) {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.POST("/upload", LimitBody(10), func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.String(http.StatusRequestEntityTooLarge, "body too large: %v", err)
			return
		}
		c.String(http.StatusOK, string(body))
	})

	// Case 1: Body within limit (5 bytes <= 10 bytes)
	reqOK := httptest.NewRequest(http.MethodPost, "/upload", bytes.NewReader([]byte("hello")))
	wOK := httptest.NewRecorder()
	r.ServeHTTP(wOK, reqOK)
	if wOK.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", wOK.Code)
	}

	// Case 2: Body exceeds limit (15 bytes > 10 bytes)
	reqTooLarge := httptest.NewRequest(http.MethodPost, "/upload", bytes.NewReader([]byte("hello world 1234")))
	wTooLarge := httptest.NewRecorder()
	r.ServeHTTP(wTooLarge, reqTooLarge)
	if wTooLarge.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("Expected status 413, got %d", wTooLarge.Code)
	}
}
