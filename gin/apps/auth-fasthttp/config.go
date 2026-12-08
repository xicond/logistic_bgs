package main

import (
	"crypto/rsa"
	"encoding/pem"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"logistic_bgs/pkg/config"

	"github.com/golang-jwt/jwt/v5"
)

// AppVersion defines the semantic version of the Auth FastHTTP validation service.
const AppVersion = "1.0.0"

// Config encapsulates runtime configuration for the auth-fasthttp service.
type Config struct {
	Port            string
	AppEnv          string
	PublicKeyPath   string
	GOGC            string
	GOMEMLIMIT      string
	ParsedPublicKey *rsa.PublicKey
	PkgConfig       *config.Config
}

// LoadConfig loads environment configurations and parses the RSA public key.
//
// Returns:
//   - *Config: initialized configuration with parsed RSA public key.
func LoadConfig() (*Config, error) {
	port := os.Getenv("PORT")
	if port == "" {
		port = os.Getenv("AUTH_FASTHTTP_PORT")
	}
	if port == "" {
		port = "8082"
	}

	appEnv := os.Getenv("APP_ENV")
	if appEnv == "" {
		appEnv = "development"
	}

	gogc := os.Getenv("GOGC")
	if gogc == "" {
		gogc = "100"
	}

	gomemlimit := os.Getenv("GOMEMLIMIT")
	if gomemlimit == "" {
		gomemlimit = "256MiB"
	}

	keyPath := os.Getenv("JWT_ACCESS_PUBLIC_KEY_PATH")
	if keyPath == "" {
		keyPath = "certs/jwt_access_public.pem"
	}

	pubKey, err := loadRSAPublicKey(keyPath)
	if err != nil {
		log.Printf("[ERROR] failed to load RSA public key: %v", err)
		return nil, fmt.Errorf("failed to load RSA public key: %w", err)
	}

	safeKeyPath := strings.NewReplacer("\r", "", "\n", "").Replace(keyPath)
	safePort := strings.NewReplacer("\r", "", "\n", "").Replace(port)
	safeAppEnv := strings.NewReplacer("\r", "", "\n", "").Replace(appEnv)
	log.Printf("[INFO] [Auth-FastHTTP] Loaded RSA Public Key successfully from %s (Port: %s, Env: %s)", // #nosec G706 -- sanitized startup config
		safeKeyPath, safePort, safeAppEnv)

	return &Config{
		Port:            port,
		AppEnv:          appEnv,
		PublicKeyPath:   keyPath,
		GOGC:            gogc,
		GOMEMLIMIT:      gomemlimit,
		ParsedPublicKey: pubKey,
		PkgConfig:       config.LoadConfig(),
	}, nil
}

// loadRSAPublicKey reads and parses an RSA public key from OpenSSL PEM-encoded file.
//
// Params:
//   - path: string filepath to the .pem file.
//
// Returns:
//   - *rsa.PublicKey: parsed cryptographic public key.
//   - error: file reading or parsing error if any.
func loadRSAPublicKey(path string) (*rsa.PublicKey, error) {
	keyBytes, err := findKeyFile(path)
	if err != nil {
		return nil, err
	}

	block, _ := pem.Decode(keyBytes)
	if block == nil {
		safePath := strings.NewReplacer("\r", "", "\n", "").Replace(path)
		log.Printf("[ERROR] file '%s' does not contain a valid OpenSSL PEM block", safePath) // #nosec G706 -- sanitized filepath
		return nil, fmt.Errorf("file '%s' does not contain a valid OpenSSL PEM block", path)
	}

	return jwt.ParseRSAPublicKeyFromPEM(keyBytes)
}

// findKeyFile attempts to locate a key file by checking path candidates.
//
// Params:
//   - path: string initial file path.
//
// Returns:
//   - []byte: read file bytes.
//   - error: not found error if all candidates fail.
func findKeyFile(path string) ([]byte, error) {
	cleanPath := filepath.Clean(path)
	candidates := []string{
		cleanPath,
		filepath.Join("certs", cleanPath),
		filepath.Join("..", cleanPath),
		filepath.Join("..", "certs", filepath.Base(cleanPath)),
		filepath.Join("..", "..", "certs", filepath.Base(cleanPath)),
		filepath.Join("/app/certs", filepath.Base(cleanPath)),
		filepath.Join("/workspace/certs", filepath.Base(cleanPath)),
	}

	for _, cand := range candidates {
		if data, err := os.ReadFile(cand); err == nil && len(data) > 0 {
			return data, nil
		}
	}

	// Try checking if it starts with certs/ already
	if strings.HasPrefix(cleanPath, "certs/") {
		base := strings.TrimPrefix(cleanPath, "certs/")
		extraCandidates := []string{
			filepath.Join("..", "certs", base),
			filepath.Join("..", "..", "certs", base),
		}
		for _, cand := range extraCandidates {
			if data, err := os.ReadFile(cand); err == nil && len(data) > 0 {
				return data, nil
			}
		}
	}
	log.Printf("[ERROR] unable to locate RSA public key at '%s' or fallback directories", path)
	return nil, fmt.Errorf("unable to locate RSA public key at '%s' or fallback directories", path)
}
