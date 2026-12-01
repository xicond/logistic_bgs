package services

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"sync"
	"time"

	"logistic_bgs/pkg/config"
	v1 "logistic_bgs/pkg/proto/v1"
	pkgredis "logistic_bgs/pkg/redis"

	"github.com/dgraph-io/ristretto"
	goredis "github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

const (
	defaultAuthCacheTTL       = 30 * time.Second
	defaultAuthRevocationTTL  = 15 * time.Minute
	defaultAuthMaxCachedItems = 10000
)

type cachedTokenResult struct {
	resp      *v1.ValidateResponse
	expiresAt time.Time
	cachedAt  time.Time
}

// CachedAuthServiceClient wraps any v1.AuthServiceClient with bounded Ristretto L1
// caches (W-TinyLFU) and optional Redis Pub/Sub invalidation for logout and deleted users.
type CachedAuthServiceClient struct {
	client            v1.AuthServiceClient
	conn              *grpc.ClientConn
	tokenCache        *ristretto.Cache
	revokedTokenCache *ristretto.Cache
	userInvalidCache  *ristretto.Cache
	cacheTTL          time.Duration
	revocationTTL     time.Duration

	subMu     sync.Mutex
	subCancel context.CancelFunc
	closed    bool
}

// NewCachedAuthServiceClient constructs a cached wrapper around a given v1.AuthServiceClient
// backed by bounded Ristretto caches (no unbounded sync.Map growth).
//
// Params:
//   - client: v1.AuthServiceClient underlying gRPC or in-process client.
//   - conn: *grpc.ClientConn optional connection handle for lifecycle cleanup (may be nil).
//
// Returns:
//   - *CachedAuthServiceClient: wrapped client instance.
func NewCachedAuthServiceClient(client v1.AuthServiceClient, conn *grpc.ClientConn) *CachedAuthServiceClient {
	return newCachedAuthServiceClientWithCapacity(client, conn, defaultAuthMaxCachedItems, defaultAuthCacheTTL, defaultAuthRevocationTTL)
}

// newCachedAuthServiceClientWithCapacity constructs a CachedAuthServiceClient with explicit capacity and TTL bounds.
func newCachedAuthServiceClientWithCapacity(
	client v1.AuthServiceClient,
	conn *grpc.ClientConn,
	maxItems int64,
	cacheTTL time.Duration,
	revocationTTL time.Duration,
) *CachedAuthServiceClient {
	if maxItems <= 0 {
		maxItems = defaultAuthMaxCachedItems
	}
	tCache, _ := ristretto.NewCache(&ristretto.Config{
		NumCounters: maxItems * 10,
		MaxCost:     maxItems,
		BufferItems: 64,
	})
	rCache, _ := ristretto.NewCache(&ristretto.Config{
		NumCounters: maxItems * 5,
		MaxCost:     maxItems,
		BufferItems: 64,
	})
	uCache, _ := ristretto.NewCache(&ristretto.Config{
		NumCounters: maxItems * 5,
		MaxCost:     maxItems,
		BufferItems: 64,
	})

	return &CachedAuthServiceClient{
		client:            client,
		conn:              conn,
		tokenCache:        tCache,
		revokedTokenCache: rCache,
		userInvalidCache:  uCache,
		cacheTTL:          cacheTTL,
		revocationTTL:     revocationTTL,
	}
}

// normalizeBearerToken strips whitespace and any leading case-insensitive "Bearer " prefix.
func normalizeBearerToken(tokenStr string) string {
	tokenStr = strings.TrimSpace(tokenStr)
	if strings.HasPrefix(strings.ToLower(tokenStr), "bearer ") {
		tokenStr = strings.TrimSpace(tokenStr[7:])
	}
	return tokenStr
}

func (c *CachedAuthServiceClient) isTokenRevoked(tokenHash string) bool {
	if c.revokedTokenCache == nil || tokenHash == "" {
		return false
	}
	_, revoked := c.revokedTokenCache.Get(tokenHash)
	return revoked
}

func (c *CachedAuthServiceClient) isUserInvalidated(userID uint64, cachedAt time.Time) bool {
	if c.userInvalidCache == nil || userID == 0 {
		return false
	}
	val, found := c.userInvalidCache.Get(userID)
	if !found {
		return false
	}
	invAt, ok := val.(time.Time)
	if !ok {
		return true
	}
	return !cachedAt.After(invAt)
}

