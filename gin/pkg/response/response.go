package response

import (
	"log"
	"sync"

	"github.com/gin-gonic/gin"
)

// PaginationMeta defines standardized pagination metadata across all list endpoints.
type PaginationMeta struct {
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

// APIResponse defines the standardized JSON envelope returned across all RESTful endpoints,
// supporting success and status indicators, human-readable messages, data payloads, validation error maps,
// and optional pagination metadata.
type APIResponse struct {
	Success    bool            `json:"success"`
	Status     bool            `json:"status"`
	Message    string          `json:"message,omitempty"`
	Data       any             `json:"data,omitempty"`
	Pagination *PaginationMeta `json:"pagination,omitempty"`
	Errors     any             `json:"errors,omitempty"`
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
	res.Pagination = nil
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
	res.Pagination = nil
	res.Errors = nil

	c.JSON(statusCode, res)
}

// SuccessWithPagination serializes a successful HTTP response envelope with standardized pagination metadata,
// eliminating redundant nested data fields while maintaining top-level data array and pagination metadata.
//
// Params:
//   - c: *gin.Context representing HTTP request context.
//   - statusCode: int HTTP status code (e.g. 200).
//   - message: human-readable message string.
//   - data: payload items slice/array.
//   - page: current page number (1-based).
//   - limit: maximum items per page.
//   - total: total record count matching filter criteria.
func SuccessWithPagination(c *gin.Context, statusCode int, message string, data any, page, limit int, total int64) {
	res := acquireResponse()
	defer releaseResponse(res)

	totalPages := 0
	if limit > 0 {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
		if totalPages == 0 && total > 0 {
			totalPages = 1
		}
	}

	res.Success = true
	res.Status = true
	res.Message = message
	res.Data = data
	res.Pagination = &PaginationMeta{
		Page:       page,
		Limit:      limit,
		Total:      total,
		TotalPages: totalPages,
	}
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
