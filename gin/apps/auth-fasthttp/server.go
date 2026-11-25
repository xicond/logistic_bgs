package main

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"logistic_bgs/pkg/database"
	"logistic_bgs/apps/auth/models"
	"logistic_bgs/pkg/redis"

	"github.com/golang-jwt/jwt/v5"
	"github.com/valyala/bytebufferpool"
	"github.com/valyala/fasthttp"
)

// ErrDBUnavailable signals that the database connection is not ready for authorization.
var ErrDBUnavailable = errors.New("database connection not ready for authorization")

// CustomClaims represents the standard token claims structure expected by Logistic BGS.
type CustomClaims struct {
	UserID    uint   `json:"user_id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	TokenType string `json:"token_type"` // "access" or "refresh"
	jwt.RegisteredClaims
}

// AuthFastHTTPServer implements an ultra-low latency, zero-copy token validation engine
// optimized for Nginx API Gateway auth_request subrequests.
type AuthFastHTTPServer struct {
	cfg        *Config
	publicKey  *rsa.PublicKey
	parser     *jwt.Parser
	bufPool    sync.Pool
	dbInstance atomic.Pointer[database.DBInstance]
}

// NewAuthFastHTTPServer constructs a new instance of AuthFastHTTPServer.
//
// Params:
//   - cfg: *Config active configuration with loaded RSA public key.
//   - dbInstance: optional *database.DBInstance for RBAC permission verification.
//
// Returns:
//   - *AuthFastHTTPServer: initialized high-speed validation server instance.
func NewAuthFastHTTPServer(cfg *Config, dbInstance ...*database.DBInstance) *AuthFastHTTPServer {
	s := &AuthFastHTTPServer{
		cfg:       cfg,
		publicKey: cfg.ParsedPublicKey,
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{"RS256"}),
		),
		bufPool: sync.Pool{
			New: func() any {
				return bytebufferpool.Get()
			},
		},
	}
	if len(dbInstance) > 0 && dbInstance[0] != nil {
		s.dbInstance.Store(dbInstance[0])
	}
	return s
}

// SetDBInstance dynamically sets or updates the database instance (e.g. after background reconnect).
func (s *AuthFastHTTPServer) SetDBInstance(db *database.DBInstance) {
	s.dbInstance.Store(db)
}

// GetDBInstance returns the active database instance, or nil if still connecting.
func (s *AuthFastHTTPServer) GetDBInstance() *database.DBInstance {
	return s.dbInstance.Load()
}

// Close gracefully terminates open resources (e.g. database connection pool).
func (s *AuthFastHTTPServer) Close() error {
	if db := s.GetDBInstance(); db != nil && db.DB != nil {
		sqlDB, err := db.DB.DB()
		if err == nil && sqlDB != nil {
			return sqlDB.Close()
		}
	}
	return nil
}

// HandleRequest routes incoming HTTP requests to their appropriate handlers.
//
// Params:
//   - ctx: *fasthttp.RequestCtx request and response context.
func (s *AuthFastHTTPServer) HandleRequest(ctx *fasthttp.RequestCtx) {
	path := string(ctx.Path())

	switch path {
	case "/api/v1/auth/validate-token", "/v1/auth/validate-token", "/validate-token", "/_check_auth", "/api/v1/auth/validate", "/validate":
		s.handleValidateToken(ctx)
	case "/ping", "/healthz", "/api/ping":
		s.handlePing(ctx)
	default:
		// If path ends with /validate-token or is root "/" when proxied directly
		if path == "/" || strings.HasSuffix(path, "/validate-token") || strings.HasSuffix(path, "/_check_auth") {
			s.handleValidateToken(ctx)
			return
		}
		ctx.SetStatusCode(fasthttp.StatusNotFound)
		ctx.SetContentType("application/json; charset=utf-8")
		ctx.SetBodyString(`{"status":false,"message":"Endpoint not found"}`)
	}
}

// getClientIP extracts the client IP address from proxy headers (X-Forwarded-For, X-Real-IP)
// or falls back to RemoteIP().
func getClientIP(ctx *fasthttp.RequestCtx) string {
	xff := string(ctx.Request.Header.Peek("X-Forwarded-For"))
	if xff == "" {
		xff = string(ctx.Request.Header.Peek("x-forwarded-for"))
	}
	if xff != "" {
		if idx := strings.Index(xff, ","); idx != -1 {
			xff = xff[:idx]
		}
		ip := strings.TrimSpace(xff)
		if ip != "" {
			return ip
		}
	}
	xri := string(ctx.Request.Header.Peek("X-Real-IP"))
	if xri == "" {
		xri = string(ctx.Request.Header.Peek("x-real-ip"))
	}
	if xri != "" {
		return strings.TrimSpace(xri)
	}
	if rip := ctx.RemoteIP(); rip != nil {
		return rip.String()
	}
	return "-"
}

// getTargetURI extracts the intended destination URI including query string from
// X-Original-URI header, ?uri= query parameter, or ctx.RequestURI().
func getTargetURI(ctx *fasthttp.RequestCtx) string {
	uri := string(ctx.Request.Header.Peek("X-Original-URI"))
	if uri == "" {
		uri = string(ctx.Request.Header.Peek("x-original-uri"))
	}
	if uri == "" {
		uri = string(ctx.QueryArgs().Peek("uri"))
	}
	if uri == "" {
		uri = string(ctx.RequestURI())
	}
	return uri
}

// getReferer extracts the HTTP Referer from the request headers, returning "-" if empty.
func getReferer(ctx *fasthttp.RequestCtx) string {
	ref := string(ctx.Request.Header.Peek("Referer"))
	if ref == "" {
		ref = string(ctx.Request.Header.Peek("referer"))
	}
	if ref == "" {
		return "-"
	}
	return ref
}

// handleValidateToken handles Nginx/HAProxy auth_request subrequests by parsing the Bearer token,
// checking Redis cache to bypass DB queries and RSA decode, validating RS256 signature on cache miss,
// verifying active status every 30m, checking role permissions via Redis, and returning upstream headers on 200 OK.
//
// Params:
//   - ctx: *fasthttp.RequestCtx fasthttp context.
func (s *AuthFastHTTPServer) handleValidateToken(ctx *fasthttp.RequestCtx) {
	var (
		userID     uint
		username   string
		role       string
		tokenValid bool
		tokenExp   time.Time
	)

	defer func() {
		status := ctx.Response.StatusCode()
		if status == fasthttp.StatusUnauthorized || status == fasthttp.StatusForbidden {
			if tokenValid && (tokenExp.IsZero() || time.Now().Before(tokenExp)) && userID > 0 {
				clientIP := getClientIP(ctx)
				targetURI := getTargetURI(ctx)
				referer := getReferer(ctx)
				log.Printf("[INFO] %s %s %d %s %s", time.Now().Format("2006-01-02 15:04:05"), clientIP, status, targetURI, referer)
			}
		}
	}()

	// 1. Extract token from Authorization header (case-insensitive check), fallback to X-Token or query param
	authVal := ctx.Request.Header.Peek("Authorization")
	if len(authVal) == 0 {
		authVal = ctx.Request.Header.Peek("authorization")
	}
	if len(authVal) == 0 {
		authVal = ctx.Request.Header.Peek("X-Token")
	}
	if len(authVal) == 0 {
		authVal = ctx.Request.Header.Peek("x-token")
	}
	if len(authVal) == 0 {
		// Optional query param fallback (?token=...)
		authVal = ctx.QueryArgs().Peek("token")
	}

	if len(authVal) == 0 {
		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetContentType("application/json; charset=utf-8")
		ctx.SetBodyString(`{"status":false,"message":"Forbidden: Missing Authorization header"}`)
		return
	}

	// 2. Strip "Bearer " or "bearer " prefix cleanly
	tokenBytes := authVal
	if len(tokenBytes) >= 7 && strings.EqualFold(string(tokenBytes[:7]), "bearer ") {
		tokenBytes = tokenBytes[7:]
	}
	tokenStr := strings.TrimSpace(string(tokenBytes))
	if tokenStr == "" {
		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetContentType("application/json; charset=utf-8")
		ctx.SetBodyString(`{"status":false,"message":"Forbidden: Empty token provided"}`)
		return
	}

	reqCtx, reqCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer reqCancel()

	// 3. Check Redis cache first to bypass DB queries and RSA signature decode
	cached, cacheErr := redis.GetCachedJWT(reqCtx, tokenStr)
	if cacheErr == nil && cached != nil {
		now := time.Now()
		// Only check expiry if cache hit
		if !now.Before(cached.ExpiresAt) {
			_ = redis.DeleteCachedJWT(reqCtx, tokenStr)
			ctx.SetStatusCode(fasthttp.StatusForbidden)
			ctx.SetContentType("application/json; charset=utf-8")
			ctx.SetBodyString(`{"status":false,"message":"Invalid or expired access token"}`)
			return
		}

		tokenExp = cached.ExpiresAt
		userID = cached.UserID
		username = cached.Username
		role = cached.Role
		if userID > 0 {
			tokenValid = true
		}

		// Active or deleted user status check: only validate to DB using fast count/exists query every 30m from jwt created
		if now.Sub(cached.IssuedAt) >= 30*time.Minute && now.Sub(cached.LastValidatedAt) >= 30*time.Minute {
			if db := s.GetDBInstance(); db != nil {
				isActive, err := db.CheckUserActiveAndNotDeleted(reqCtx, cached.UserID)
				if err != nil {
					log.Printf("[WARN] [Auth-FastHTTP] User status check error: %v", err)
				} else if !isActive {
					_ = redis.DeleteCachedJWT(reqCtx, tokenStr)
					ctx.SetStatusCode(fasthttp.StatusForbidden)
					ctx.SetContentType("application/json; charset=utf-8")
					ctx.SetBodyString(`{"status":false,"message":"Account deactivated or deleted"}`)
					return
				} else {
					cached.LastValidatedAt = now
					_ = redis.UpdateCachedJWTValidation(reqCtx, tokenStr, cached)
				}
			}
		}
	} else {
		// Cache Miss: Cryptographically parse and validate RS256 token against the public key
		var claims CustomClaims
		token, err := s.parser.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
				log.Printf("[ERROR] unexpected signing method: %v", t.Header["alg"])
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return s.publicKey, nil
		})

		if err != nil || token == nil || !token.Valid {
			ctx.SetStatusCode(fasthttp.StatusForbidden)
			ctx.SetContentType("application/json; charset=utf-8")
			ctx.SetBodyString(`{"status":false,"message":"Invalid or expired access token"}`)
			return
		}

		if claims.ExpiresAt != nil {
			tokenExp = claims.ExpiresAt.Time
		}
		if claims.UserID > 0 && (tokenExp.IsZero() || time.Now().Before(tokenExp)) {
			tokenValid = true
			userID = claims.UserID
			username = claims.Username
			role = claims.Role
		}

		if claims.TokenType != "access" {
			ctx.SetStatusCode(fasthttp.StatusForbidden)
			ctx.SetContentType("application/json; charset=utf-8")
			ctx.SetBodyString(`{"status":false,"message":"Invalid token type: access token required"}`)
			return
		}

		// Validate user active and not deleted
		if db := s.GetDBInstance(); db != nil {
			isActive, err := db.CheckUserActiveAndNotDeleted(reqCtx, claims.UserID)
			if err == nil && !isActive {
				ctx.SetStatusCode(fasthttp.StatusForbidden)
				ctx.SetContentType("application/json; charset=utf-8")
				ctx.SetBodyString(`{"status":false,"message":"Account deactivated or deleted"}`)
				return
			}
		}

		// Self-heal: add valid JWT back to Redis
		var remainingTTL time.Duration
		if claims.ExpiresAt != nil {
			remainingTTL = time.Until(claims.ExpiresAt.Time)
		}
		if remainingTTL <= 0 {
			remainingTTL = 15 * time.Minute
		}

		now := time.Now()
		var issuedAt time.Time
		if claims.IssuedAt != nil {
			issuedAt = claims.IssuedAt.Time
		} else {
			issuedAt = now
		}

		newCached := &redis.CachedJWT{
			UserID:          claims.UserID,
			Username:        claims.Username,
			Role:            claims.Role,
			IssuedAt:        issuedAt,
			ExpiresAt:       now.Add(remainingTTL),
			LastValidatedAt: now,
		}
		_ = redis.CacheJWT(reqCtx, tokenStr, newCached, remainingTTL)
	}

	// 4. Evaluate Method and URI Permissions (sent by Nginx/HAProxy via X-Original-Method and X-Original-URI)
	origMethod := string(ctx.Request.Header.Peek("X-Original-Method"))
	if origMethod == "" {
		origMethod = string(ctx.QueryArgs().Peek("method"))
	}
	origURI := string(ctx.Request.Header.Peek("X-Original-URI"))
	if origURI == "" {
		origURI = string(ctx.QueryArgs().Peek("uri"))
	}

	if origMethod != "" && origURI != "" {
		requiredSlug := ResolveRequiredPermission(origMethod, origURI)
		if requiredSlug != "" {
			hasPerm, err := s.checkPermission(reqCtx, userID, role, requiredSlug)
			if err != nil {
				if errors.Is(err, ErrDBUnavailable) {
					log.Printf("[WARN] [Auth-FastHTTP] Authorization DB unavailable for user=%d (username=%q, role=%q), method=%s uri=%s required_perm=%s: %v",
						userID, username, role, origMethod, origURI, requiredSlug, err)
					ctx.SetStatusCode(fasthttp.StatusServiceUnavailable)
					ctx.SetContentType("application/json; charset=utf-8")
					ctx.SetBodyString(`{"status":false,"message":"Service Unavailable: Database connection not ready for authorization"}`)
					return
				}
				log.Printf("[ERROR] [Auth-FastHTTP] Error verifying permission for user=%d (username=%q, role=%q), method=%s uri=%s required_perm=%s: %v",
					userID, username, role, origMethod, origURI, requiredSlug, err)
				ctx.SetStatusCode(fasthttp.StatusInternalServerError)
				ctx.SetContentType("application/json; charset=utf-8")
				ctx.SetBodyString(`{"status":false,"message":"Internal server error verifying user permissions"}`)
				return
			}
			if !hasPerm {
				log.Printf("[WARN] [Auth-FastHTTP] Access denied: user=%d (username=%q, role=%q) failed permission check for %s %s (required: %s)",
					userID, username, role, origMethod, origURI, requiredSlug)
				ctx.SetStatusCode(fasthttp.StatusForbidden)
				ctx.SetContentType("application/json; charset=utf-8")
				buf := bytebufferpool.Get()
				defer bytebufferpool.Put(buf)
				buf.WriteString(`{"status":false,"message":"Forbidden: Missing required permission `)
				buf.WriteString(requiredSlug)
				buf.WriteString(`"}`)
				ctx.SetBody(buf.Bytes())
				return
			}
		}
	}

	// 5. Populate Upstream Headers for Nginx / HAProxy auth_request capture
	userIdStr := strconv.FormatUint(uint64(userID), 10)
	ctx.Response.Header.Set("X-User-Id", userIdStr)
	ctx.Response.Header.Set("X-User-Role", role)
	if username != "" {
		ctx.Response.Header.Set("X-User-Name", username)
	}

	// 6. Return 200 OK
	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetContentType("application/json; charset=utf-8")

	// Use pooled buffer to avoid allocations
	buf := bytebufferpool.Get()
	defer bytebufferpool.Put(buf)

	buf.WriteString(`{"status":true,"message":"Token is valid","user_id":`)
	buf.WriteString(userIdStr)
	buf.WriteString(`,"role":"`)
	buf.WriteString(role)
	buf.WriteString(`","username":"`)
	buf.WriteString(username)
	buf.WriteString(`"}`)

	ctx.SetBody(buf.Bytes())
}

