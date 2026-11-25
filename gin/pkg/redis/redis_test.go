package redis

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"
)

func TestCacheJWTKey(t *testing.T) {
	token := "sample.jwt.token.string.with.variable.length"
	hasher := sha256.New()
	hasher.Write([]byte(token))
	expectedHash := hex.EncodeToString(hasher.Sum(nil))
	expectedKey := JWTAccessCachePrefix + expectedHash

	gotKey := CacheJWTKey(token)
	if gotKey != expectedKey {
		t.Fatalf("expected key %s, got %s", expectedKey, gotKey)
	}

	// Verify key has fixed length: prefix (11) + 64 hex chars = 75
	if len(gotKey) != len(JWTAccessCachePrefix)+64 {
		t.Fatalf("expected key length %d, got %d", len(JWTAccessCachePrefix)+64, len(gotKey))
	}
}

func TestCachedJWT_Serialization(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	original := &CachedJWT{
		UserID:          101,
		Username:        "logistic_admin",
		Role:            "admin",
		IssuedAt:        now,
		ExpiresAt:       now.Add(2 * time.Hour),
		LastValidatedAt: now,
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("failed to marshal CachedJWT: %v", err)
	}

	var restored CachedJWT
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatalf("failed to unmarshal CachedJWT: %v", err)
	}

	if restored.UserID != original.UserID {
		t.Errorf("expected UserID %d, got %d", original.UserID, restored.UserID)
	}
	if restored.Username != original.Username {
		t.Errorf("expected Username %s, got %s", original.Username, restored.Username)
	}
	if restored.Role != original.Role {
		t.Errorf("expected Role %s, got %s", original.Role, restored.Role)
	}
	if !restored.IssuedAt.Equal(original.IssuedAt) {
		t.Errorf("expected IssuedAt %v, got %v", original.IssuedAt, restored.IssuedAt)
	}
	if !restored.ExpiresAt.Equal(original.ExpiresAt) {
		t.Errorf("expected ExpiresAt %v, got %v", original.ExpiresAt, restored.ExpiresAt)
	}
	if !restored.LastValidatedAt.Equal(original.LastValidatedAt) {
		t.Errorf("expected LastValidatedAt %v, got %v", original.LastValidatedAt, restored.LastValidatedAt)
	}
}

func TestRedisHelpers_UnreachableHandling(t *testing.T) {
	// Ensure singleton client is initialized before marking unavailable
	_ = GetClient()

	// With unreachable Redis connection, helpers should handle gracefully and not panic
	origState := isConnected.Load()
	MarkUnavailable()
	defer isConnected.Store(origState)

	ctx := context.Background()

	cached, err := GetCachedJWT(ctx, "nonexistent-token")
	if cached != nil {
		t.Errorf("expected nil cached JWT, got %v", cached)
	}
	if err == nil {
		t.Error("expected error when redis is unreachable")
	}

	perms, _ := GetRolePermissions(ctx, "admin")
	if perms != nil {
		t.Errorf("expected nil perms on unreachable Redis, got %v", perms)
	}

	_ = SetRolePermissions(ctx, "admin", []string{"quotation:read"}, 1*time.Hour)
	_ = InvalidateRolePermissions(ctx, "admin")
}
