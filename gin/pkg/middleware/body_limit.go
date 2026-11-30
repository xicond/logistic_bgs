package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// LimitBody returns a Gin middleware that limits the request body size using http.MaxBytesReader.
// If the request body exceeds maxBytes, any read operation will fail and return an error (or 413 / StatusRequestEntityTooLarge).
func LimitBody(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request != nil && c.Request.Body != nil && maxBytes > 0 {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}
