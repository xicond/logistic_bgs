package services_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"logistic_bgs/apps/server/services"
	v1 "logistic_bgs/pkg/proto/v1"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

type countingAuthClient struct {
	calls        atomic.Int64
	deletedUsers map[uint64]bool
}

func (m *countingAuthClient) Validate(ctx context.Context, req *v1.ValidateRequest, opts ...grpc.CallOption) (*v1.ValidateResponse, error) {
	m.calls.Add(1)
	if req == nil || req.AccessToken == "" {
		return &v1.ValidateResponse{Valid: false}, nil
	}
	if req.AccessToken == "deleted-user-token" && m.deletedUsers[42] {
		return &v1.ValidateResponse{Valid: false}, nil
	}
	uid := uint64(1)
	if req.AccessToken == "deleted-user-token" {
		uid = 42
	}
	return &v1.ValidateResponse{
		Valid:       true,
		UserId:      uid,
		Permissions: []string{"quotation:read"},
		ExpiresIn:   900,
	}, nil
}

func TestCachedAuthServiceClient_RistrettoAndInvalidation(t *testing.T) {
	mockClient := &countingAuthClient{
		deletedUsers: make(map[uint64]bool),
	}
	cached := services.NewCachedAuthServiceClient(mockClient, nil)
	defer cached.Close()
	ctx := context.Background()

	t.Run("caches valid token lookups in bounded Ristretto", func(t *testing.T) {
		resp1, err := cached.Validate(ctx, &v1.ValidateRequest{AccessToken: "Bearer token-user-1"})
		require.NoError(t, err)
		require.True(t, resp1.Valid)
		assert.Equal(t, int64(1), mockClient.calls.Load())

		// Allow Ristretto async write buffer to settle briefly
		time.Sleep(20 * time.Millisecond)

		resp2, err := cached.Validate(ctx, &v1.ValidateRequest{AccessToken: "token-user-1"})
		require.NoError(t, err)
		require.True(t, resp2.Valid)
		assert.Equal(t, int64(1), mockClient.calls.Load(), "second Validate should hit L1 Ristretto cache")
	})

	t.Run("evicts and rejects token on InvalidateToken (logout)", func(t *testing.T) {
		beforeCalls := mockClient.calls.Load()
		cached.InvalidateToken("Bearer token-user-1")

		resp, err := cached.Validate(ctx, &v1.ValidateRequest{AccessToken: "token-user-1"})
		require.NoError(t, err)
		assert.False(t, resp.Valid, "logged-out token must be rejected immediately")
		assert.Equal(t, beforeCalls, mockClient.calls.Load(), "revoked token should be rejected before hitting downstream gRPC")
	})

	t.Run("evicts cached L1 entry on InvalidateUser (deleted user)", func(t *testing.T) {
		resp1, err := cached.Validate(ctx, &v1.ValidateRequest{AccessToken: "deleted-user-token"})
		require.NoError(t, err)
		require.True(t, resp1.Valid)
		time.Sleep(20 * time.Millisecond)

		callsBeforeHit := mockClient.calls.Load()
		resp2, err := cached.Validate(ctx, &v1.ValidateRequest{AccessToken: "deleted-user-token"})
		require.NoError(t, err)
		require.True(t, resp2.Valid)
		assert.Equal(t, callsBeforeHit, mockClient.calls.Load())

		// Simulate deleting user 42 + invalidating cached L1 entries for user 42
		mockClient.deletedUsers[42] = true
		cached.InvalidateUser(42)

		resp3, err := cached.Validate(ctx, &v1.ValidateRequest{AccessToken: "deleted-user-token"})
		require.NoError(t, err)
		assert.False(t, resp3.Valid, "deleted user token must be invalidated and re-checked")
		assert.Greater(t, mockClient.calls.Load(), callsBeforeHit)
	})

	t.Run("handles high volume distinct tokens cleanly under bounded cache", func(t *testing.T) {
		for i := 0; i < 12000; i++ {
			tok := fmt.Sprintf("bulk-token-%d", i)
			resp, err := cached.Validate(ctx, &v1.ValidateRequest{AccessToken: tok})
			require.NoError(t, err)
			require.True(t, resp.Valid)
		}
	})
}
