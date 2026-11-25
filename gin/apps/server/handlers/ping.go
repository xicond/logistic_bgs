package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// PingResponse defines the JSON structure returned by the public health check endpoint.
type PingResponse struct {
	Message string `json:"message"`
}

// Ping is a public gateway health check handler returning {"message":"pong"}.
func Ping(c *gin.Context) {
	c.Header("X-Accel-Buffering", "no")
	c.JSON(http.StatusOK, PingResponse{
		Message: "pong",
	})
}
