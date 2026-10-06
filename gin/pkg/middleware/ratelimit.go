package middleware

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// LoginRateLimiter enforces IP-based rate limiting on the login endpoint using Redis atomic
// operations (INCR and EXPIRE), returning HTTP 429 Too Many Requests when limits are exceeded.
func LoginRateLimiter(rdb *redis.Client, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Detect client context cancellation
		if c.Request.Context().Err() != nil {
			c.AbortWithStatus(http.StatusRequestTimeout)
			return
		}

		if rdb == nil {
			c.Next()
			return
		}

		clientIP := c.ClientIP()
		key := fmt.Sprintf("ratelimit:login:%s", clientIP)

		ctx, cancel := context.WithTimeout(c.Request.Context(), 500*time.Millisecond)
		defer cancel()

		count, err := rdb.Incr(ctx, key).Result()
		if err != nil {
			// If Redis is unreachable, fail open to avoid service outage
			c.Next()
			return
		}

		// If first request in this window, set TTL
		if count == 1 {
			rdb.Expire(ctx, key, time.Duration(cfg.RateLimitWindowSeconds)*time.Second)
		}

		if count > int64(cfg.RateLimitRequests) {
			ttl, _ := rdb.TTL(ctx, key).Result()
			retryAfter := int(ttl.Seconds())
			if retryAfter < 1 {
				retryAfter = 1
			}

			c.Header("Retry-After", fmt.Sprintf("%d", retryAfter))
			response.Error(c, http.StatusTooManyRequests, "Too many login attempts. Please try again later.", gin.H{
				"retry_after_seconds": retryAfter,
			})
			c.Abort()
			return
		}

		c.Next()
	}
}
