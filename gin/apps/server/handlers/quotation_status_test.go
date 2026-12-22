package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestParseStatusQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("empty returns nil", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/quotations", nil)
		assert.Empty(t, parseStatusQuery(c))
	})

	t.Run("repeated and comma-separated params are deduplicated", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/quotations?status=Issued,Accepted&status=issued&status[]=Draft&status=,", nil)
		assert.Equal(t, []string{"Issued", "Accepted", "Draft"}, parseStatusQuery(c))
	})
}
