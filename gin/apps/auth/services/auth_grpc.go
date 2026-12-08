package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/jwt"
	v1 "logistic_bgs/pkg/proto/v1"

	"github.com/dgraph-io/ristretto"
	"github.com/redis/go-redis/v9"
)

// AuthGRPCServer implements the v1.AuthServiceServer interface for ultra-low latency
// token verification across microservices and workspaces.
type AuthGRPCServer struct {
	v1.UnimplementedAuthServiceServer
	dbInstance *database.DBInstance
	jwtService *jwt.JWTService
	rdb        *redis.Client
	permCache  *ristretto.Cache
}

// NewAuthGRPCServer instantiates a new AuthGRPCServer with database, JWT, and optional Redis caching.
//
// Params:
//   - dbInstance: *database.DBInstance active database pool.
//   - jwtService: *jwt.JWTService asymmetric RS256 token validator.
//   - rdb: *redis.Client optional Redis client for L2 caching.
//
// Returns:
//   - *AuthGRPCServer: initialized gRPC authentication service server.
func NewAuthGRPCServer(
	dbInstance *database.DBInstance,
	jwtService *jwt.JWTService,
	rdb *redis.Client,
) *AuthGRPCServer {
	pCache, _ := ristretto.NewCache(&ristretto.Config{
		NumCounters: 50000,
		MaxCost:     10000,
		BufferItems: 64,
	})
	return &AuthGRPCServer{
		dbInstance: dbInstance,
		jwtService: jwtService,
		rdb:        rdb,
		permCache:  pCache,
	}
}

// Validate verifies the validity of an access token, returning user identification,
// permissions, expiration time, or structured field errors.
//
// Params:
//   - ctx: context.Context supporting cancellation and deadlines.
//   - req: *v1.ValidateRequest containing the access token.
//
// Returns:
//   - *v1.ValidateResponse: token validation result with permissions and expiration.
//   - error: gRPC transport error (nil on handled business validation outcomes).
func (s *AuthGRPCServer) Validate(ctx context.Context, req *v1.ValidateRequest) (*v1.ValidateResponse, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if req == nil || strings.TrimSpace(req.AccessToken) == "" {
		return &v1.ValidateResponse{
			Valid:       false,
			UserId:      0,
			Permissions: []string{},
			ExpiresIn:   0,
			Errors: map[string]*v1.ErrorList{
				"access_token": {
					Errors: []string{"access_token is required"},
				},
			},
		}, nil
	}

	tokenStr := strings.TrimSpace(req.AccessToken)
	if strings.HasPrefix(strings.ToLower(tokenStr), "bearer ") {
		tokenStr = strings.TrimSpace(tokenStr[7:])
	}

	claims, err := s.jwtService.ValidateAccessToken(tokenStr)
	if err != nil {
		return &v1.ValidateResponse{ //nolint:nilerr // gRPC Validate returns Valid:false with Errors rather than transport error
			Valid:       false,
			UserId:      0,
			Permissions: []string{},
			ExpiresIn:   0,
			Errors: map[string]*v1.ErrorList{
				"access_token": {
					Errors: []string{"invalid or expired token"},
				},
			},
		}, nil
	}

	if s.dbInstance != nil && claims.UserID > 0 {
		isActive, dbErr := s.dbInstance.CheckUserActiveAndNotDeleted(ctx, claims.UserID)
		if dbErr == nil && !isActive {
			if s.permCache != nil {
				s.permCache.Del(uint64(claims.UserID))
			}
			return &v1.ValidateResponse{
				Valid:       false,
				UserId:      0,
				Permissions: []string{},
				ExpiresIn:   0,
				Errors: map[string]*v1.ErrorList{
					"access_token": {
						Errors: []string{"account deactivated or deleted"},
					},
				},
			}, nil
		}
	}

	var expiresIn int64
	if claims.ExpiresAt != nil {
		diff := time.Until(claims.ExpiresAt.Time)
		if diff > 0 {
			expiresIn = int64(diff.Seconds())
		}
	}

	perms := s.getUserPermissions(ctx, claims.UserID)

	return &v1.ValidateResponse{
		Valid:       true,
		UserId:      uint64(claims.UserID),
		Permissions: perms,
		ExpiresIn:   expiresIn,
		Errors:      nil,
	}, nil
}

// getUserPermissions retrieves user permissions with two-tier caching (L1 bounded Ristretto, L2 Redis)
// falling back to database query for optimal sub-millisecond throughput.
//
// Params:
//   - ctx: context.Context supporting cancellation.
//   - userID: uint user unique identifier.
//
// Returns:
//   - []string: slice of distinct permission slug strings (guaranteed non-nil).
func (s *AuthGRPCServer) getUserPermissions(ctx context.Context, userID uint) []string {
	cacheID := uint64(userID)
	// Tier 1: Bounded in-memory L1 Ristretto cache (valid for 1 minute)
	if s.permCache != nil {
		if val, ok := s.permCache.Get(cacheID); ok {
			if perms, ok := val.([]string); ok {
				return perms
			}
		}
	}

	// Tier 2: Redis L2 cache
	cacheKey := fmt.Sprintf("user:perms:%d", userID)
	if s.rdb != nil {
		if val, err := s.rdb.Get(ctx, cacheKey).Result(); err == nil && val != "" {
			var perms []string
			if err := json.Unmarshal([]byte(val), &perms); err == nil && perms != nil {
				if s.permCache != nil {
					s.permCache.SetWithTTL(cacheID, perms, 1, 1*time.Minute)
				}
				return perms
			}
		}
	}

	// Tier 3: Database query
	var perms []string
	if s.dbInstance != nil {
		dbPerms, err := s.dbInstance.GetUserPermissions(ctx, userID)
		if err == nil && dbPerms != nil {
			perms = dbPerms
		}
	}

	if perms == nil {
		perms = make([]string, 0)
	}

	// Store in bounded L1 and L2 caches
	if s.permCache != nil {
		s.permCache.SetWithTTL(cacheID, perms, 1, 1*time.Minute)
	}
	if s.rdb != nil {
		if bytes, err := json.Marshal(perms); err == nil {
			_ = s.rdb.Set(ctx, cacheKey, bytes, 5*time.Minute).Err()
		}
	}

	return perms
}
