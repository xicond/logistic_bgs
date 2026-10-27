package services

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"logistic_bgs/pkg/config"
	v1 "logistic_bgs/pkg/proto/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

type cachedTokenResult struct {
	resp      *v1.ValidateResponse
	expiresAt time.Time
}

// CachedAuthServiceClient wraps any v1.AuthServiceClient with an ultra-fast
// concurrent L1 in-memory cache (sync.Map) to achieve sub-microsecond validation throughput.
type CachedAuthServiceClient struct {
	client    v1.AuthServiceClient
	conn      *grpc.ClientConn
	l1Cache   sync.Map // map[string]cachedTokenResult
	cacheTTL  time.Duration
}

// NewCachedAuthServiceClient constructs a cached wrapper around a given v1.AuthServiceClient.
//
// Params:
//   - client: v1.AuthServiceClient underlying gRPC or in-process client.
//   - conn: *grpc.ClientConn optional connection handle for lifecycle cleanup (may be nil).
//
// Returns:
//   - *CachedAuthServiceClient: wrapped client instance.
func NewCachedAuthServiceClient(client v1.AuthServiceClient, conn *grpc.ClientConn) *CachedAuthServiceClient {
	return &CachedAuthServiceClient{
		client:   client,
		conn:     conn,
		cacheTTL: 30 * time.Second,
	}
}

// Validate verifies the access token against the L1 in-memory cache first.
// On cache miss, it dispatches the request to the underlying gRPC AuthService and caches the result.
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

	tokenStr := strings.TrimSpace(req.AccessToken)
	if strings.HasPrefix(strings.ToLower(tokenStr), "bearer ") {
		tokenStr = strings.TrimSpace(tokenStr[7:])
	}

	// 1. Check L1 In-Memory Cache (sub-microsecond memory access)
	if val, ok := c.l1Cache.Load(tokenStr); ok {
		if entry, ok := val.(cachedTokenResult); ok {
			if time.Now().Before(entry.expiresAt) {
				return entry.resp, nil
			}
			c.l1Cache.Delete(tokenStr)
		}
	}

	// 2. Cache miss -> Dispatch over gRPC stream
	resp, err := c.client.Validate(ctx, req, opts...)
	if err != nil {
		return nil, err
	}

	// 3. Store valid tokens in L1 cache
	if resp != nil && resp.Valid {
		ttl := c.cacheTTL
		if resp.ExpiresIn > 0 {
			tokenRemaining := time.Duration(resp.ExpiresIn) * time.Second
			if tokenRemaining < ttl {
				ttl = tokenRemaining
			}
		}

		if ttl > 1*time.Second {
			c.l1Cache.Store(tokenStr, cachedTokenResult{
				resp:      resp,
				expiresAt: time.Now().Add(ttl),
			})
		}
	}

	return resp, nil
}

// InvalidateToken removes a specific token from the L1 cache.
func (c *CachedAuthServiceClient) InvalidateToken(tokenStr string) {
	tokenStr = strings.TrimSpace(tokenStr)
	if strings.HasPrefix(strings.ToLower(tokenStr), "bearer ") {
		tokenStr = strings.TrimSpace(tokenStr[7:])
	}
	c.l1Cache.Delete(tokenStr)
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
		singletonAuthClient = NewCachedAuthServiceClient(rawClient, conn)
		log.Printf("[INFO] [Auth gRPC Client] Connected successfully to %s with L1 cache", addr)
	})

	return singletonAuthClient
}

// CloseAuthGRPCClient closes the singleton gRPC connection gracefully on application shutdown.
func CloseAuthGRPCClient() {
	authClientMu.Lock()
	defer authClientMu.Unlock()

	if singletonClientConn != nil {
		_ = singletonClientConn.Close()
		singletonClientConn = nil
		singletonAuthClient = nil
		authClientOnce = sync.Once{}
		log.Println("[INFO] [Auth gRPC Client] Singleton connection closed gracefully")
	}
}
