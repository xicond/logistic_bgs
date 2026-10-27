package response

import (
	"log"
	"sync"

	"github.com/gin-gonic/gin"
)

// APIResponse defines the standardized JSON envelope returned across all RESTful endpoints,
// supporting success and status indicators, human-readable messages, data payloads, and validation error maps.
type APIResponse struct {
	Success bool   `json:"success"`
	Status  bool   `json:"status"`
	Message string `json:"message,omitempty"`
	Data    any    `json:"data,omitempty"`
	Errors  any    `json:"errors,omitempty"`
}

var responsePool = sync.Pool{
	New: func() any {
		return &APIResponse{}
	},
}

// acquireResponse retrieves a reusable APIResponse object from the pool to minimize heap allocations.
func acquireResponse() *APIResponse {
	return responsePool.Get().(*APIResponse)
}

// releaseResponse resets an APIResponse instance and returns it to the pool for reuse.
func releaseResponse(res *APIResponse) {
	res.Success = false
	res.Status = false
	res.Message = ""
	res.Data = nil
	res.Errors = nil
	responsePool.Put(res)
}

// Success serializes a successful HTTP response envelope with the provided status code,
// message, and data payload, using sync.Pool to minimize GC pressure.
//
// Params:
//   - c: *gin.Context representing HTTP request context.
//   - statusCode: int HTTP status code (e.g. 200, 201).
//   - message: human-readable message string.
//   - data: payload data.
func Success(c *gin.Context, statusCode int, message string, data any) {
	res := acquireResponse()
	defer releaseResponse(res)

	res.Success = true
	res.Status = true
	res.Message = message
	res.Data = data
	res.Errors = nil

	c.JSON(statusCode, res)
}

// Error serializes an error HTTP response envelope with the provided status code,
// message, and error details, using sync.Pool to minimize GC pressure.
// Server errors (statusCode >= 500) are automatically logged with [ERROR] for Loki observability.
// Validation and client errors (4xx) are purposefully excluded to prevent log noise.
//
// Params:
//   - c: *gin.Context representing HTTP request context.
//   - statusCode: int HTTP status code (e.g. 400, 403, 500).
//   - message: error explanation string.
//   - errors: error detail payload (string, slice, or map).
func Error(c *gin.Context, statusCode int, message string, errors any) {
	if statusCode >= 500 && c != nil && c.Request != nil {
		log.Printf("[ERROR] [HTTP %d] %s: %v (path: %s %s)", statusCode, message, errors, c.Request.Method, c.Request.URL.Path)
	}

	res := acquireResponse()
	defer releaseResponse(res)

	res.Success = false
	res.Status = false
	res.Message = message
	res.Data = nil
	res.Errors = errors

	c.JSON(statusCode, res)
}

// ValidationError formats structured field validation errors into {status:false, errors:{fieldname:[error1,error2]}}.
//
// Params:
//   - c: *gin.Context representing HTTP request context.
//   - statusCode: int HTTP status code (typically 400 or 422).
//   - message: error summary string.
//   - fieldErrors: map[string][]string mapping field names to error messages.
func ValidationError(c *gin.Context, statusCode int, message string, fieldErrors map[string][]string) {
	Error(c, statusCode, message, fieldErrors)
}
