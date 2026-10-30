package main

import (
	"context"
	"crypto/rsa"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"logistic_bgs/pkg/database"

	"github.com/golang-jwt/jwt/v5"
	"github.com/valyala/bytebufferpool"
	"github.com/valyala/fasthttp"
)

var (
	headerAuthBytes   = []byte("Authorization")
	headerXTokenBytes = []byte("X-Token")
	bearerPrefixBytes = []byte("Bearer ")
	bearerLowerPrefix = []byte("bearer ")
)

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
	dbInstance *database.DBInstance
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
	var db *database.DBInstance
	if len(dbInstance) > 0 && dbInstance[0] != nil {
		db = dbInstance[0]
	}
	return &AuthFastHTTPServer{
		cfg:        cfg,
		publicKey:  cfg.ParsedPublicKey,
		dbInstance: db,
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{"RS256"}),
		),
		bufPool: sync.Pool{
			New: func() any {
				return bytebufferpool.Get()
			},
		},
	}
}

// SetDBInstance dynamically sets or updates the database instance (e.g. after background reconnect).
func (s *AuthFastHTTPServer) SetDBInstance(db *database.DBInstance) {
	s.dbInstance = db
}

// Close gracefully terminates open resources (e.g. database connection pool).
func (s *AuthFastHTTPServer) Close() error {
	if s.dbInstance != nil && s.dbInstance.DB != nil {
		sqlDB, err := s.dbInstance.DB.DB()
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

// handleValidateToken handles Nginx auth_request subrequests by parsing the Bearer token,
// validating RS256 signature against the in-memory RSA public key, and returning
// upstream authentication headers (X-User-Id, X-User-Role, X-User-Name) on 200 OK.
//
// Params:
//   - ctx: *fasthttp.RequestCtx fasthttp context.
func (s *AuthFastHTTPServer) handleValidateToken(ctx *fasthttp.RequestCtx) {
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

	// 3. Cryptographically parse and validate RS256 token against the public key
	var claims CustomClaims
	token, err := s.parser.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
			log.Printf("[ERROR] unexpected signing method: %v", t.Header["alg"])
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return s.publicKey, nil
	})

	// 4. Validate signature, expiration and token type
	if err != nil || token == nil || !token.Valid {
		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetContentType("application/json; charset=utf-8")
		ctx.SetBodyString(`{"status":false,"message":"Invalid or expired access token"}`)
		return
	}

	if claims.TokenType != "access" {
		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetContentType("application/json; charset=utf-8")
		ctx.SetBodyString(`{"status":false,"message":"Invalid token type: access token required"}`)
		return
	}

	// 5. Evaluate Method and URI Permissions (sent by Nginx via X-Original-Method and X-Original-URI)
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
			if s.dbInstance == nil {
				ctx.SetStatusCode(fasthttp.StatusServiceUnavailable)
				ctx.SetContentType("application/json; charset=utf-8")
				ctx.SetBodyString(`{"status":false,"message":"Service Unavailable: Database connection not ready for authorization"}`)
				return
			}
			reqCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			hasPerm, err := s.dbInstance.UserHasPermission(reqCtx, claims.UserID, requiredSlug)
			cancel()
			if err != nil {
				ctx.SetStatusCode(fasthttp.StatusInternalServerError)
				ctx.SetContentType("application/json; charset=utf-8")
				ctx.SetBodyString(`{"status":false,"message":"Internal server error verifying user permissions"}`)
				return
			}
			if !hasPerm {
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

	// 6. Populate Upstream Headers for Nginx auth_request capture
	// Nginx config captures these via $upstream_http_x_user_id, $upstream_http_x_user_role, etc.
	userIdStr := strconv.FormatUint(uint64(claims.UserID), 10)
	ctx.Response.Header.Set("X-User-Id", userIdStr)
	ctx.Response.Header.Set("X-User-Role", claims.Role)
	if claims.Username != "" {
		ctx.Response.Header.Set("X-User-Name", claims.Username)
	}

	// 7. Return 200 OK
	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetContentType("application/json; charset=utf-8")

	// Use pooled buffer to avoid allocations
	buf := bytebufferpool.Get()
	defer bytebufferpool.Put(buf)

	buf.WriteString(`{"status":true,"message":"Token is valid","user_id":`)
	buf.WriteString(userIdStr)
	buf.WriteString(`,"role":"`)
	buf.WriteString(claims.Role)
	buf.WriteString(`","username":"`)
	buf.WriteString(claims.Username)
	buf.WriteString(`"}`)

	ctx.SetBody(buf.Bytes())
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