// Validate verifies the access token against the bounded L1 Ristretto cache first,
// enforcing token revocation (logout) and user invalidation timestamps before returning hits.
// On cache miss or invalidation, it dispatches the request to the underlying gRPC AuthService.
//
// Params:
//   - ctx: context.Context supporting cancellation and timeout.
//   - req: *v1.ValidateRequest containing the access token.
//   - opts: ...grpc.CallOption additional gRPC call options.
//
// Returns:
//   - *v1.ValidateResponse: token validation response with permissions and user ID.
//   - error: gRPC transport error if any.
func (c *CachedAuthServiceClient) Validate(
	ctx context.Context,
	req *v1.ValidateRequest,
	opts ...grpc.CallOption,
) (*v1.ValidateResponse, error) {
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

	tokenStr := normalizeBearerToken(req.AccessToken)
	tokenHash := pkgredis.HashToken(tokenStr)

	// 1. Reject tokens explicitly invalidated by logout
	if c.isTokenRevoked(tokenHash) {
		return &v1.ValidateResponse{
			Valid:       false,
			UserId:      0,
			Permissions: []string{},
			ExpiresIn:   0,
			Errors: map[string]*v1.ErrorList{
				"access_token": {
					Errors: []string{"token has been revoked"},
				},
			},
		}, nil
	}

	// 2. Check L1 bounded Ristretto cache
	if c.tokenCache != nil {
		if val, ok := c.tokenCache.Get(tokenHash); ok {
			if entry, ok := val.(cachedTokenResult); ok && entry.resp != nil {
				if time.Now().Before(entry.expiresAt) && !c.isUserInvalidated(entry.resp.UserId, entry.cachedAt) {
					return entry.resp, nil
				}
				c.tokenCache.Del(tokenHash)
			}
		}
	}

	// 3. Cache miss or user invalidation -> Dispatch over gRPC stream
	resp, err := c.client.Validate(ctx, req, opts...)
	if err != nil {
		return nil, err
	}

	// Re-check revocation in case logout arrived concurrently while RPC was in flight
	if c.isTokenRevoked(tokenHash) {
		return &v1.ValidateResponse{
			Valid:       false,
			UserId:      0,
			Permissions: []string{},
			ExpiresIn:   0,
			Errors: map[string]*v1.ErrorList{
				"access_token": {
					Errors: []string{"token has been revoked"},
				},
			},
		}, nil
	}

	// 4. Store valid tokens in bounded L1 Ristretto cache
	if resp != nil && resp.Valid && c.tokenCache != nil {
		ttl := c.cacheTTL
		if resp.ExpiresIn > 0 {
			tokenRemaining := time.Duration(resp.ExpiresIn) * time.Second
			if tokenRemaining < ttl {
				ttl = tokenRemaining
			}
		}

		if ttl > 1*time.Second {
			now := time.Now()
			c.tokenCache.SetWithTTL(tokenHash, cachedTokenResult{
				resp:      resp,
				expiresAt: now.Add(ttl),
				cachedAt:  now,
			}, 1, ttl)
		}
	}

	return resp, nil
}

// InvalidateToken removes a specific raw JWT token from the L1 cache and marks its hash revoked.
//
// Params:
//   - tokenStr: string raw or Bearer-prefixed JWT access token.
func (c *CachedAuthServiceClient) InvalidateToken(tokenStr string) {
	tokenStr = normalizeBearerToken(tokenStr)
	if tokenStr == "" {
		return
	}
	c.InvalidateTokenHash(pkgredis.HashToken(tokenStr))
}

// InvalidateTokenHash removes a hashed token entry from the L1 cache and records a bounded revocation entry.
//
// Params:
//   - tokenHash: string SHA-256 hex digest of the access token.
func (c *CachedAuthServiceClient) InvalidateTokenHash(tokenHash string) {
	if tokenHash == "" {
		return
	}
	if c.tokenCache != nil {
		c.tokenCache.Del(tokenHash)
		c.tokenCache.Wait()
	}
	if c.revokedTokenCache != nil {
		c.revokedTokenCache.SetWithTTL(tokenHash, struct{}{}, 1, c.revocationTTL)
		c.revokedTokenCache.Wait()
	}
}

// InvalidateUser invalidates all cached L1 tokens belonging to a user (e.g., on delete, deactivation, or role change).
//
// Params:
//   - userID: uint64 target user ID.
func (c *CachedAuthServiceClient) InvalidateUser(userID uint64) {
	if userID == 0 || c.userInvalidCache == nil {
		return
	}
	c.userInvalidCache.SetWithTTL(userID, time.Now(), 1, c.revocationTTL)
	c.userInvalidCache.Wait()
}

// StartInvalidationSubscriber starts a background Redis Pub/Sub listener on AuthInvalidationChannel
// so logout and user-deletion events published by apps/auth immediately evict server L1 cache entries.
//
// Params:
//   - rdb: *redis.Client active Redis client (no-op if nil).
func (c *CachedAuthServiceClient) StartInvalidationSubscriber(rdb *goredis.Client) {
	if rdb == nil {
		return
	}
	c.subMu.Lock()
	defer c.subMu.Unlock()
	if c.closed || c.subCancel != nil {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	c.subCancel = cancel

	go func() {
		pubsub := rdb.Subscribe(ctx, pkgredis.AuthInvalidationChannel)
		defer pubsub.Close()

		ch := pubsub.Channel()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				var event pkgredis.AuthInvalidationEvent
				if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
					continue
				}
				switch event.Type {
				case pkgredis.AuthInvalidationTypeToken:
					c.InvalidateTokenHash(event.TokenHash)
				case pkgredis.AuthInvalidationTypeUser:
					c.InvalidateUser(uint64(event.UserID))
				}
			}
		}
	}()
}