// checkPermission checks if the authenticated user has the required permission slug,
// utilizing Redis role permission caching and hierarchical candidate matching,
// falling back to DB query only if the cache misses.
func (s *AuthFastHTTPServer) checkPermission(ctx context.Context, userID uint, role, requiredSlug string) (bool, error) {
	if strings.EqualFold(role, "admin") {
		return true, nil
	}

	candidates := models.GetHierarchicalPermissionCandidates(requiredSlug)
	candMap := make(map[string]struct{}, len(candidates))
	for _, c := range candidates {
		candMap[c] = struct{}{}
	}

	// 1. Check primary role permissions in Redis first
	if role != "" {
		perms, _ := redis.GetRolePermissions(ctx, role)
		if perms == nil {
			if db := s.GetDBInstance(); db != nil {
				dbPerms, err := db.GetRolePermissions(ctx, role)
				if err == nil {
					_ = redis.SetRolePermissions(ctx, role, dbPerms, 24*time.Hour)
					perms = dbPerms
				}
			}
		}

		for _, p := range perms {
			if _, ok := candMap[p]; ok {
				return true, nil
			}
		}
	}

	// 2. Fallback to full DB UserHasPermission if user has multiple roles or primary role didn't match
	if db := s.GetDBInstance(); db != nil {
		return db.UserHasPermission(ctx, userID, requiredSlug)
	}

	return false, ErrDBUnavailable
}

// handlePing handles health check and liveness probes.
//
// Params:
//   - ctx: *fasthttp.RequestCtx fasthttp context.
func (s *AuthFastHTTPServer) handlePing(ctx *fasthttp.RequestCtx) {
	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetContentType("application/json; charset=utf-8")
	ctx.SetBodyString(`{"status":true,"message":"pong"}`)
}
