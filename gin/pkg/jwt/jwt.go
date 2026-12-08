package jwt

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/redis"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var (
	ErrInvalidToken   = errors.New("invalid or expired token")
	ErrFailedKeyLoad  = errors.New("failed to load RSA PEM key")
	ErrTokenMalformed = errors.New("malformed token claims")
)

// CustomClaims represents the JWT claims payload containing user identifier,
// username, assigned role, token type (access vs refresh), and standard registered claims.
type CustomClaims struct {
	UserID    uint   `json:"user_id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	TokenType string `json:"token_type"` // "access" or "refresh"
	jwt.RegisteredClaims
}

// JWTService manages asymmetric RSA token generation, signature validation,
// key export, and asymmetric password decryption.
type JWTService struct {
	accessPrivateKey  *rsa.PrivateKey
	accessPublicKey   *rsa.PublicKey
	refreshPrivateKey *rsa.PrivateKey
	refreshPublicKey  *rsa.PublicKey
	accessTTL         time.Duration
	refreshTTL        time.Duration
	issuer            string
}

// NewJWTService instantiates and returns a JWTService by loading the configured
// OpenSSL RSA private and public PEM keys from the filesystem.
func NewJWTService(cfg *config.Config) (*JWTService, error) {
	accessPriv, err := loadRSAPrivateKey(cfg.JWTAccessPrivateKeyPath)
	if err != nil {
		log.Printf("[ERROR] access private key error: %v", err)
		return nil, fmt.Errorf("access private key error: %w", err)
	}

	accessPub, err := loadRSAPublicKey(cfg.JWTAccessPublicKeyPath)
	if err != nil {
		log.Printf("[ERROR] access public key error: %v", err)
		return nil, fmt.Errorf("access public key error: %w", err)
	}

	refreshPriv, err := loadRSAPrivateKey(cfg.JWTRefreshPrivateKeyPath)
	if err != nil {
		log.Printf("[ERROR] refresh private key error: %v", err)
		return nil, fmt.Errorf("refresh private key error: %w", err)
	}

	refreshPub, err := loadRSAPublicKey(cfg.JWTRefreshPublicKeyPath)
	if err != nil {
		log.Printf("[ERROR] refresh public key error: %v", err)
		return nil, fmt.Errorf("refresh public key error: %w", err)
	}

	return &JWTService{
		accessPrivateKey:  accessPriv,
		accessPublicKey:   accessPub,
		refreshPrivateKey: refreshPriv,
		refreshPublicKey:  refreshPub,
		accessTTL:         time.Duration(cfg.JWTAccessExpirationMinutes) * 20 * time.Hour,
		refreshTTL:        time.Duration(cfg.JWTRefreshExpirationDays) * 7 * 24 * time.Hour,
		issuer:            "logistic_bgs",
	}, nil
}

// findKeyFile attempts to locate a key file by checking the provided path as well
// as standard relative directory candidates (certs/, ../certs/, etc.).
func findKeyFile(path string) ([]byte, error) {
	candidates := []string{
		path,
		"certs/" + path,
		"../certs/" + path,
		"../../certs/" + path,
		"../" + path,
		"../../" + path,
	}
	for _, candidate := range candidates {
		if data, err := os.ReadFile(candidate); err == nil {
			return data, nil
		}
	}
	log.Printf("[ERROR] unable to find key file at %s or related paths", path)
	return nil, fmt.Errorf("unable to find key file at %s or related paths", path)
}

// validatePemPath validates that the specified file path ends with a .pem extension.
func validatePemPath(path string) error {
	if !strings.HasSuffix(strings.ToLower(strings.TrimSpace(path)), ".pem") {
		log.Printf("[ERROR] invalid key file '%s': only .pem files of OpenSSL are supported for JWT_SECRET and REFRESH_SECRET", path)
		return fmt.Errorf("invalid key file '%s': only .pem files of OpenSSL are supported for JWT_SECRET and REFRESH_SECRET", path)
	}
	return nil
}

// loadRSAPrivateKey reads and parses an RSA private key from an OpenSSL PEM-encoded file.
func loadRSAPrivateKey(path string) (*rsa.PrivateKey, error) {
	if err := validatePemPath(path); err != nil {
		return nil, err
	}
	keyBytes, err := findKeyFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(keyBytes)
	if block == nil {
		log.Printf("[ERROR] file '%s' does not contain a valid OpenSSL PEM block", path)
		return nil, fmt.Errorf("file '%s' does not contain a valid OpenSSL PEM block", path)
	}
	return jwt.ParseRSAPrivateKeyFromPEM(keyBytes)
}

// loadRSAPublicKey reads and parses an RSA public key from an OpenSSL PEM-encoded file.
func loadRSAPublicKey(path string) (*rsa.PublicKey, error) {
	if err := validatePemPath(path); err != nil {
		return nil, err
	}
	keyBytes, err := findKeyFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(keyBytes)
	if block == nil {
		log.Printf("[ERROR] file '%s' does not contain a valid OpenSSL PEM block", path)
		return nil, fmt.Errorf("file '%s' does not contain a valid OpenSSL PEM block", path)
	}
	return jwt.ParseRSAPublicKeyFromPEM(keyBytes)
}

// TokenPair encapsulates an issued RS256 Access Token and Refresh Token alongside expiry metadata.
type TokenPair struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	TokenType    string    `json:"token_type"`
	ExpiresIn    int64     `json:"expires_in"` // in seconds
	ExpiresAt    time.Time `json:"expires_at"`
}

// TokenUser represents any authenticated entity whose identity can be encoded into JWT claims.
type TokenUser interface {
	GetID() uint
	GetUsername() string
	GetRole() string
}

// UserInfo provides a lightweight concrete implementation of TokenUser for JWT token generation.
type UserInfo struct {
	ID       uint
	Username string
	Role     string
}

// GetID returns user identifier.
func (u *UserInfo) GetID() uint {
	return u.ID
}

// GetUsername returns user username.
func (u *UserInfo) GetUsername() string {
	return u.Username
}

// GetRole returns user role.
func (u *UserInfo) GetRole() string {
	return u.Role
}

// GenerateTokenPair creates and cryptographically signs a new pair of RS256 access and refresh tokens for a user,
// and automatically caches the access token into Redis for low-latency session validation.
//
// Params:
//   - user: TokenUser representing the authenticated user to encode into token claims.
//   - ctx (optional): context.Context for Redis caching operations.
//
// Returns:
//   - *TokenPair: access and refresh tokens with expiration metadata.
//   - error: cryptographic signing or key loading error if any.
func (s *JWTService) GenerateTokenPair(user TokenUser, ctx ...context.Context) (*TokenPair, error) {
	now := time.Now()
	accessExpiry := now.Add(s.accessTTL)
	refreshExpiry := now.Add(s.refreshTTL)

	// Access Token
	accessClaims := CustomClaims{
		UserID:    user.GetID(),
		Username:  user.GetUsername(),
		Role:      user.GetRole(),
		TokenType: "access",
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.New().String(),
			Issuer:    s.issuer,
			Subject:   strconv.FormatUint(uint64(user.GetID()), 10),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(accessExpiry),
		},
	}

	accessTokenObj := jwt.NewWithClaims(jwt.SigningMethodRS256, accessClaims)
	accessTokenStr, err := accessTokenObj.SignedString(s.accessPrivateKey)
	if err != nil {
		log.Printf("[ERROR] signing access token: %v", err)
		return nil, fmt.Errorf("signing access token: %w", err)
	}

	// Refresh Token
	refreshClaims := CustomClaims{
		UserID:    user.GetID(),
		Username:  user.GetUsername(),
		Role:      user.GetRole(),
		TokenType: "refresh",
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.New().String(),
			Issuer:    s.issuer,
			Subject:   strconv.FormatUint(uint64(user.GetID()), 10),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(refreshExpiry),
		},
	}

	refreshTokenObj := jwt.NewWithClaims(jwt.SigningMethodRS256, refreshClaims)
	refreshTokenStr, err := refreshTokenObj.SignedString(s.refreshPrivateKey)
	if err != nil {
		log.Printf("[ERROR] signing refresh token: %v", err)
		return nil, fmt.Errorf("signing refresh token: %w", err)
	}

	// Automatically cache access token to Redis based on TTL
	reqCtx := context.Background()
	if len(ctx) > 0 && ctx[0] != nil {
		reqCtx = ctx[0]
	}
	cachedJwt := &redis.CachedJWT{
		UserID:          user.GetID(),
		Username:        user.GetUsername(),
		Role:            user.GetRole(),
		IssuedAt:        now,
		ExpiresAt:       accessExpiry,
		LastValidatedAt: now,
	}
	_ = redis.CacheJWT(reqCtx, accessTokenStr, cachedJwt, s.accessTTL)

	return &TokenPair{
		AccessToken:  accessTokenStr,
		RefreshToken: refreshTokenStr,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.accessTTL.Seconds()),
		ExpiresAt:    accessExpiry,
	}, nil
}

// ValidateAccessToken parses and cryptographically validates an RS256 access token using the public key.
//
// Params:
//   - tokenStr: string representing the raw Bearer JWT token.
//
// Returns:
//   - *CustomClaims: verified token claims payload.
//   - error: parsing or verification error if token is expired, revoked, or signature invalid.
func (s *JWTService) ValidateAccessToken(tokenStr string) (*CustomClaims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &CustomClaims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
			log.Printf("[ERROR] unexpected signing method: %v", t.Header["alg"])
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return s.accessPublicKey, nil
	})

	if err != nil || !token.Valid {
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*CustomClaims)
	if !ok || claims.TokenType != "access" {
		return nil, ErrTokenMalformed
	}

	return claims, nil
}

// ValidateRefreshToken parses and cryptographically validates an RS256 refresh token using the public key.
//
// Params:
//   - tokenStr: string representing the raw refresh token.
//
// Returns:
//   - *CustomClaims: verified refresh token claims payload.
//   - error: parsing or verification error if token is expired or signature invalid.
func (s *JWTService) ValidateRefreshToken(tokenStr string) (*CustomClaims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &CustomClaims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
			log.Printf("[ERROR] unexpected signing method: %v", t.Header["alg"])
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return s.refreshPublicKey, nil
	})

	if err != nil || !token.Valid {
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*CustomClaims)
	if !ok || claims.TokenType != "refresh" {
		return nil, ErrTokenMalformed
	}

	return claims, nil
}

// GetPublicKeyPEM exports the server's RSA public key in PEM format for asymmetric client encryption.
//
// Returns:
//   - string: standard PEM-encoded PKIX public key string.
//   - error: serialization error if any.
func (s *JWTService) GetPublicKeyPEM() (string, error) {
	pubASN1, err := x509.MarshalPKIXPublicKey(s.accessPublicKey)
	if err != nil {
		return "", err
	}
	pubBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pubASN1,
	})
	return string(pubBytes), nil
}

// DecryptAsymmetricPassword decrypts a base64-encoded RSA ciphertext password,
// attempting modern RSA-OAEP with SHA-256 first, followed by RSA-OAEP with SHA-1.
//
// Params:
//   - cipherBase64: base64-encoded RSA encrypted ciphertext string.
//
// Returns:
//   - string: plaintext decrypted password string.
//   - error: decryption failure error if ciphertext is corrupted or private key mismatch.
func (s *JWTService) DecryptAsymmetricPassword(cipherBase64 string) (string, error) {
	cipherBytes, err := base64.StdEncoding.DecodeString(cipherBase64)
	if err != nil {
		log.Printf("[ERROR] invalid base64 cipher: %v", err)
		return "", fmt.Errorf("invalid base64 cipher: %w", err)
	}

	// 1. Try modern RSA-OAEP with SHA-256
	decryptedBytes, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, s.accessPrivateKey, cipherBytes, nil)
	if err == nil {
		return string(decryptedBytes), nil
	}

	// 2. Try RSA-OAEP with SHA-1 (common in standard WebCrypto default configs)
	decryptedBytes, err = rsa.DecryptOAEP(sha1.New(), rand.Reader, s.accessPrivateKey, cipherBytes, nil)
	if err == nil {
		return string(decryptedBytes), nil
	}

	return "", errors.New("failed to decrypt asymmetric password")
}
