package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"logistic_bgs/pkg/validator"

	"github.com/gin-gonic/gin"
)

// SanitizeJSONMiddleware strips null bytes (\u0000), invalid UTF-8 sequences, and invisible/bidi
// Unicode format characters (unicode.Cf) from JSON request string payloads before handler binding.
// Pure printable ASCII JSON payloads without \u escapes bypass JSON re-encoding with zero JSON overhead.
//
// Params:
//   - maxInspectBytes: int64 maximum JSON body size to inspect (defaults to 2 MiB if <= 0).
//
// Returns:
//   - gin.HandlerFunc: Gin middleware handler.
func SanitizeJSONMiddleware(maxInspectBytes int64) gin.HandlerFunc {
	if maxInspectBytes <= 0 {
		maxInspectBytes = 2 << 20
	}

	return func(c *gin.Context) {
		if c.Request == nil || c.Request.Body == nil {
			c.Next()
			return
		}

		method := c.Request.Method
		if method != http.MethodPost && method != http.MethodPut && method != http.MethodPatch {
			c.Next()
			return
		}

		ct := strings.ToLower(c.GetHeader("Content-Type"))
		if !strings.Contains(ct, "application/json") {
			c.Next()
			return
		}

		if c.Request.ContentLength > maxInspectBytes {
			c.Next()
			return
		}

		body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxInspectBytes+1))
		if err != nil {
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
			c.Next()
			return
		}

		if int64(len(body)) > maxInspectBytes {
			c.Request.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), c.Request.Body))
			c.Next()
			return
		}

		if !needsJSONUnicodeSanitize(body) {
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
			c.Next()
			return
		}

		if !utf8.Valid(body) {
			body = bytes.ToValidUTF8(body, nil)
		}

		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		var payload any
		if err := dec.Decode(&payload); err != nil {
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
			c.Next()
			return
		}

		sanitized := sanitizeJSONValue(payload)
		out, err := json.Marshal(sanitized)
		if err != nil {
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
			c.Next()
			return
		}

		c.Request.Body = io.NopCloser(bytes.NewReader(out))
		c.Request.ContentLength = int64(len(out))
		c.Next()
	}
}

func needsJSONUnicodeSanitize(b []byte) bool {
	if bytes.Contains(b, []byte(`\u`)) || bytes.Contains(b, []byte(`\U`)) {
		return true
	}
	for _, ch := range b {
		if ch >= 0x80 || (ch < 0x20 && ch != '\t' && ch != '\n' && ch != '\r') || ch == 0x7f {
			return true
		}
	}
	return false
}

func sanitizeJSONValue(v any) any {
	switch val := v.(type) {
	case string:
		return validator.SanitizeUTF8(val)
	case []any:
		for i, item := range val {
			val[i] = sanitizeJSONValue(item)
		}
		return val
	case map[string]any:
		for k, item := range val {
			cleanKey := validator.SanitizeUTF8(k)
			cleanItem := sanitizeJSONValue(item)
			if cleanKey != k {
				delete(val, k)
			}
			val[cleanKey] = cleanItem
		}
		return val
	default:
		return v
	}
}
