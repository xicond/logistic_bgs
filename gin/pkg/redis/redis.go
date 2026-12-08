package redis

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"logistic_bgs/pkg/config"

	"github.com/redis/go-redis/v9"
)

const (
	// RolePermissionsPrefix is the Redis key prefix for cached role permission slugs
	RolePermissionsPrefix = "role:perms:"
	// JWTAccessCachePrefix is the Redis key prefix for cached access token metadata
	JWTAccessCachePrefix = "jwt:access:"
	// AuthInvalidationChannel is the Redis Pub/Sub channel used to broadcast JWT/user invalidations across services.
	AuthInvalidationChannel = "auth:cache:invalidate"
	// AuthInvalidationTypeToken identifies a single logged-out/revoked access token invalidation event.
	AuthInvalidationTypeToken = "token"
	// AuthInvalidationTypeUser identifies a user-level invalidation (deleted, deactivated, or role-updated user).
	AuthInvalidationTypeUser = "user"
)

// AuthInvalidationEvent represents a distributed cache invalidation payload broadcast via Redis Pub/Sub.
type AuthInvalidationEvent struct {
	Type      string `json:"type"`
	TokenHash string `json:"token_hash,omitempty"`
	UserID    uint   `json:"user_id,omitempty"`
}

// CachedJWT stores verified JWT claims, issue timestamp, and validation status in Redis.
type CachedJWT struct {
	UserID          uint      `json:"user_id"`
	Username        string    `json:"username"`
	Role            string    `json:"role"`
	IssuedAt        time.Time `json:"issued_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	LastValidatedAt time.Time `json:"last_validated_at"`
}

var (
	once         sync.Once
	instance     *redis.Client
	isConnected  atomic.Bool
	lastCheck    atomic.Int64
	probingPing  atomic.Bool
)

// MarkUnavailable flags Redis as temporarily down with a timestamp to trigger fast fail-open.
func MarkUnavailable() {
	isConnected.Store(false)
	lastCheck.Store(time.Now().Unix())
}

// IsAvailable returns true if the singleton Redis connection is currently marked healthy.
// If currently unhealthy, it triggers a single-flight background ping probe every 3 seconds.
func IsAvailable() bool {
	if instance == nil {
		return false
	}
	if isConnected.Load() {
		return true
	}
	now := time.Now().Unix()
	if now-lastCheck.Load() < 3 {
		return false
	}
	if probingPing.CompareAndSwap(false, true) {
		go func() {
			defer probingPing.Store(false)
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			if err := instance.Ping(ctx).Err(); err == nil {
				isConnected.Store(true)
			}
			lastCheck.Store(time.Now().Unix())
		}()
	}
	return false
}

// GetRedisClient returns the singleton Redis client instance
func GetRedisClient(cfg *config.Config) *redis.Client {
	once.Do(func() {
		addr := fmt.Sprintf("%s:%s", cfg.RedisHost, cfg.RedisPort)
		rdb := redis.NewClient(&redis.Options{
			Addr:            addr,
			Password:        cfg.RedisPassword,
			DB:              cfg.RedisDB,
			DialTimeout:     300 * time.Millisecond,
			ReadTimeout:     150 * time.Millisecond,
			WriteTimeout:    150 * time.Millisecond,
			PoolTimeout:     500 * time.Millisecond, // Bounded pool acquisition timeout
			ConnMaxIdleTime: 30 * time.Second,       // Recycle idle TCP sockets
			ConnMaxLifetime: 5 * time.Minute,        // Periodic connection refresh for VIP/DNS changes
			MaxRetries:      1,
			PoolSize:        20,
			MinIdleConns:    5,
		})

		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()

		if err := rdb.Ping(ctx).Err(); err != nil {
			log.Printf("[WARN] [Redis] Singleton connection failed to %s: %v. Rate limiter will fallback gracefully.", addr, err)
			MarkUnavailable()
		} else {
			log.Printf("[INFO] [Redis] Singleton connection established at %s", addr)
			isConnected.Store(true)
			lastCheck.Store(time.Now().Unix())
		}

		instance = rdb
	})

	return instance
}

// GetClient returns the initialized singleton Redis client instance or initializes with default loaded config.
func GetClient() *redis.Client {
	if instance == nil {
		cfg := config.LoadConfig()
		return GetRedisClient(cfg)
	}
	return instance
}

// CloseGracefully shuts down the singleton Redis client
func CloseGracefully() error {
	if instance != nil {
		return instance.Close()
	}
	return nil
}

// GetClientIfInitialized returns the already-initialized singleton Redis client without triggering config loading.
func GetClientIfInitialized() *redis.Client {
	return instance
}

// HashToken computes a deterministic 64-character SHA-256 hex digest for a raw JWT token string.
//
// Params:
//   - tokenStr: string raw JWT access token without Bearer prefix.
//
// Returns:
//   - string: lowercase hex SHA-256 digest.
func HashToken(tokenStr string) string {
	hash := sha256.Sum256([]byte(tokenStr))
	return hex.EncodeToString(hash[:])
}

// CacheJWTKey computes a deterministic 64-character SHA-256 hex Redis key for any raw JWT token string.
func CacheJWTKey(tokenStr string) string {
	return JWTAccessCachePrefix + HashToken(tokenStr)
}

// PublishAuthInvalidation broadcasts a token or user invalidation event over Redis Pub/Sub
// so downstream microservice L1 caches evict stale entries immediately.
//
// Params:
//   - ctx: context.Context supporting caller cancellation.
//   - event: AuthInvalidationEvent identifying the revoked token hash or user ID.
//
// Returns:
//   - error: nil on success or when Redis is unavailable.
func PublishAuthInvalidation(ctx context.Context, event AuthInvalidationEvent) error {
	rdb := GetClient()
	if !IsAvailable() || rdb == nil {
		return nil
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	tCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if err := rdb.Publish(tCtx, AuthInvalidationChannel, payload).Err(); err != nil {
		MarkUnavailable()
		return err
	}
	return nil
}

// CacheJWT stores token metadata in Redis with the token's remaining TTL.
func CacheJWT(ctx context.Context, tokenStr string, data *CachedJWT, ttl time.Duration) error {
	rdb := GetClient()
	if !IsAvailable() {
		return errors.New("redis unavailable")
	}
	if rdb == nil || ttl <= 0 || data == nil {
		return nil
	}
	key := CacheJWTKey(tokenStr)
	bytes, err := json.Marshal(data)
	if err != nil {
		return err
	}
	tCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if err := rdb.Set(tCtx, key, bytes, ttl).Err(); err != nil {
		MarkUnavailable()
		return err
	}
	return nil
}

// GetCachedJWT retrieves cached JWT metadata from Redis. Returns nil, nil on cache miss.
func GetCachedJWT(ctx context.Context, tokenStr string) (*CachedJWT, error) {
	rdb := GetClient()
	if !IsAvailable() {
		return nil, errors.New("redis unavailable")
	}
	if rdb == nil || tokenStr == "" {
		return nil, nil //nolint:nilnil // Cache miss / empty input intentionally returns nil, nil
	}
	key := CacheJWTKey(tokenStr)
	tCtx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	val, err := rdb.Get(tCtx, key).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil //nolint:nilnil // Cache miss intentionally returns nil, nil
	}
	if err != nil {
		MarkUnavailable()
		return nil, err
	}
	var data CachedJWT
	if err := json.Unmarshal([]byte(val), &data); err != nil {
		return nil, err
	}
	return &data, nil
}

// DeleteCachedJWT removes a JWT token entry from Redis on logout and broadcasts L1 cache invalidation.
func DeleteCachedJWT(ctx context.Context, tokenStr string) error {
	rdb := GetClient()
	if !IsAvailable() {
		return errors.New("redis unavailable")
	}
	if rdb == nil || tokenStr == "" {
		return nil
	}
	key := CacheJWTKey(tokenStr)
	tCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if err := rdb.Del(tCtx, key).Err(); err != nil {
		MarkUnavailable()
		return err
	}
	_ = PublishAuthInvalidation(ctx, AuthInvalidationEvent{
		Type:      AuthInvalidationTypeToken,
		TokenHash: HashToken(tokenStr),
	})
	return nil
}

// InvalidateUserJWT deletes all cached JWT metadata and user permissions in Redis associated with the given userID,
// and broadcasts a distributed L1 cache invalidation event.
func InvalidateUserJWT(ctx context.Context, userID uint) error {
	rdb := GetClient()
	if !IsAvailable() {
		return errors.New("redis unavailable")
	}
	if rdb == nil || userID == 0 {
		return nil
	}
	tCtx, cancel := context.WithTimeout(ctx, 1*time.Second)
	defer cancel()

	_ = rdb.Del(tCtx, fmt.Sprintf("user:perms:%d", userID)).Err()

	var cursor uint64
	for {
		keys, nextCursor, err := rdb.Scan(tCtx, cursor, JWTAccessCachePrefix+"*", 100).Result()
		if err != nil {
			MarkUnavailable()
			return err
		}
		for _, key := range keys {
			val, err := rdb.Get(tCtx, key).Result()
			if err == nil {
				var cached CachedJWT
				if err := json.Unmarshal([]byte(val), &cached); err == nil && cached.UserID == userID {
					_ = rdb.Del(tCtx, key).Err()
				}
			}
		}
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}

	_ = PublishAuthInvalidation(ctx, AuthInvalidationEvent{
		Type:   AuthInvalidationTypeUser,
		UserID: userID,
	})
	return nil
}

// UpdateCachedJWTValidation updates the LastValidatedAt timestamp for a cached JWT without changing its remaining TTL.
func UpdateCachedJWTValidation(ctx context.Context, tokenStr string, data *CachedJWT) error {
	rdb := GetClient()
	if !IsAvailable() {
		return errors.New("redis unavailable")
	}
	if rdb == nil || tokenStr == "" || data == nil {
		return nil
	}
	key := CacheJWTKey(tokenStr)
	tCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	ttl, err := rdb.TTL(tCtx, key).Result()
	if err != nil || ttl <= 0 {
		MarkUnavailable()
		return err
	}
	bytes, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if err := rdb.Set(tCtx, key, bytes, ttl).Err(); err != nil {
		MarkUnavailable()
		return err
	}
	return nil
}

// rolePermKey returns normalized lowercase redis key for role permission caching.
func rolePermKey(roleName string) string {
	return RolePermissionsPrefix + strings.ToLower(strings.TrimSpace(roleName))
}

// GetRolePermissions retrieves cached permission slugs for a role from Redis.
// Returns nil, nil on cache miss.
func GetRolePermissions(ctx context.Context, roleName string) ([]string, error) {
	rdb := GetClient()
	if !IsAvailable() {
		return nil, errors.New("redis unavailable")
	}
	if rdb == nil || strings.TrimSpace(roleName) == "" {
		return nil, nil
	}
	key := rolePermKey(roleName)
	tCtx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	val, err := rdb.Get(tCtx, key).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil //nolint:nilnil // Cache miss intentionally returns nil, nil
	}
	if err != nil {
		MarkUnavailable()
		return nil, err
	}
	var slugs []string
	if err := json.Unmarshal([]byte(val), &slugs); err != nil {
		return nil, err
	}
	return slugs, nil
}

// SetRolePermissions stores permission slugs for a role into Redis with a specified TTL.
func SetRolePermissions(ctx context.Context, roleName string, slugs []string, ttl time.Duration) error {
	rdb := GetClient()
	if !IsAvailable() {
		return errors.New("redis unavailable")
	}
	if rdb == nil || strings.TrimSpace(roleName) == "" {
		return nil
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	key := rolePermKey(roleName)
	data, err := json.Marshal(slugs)
	if err != nil {
		return err
	}
	tCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if err := rdb.Set(tCtx, key, data, ttl).Err(); err != nil {
		MarkUnavailable()
		return err
	}
	return nil
}

// InvalidateRolePermissions clears cached permissions for one or more roles (or all if none specified).
func InvalidateRolePermissions(ctx context.Context, roleNames ...string) error {
	rdb := GetClient()
	if !IsAvailable() {
		return errors.New("redis unavailable")
	}
	if rdb == nil {
		return nil
	}
	tCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	if len(roleNames) == 0 {
		var cursor uint64
		for {
			keys, nextCursor, err := rdb.Scan(tCtx, cursor, RolePermissionsPrefix+"*", 100).Result()
			if err != nil {
				MarkUnavailable()
				return err
			}
			if len(keys) > 0 {
				_ = rdb.Del(tCtx, keys...).Err()
			}
			cursor = nextCursor
			if cursor == 0 {
				break
			}
		}
		return nil
	}
	keys := make([]string, 0, len(roleNames)*2)
	for _, r := range roleNames {
		trimmed := strings.TrimSpace(r)
		if trimmed != "" {
			keys = append(keys, rolePermKey(trimmed))
			// Also delete raw case in case legacy key exists
			legacyKey := RolePermissionsPrefix + trimmed
			if legacyKey != rolePermKey(trimmed) {
				keys = append(keys, legacyKey)
			}
		}
	}
	if len(keys) > 0 {
		if err := rdb.Del(tCtx, keys...).Err(); err != nil {
			MarkUnavailable()
			return err
		}
	}
	return nil
}