// Close stops the Redis Pub/Sub subscriber and closes internal Ristretto caches cleanly.
func (c *CachedAuthServiceClient) Close() {
	c.subMu.Lock()
	c.closed = true
	if c.subCancel != nil {
		c.subCancel()
		c.subCancel = nil
	}
	c.subMu.Unlock()

	if c.tokenCache != nil {
		c.tokenCache.Close()
	}
	if c.revokedTokenCache != nil {
		c.revokedTokenCache.Close()
	}
	if c.userInvalidCache != nil {
		c.userInvalidCache.Close()
	}
}

// InProcessAuthClient adapts a v1.AuthServiceServer directly into a v1.AuthServiceClient
// without needing TCP network roundtrips.
type InProcessAuthClient struct {
	server v1.AuthServiceServer
}

// Validate executes the in-process AuthService.Validate method.
func (c *InProcessAuthClient) Validate(
	ctx context.Context,
	req *v1.ValidateRequest,
	opts ...grpc.CallOption,
) (*v1.ValidateResponse, error) {
	return c.server.Validate(ctx, req)
}

// NewInProcessAuthClient wraps a v1.AuthServiceServer into a cached v1.AuthServiceClient.
func NewInProcessAuthClient(server v1.AuthServiceServer) v1.AuthServiceClient {
	return NewCachedAuthServiceClient(&InProcessAuthClient{server: server}, nil)
}

var (
	singletonAuthClient v1.AuthServiceClient
	singletonClientConn *grpc.ClientConn
	authClientOnce      sync.Once
	authClientMu        sync.Mutex
)

// GetAuthGRPCClient returns a singleton v1.AuthServiceClient connected to apps/auth via gRPC.
// Configured with HTTP/2 stream multiplexing, client keepalives, and an L1 caching layer.
//
// Params:
//   - cfg: *config.Config application configuration (if nil, LoadConfig is invoked).
//
// Returns:
//   - v1.AuthServiceClient: singleton authenticated gRPC client.
func GetAuthGRPCClient(cfg *config.Config) v1.AuthServiceClient {
	authClientOnce.Do(func() {
		if cfg == nil {
			cfg = config.LoadConfig()
		}

		addr := cfg.AuthGRPCAddr
		if strings.TrimSpace(addr) == "" {
			addr = "localhost:50051"
		}

		log.Printf("[INFO] [Auth gRPC Client] Dialing singleton connection to %s...", addr)

		// Low-latency HTTP/2 keepalive & window size tuning
		kacp := keepalive.ClientParameters{
			Time:                10 * time.Second, // Send pings every 10 seconds if no activity
			Timeout:             3 * time.Second,  // Wait 3 seconds for ping ack
			PermitWithoutStream: true,             // Send pings even without active RPC streams
		}

		conn, err := grpc.NewClient(
			addr,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
			grpc.WithKeepaliveParams(kacp),
			grpc.WithInitialWindowSize(1024*1024),     // 1MB initial window
			grpc.WithInitialConnWindowSize(1024*1024), // 1MB conn window
			grpc.WithDefaultCallOptions(
				grpc.MaxCallRecvMsgSize(4*1024*1024),
				grpc.MaxCallSendMsgSize(4*1024*1024),
			),
		)
		if err != nil {
			log.Fatalf("[FATAL] [Auth gRPC Client] Failed to dial %s: %v", addr, err)
		}

		singletonClientConn = conn
		rawClient := v1.NewAuthServiceClient(conn)
		cachedClient := NewCachedAuthServiceClient(rawClient, conn)
		if rdb := pkgredis.GetClientIfInitialized(); rdb != nil && pkgredis.IsAvailable() {
			cachedClient.StartInvalidationSubscriber(rdb)
		}
		singletonAuthClient = cachedClient
		log.Printf("[INFO] [Auth gRPC Client] Connected successfully to %s with bounded Ristretto L1 cache", addr)
	})

	return singletonAuthClient
}

// CloseAuthGRPCClient closes the singleton gRPC connection and L1 cache resources gracefully on application shutdown.
func CloseAuthGRPCClient() {
	authClientMu.Lock()
	defer authClientMu.Unlock()

	if cachedClient, ok := singletonAuthClient.(*CachedAuthServiceClient); ok && cachedClient != nil {
		cachedClient.Close()
	}
	if singletonClientConn != nil {
		_ = singletonClientConn.Close()
		singletonClientConn = nil
		singletonAuthClient = nil
		authClientOnce = sync.Once{}
		log.Println("[INFO] [Auth gRPC Client] Singleton connection closed gracefully")
	}
}
