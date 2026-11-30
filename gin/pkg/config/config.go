package config

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config represents the application configuration settings loaded from environment
// variables and .env files, including server, database, JWT, Redis, and GC tuning parameters.
type Config struct {
	ServerPort                 string
	AppEnv                     string
	BaseURL                    string
	DBDriver                   string
	DBHost                     string
	DBPort                     string
	DBUser                     string
	DBPassword                 string
	DBName                     string
	DBSSLMode                  string
	DBMaxOpenConns             int
	DBMaxIdleConns             int
	DBConnMaxLifetimeMinutes   int
	DBReplicaHosts             string
	DBReplicaDSNs              string
	DBReplicationLagWindowSec  int
	JWTAccessPrivateKeyPath    string
	JWTAccessPublicKeyPath     string
	JWTRefreshPrivateKeyPath   string
	JWTRefreshPublicKeyPath    string
	JWTAccessExpirationMinutes int
	JWTRefreshExpirationDays   int
	GOGC                       string
	GOMEMLIMIT                 string
	RedisHost                  string
	RedisPort                  string
	RedisPassword              string
	RedisDB                    int
	RateLimitRequests          int
	RateLimitWindowSeconds     int
	GRPCPort                   string
	RESTPort                   string
	AuthGRPCAddr               string
	EnableGRPCReflection       bool
	TrustedProxies             []string
	PythonBin                  string
	QuotationParserScript      string
}

// LoadConfig reads configuration settings from environment variables and available .env files,
// applying sensible production and development defaults when specific variables are unset.
func LoadConfig() *Config {
	return LoadConfigWithEnvFile("")
}

// LoadTestConfig loads configuration specifically for testing, prioritizing .env.test.
func LoadTestConfig() *Config {
	return LoadConfigWithEnvFile(".env.test")
}

// LoadConfigWithEnvFile reads configuration settings from a given env file (or .env / .env.test based on APP_ENV)
// and environment variables, applying sensible defaults.
func LoadConfigWithEnvFile(envFile string) *Config {
	if envFile != "" {
		envPaths := []string{envFile, "../" + envFile, "../../" + envFile, "../../../" + envFile}
		for _, path := range envPaths {
			if _, err := os.Stat(path); err == nil {
				_ = godotenv.Overload(path)
				break
			}
		}
	} else {
		// When APP_ENV == "test", check .env.test first
		if os.Getenv("APP_ENV") == "test" {
			testPaths := []string{".env.test", "../.env.test", "../../.env.test", "../../../.env.test"}
			for _, path := range testPaths {
				if _, err := os.Stat(path); err == nil {
					_ = godotenv.Overload(path)
					break
				}
			}
		}
		// Try loading .env from various relative locations
		envPaths := []string{".env", "../.env", "../../.env", "../../../.env"}
		for _, path := range envPaths {
			if _, err := os.Stat(path); err == nil {
				_ = godotenv.Load(path)
				break
			}
		}
	}

	appEnv := getEnv("APP_ENV", "development")
	defaultReflection := appEnv != "production"

	return &Config{
		ServerPort:                 getEnv("PORT", "8080"),
		AppEnv:                     appEnv,
		BaseURL:                    getEnv("BASE_URL", "http://localhost:8080/api"),
		DBDriver:                   getEnv("DB_DRIVER", "postgres"),
		DBHost:                     getEnv("DB_HOST", "localhost"),
		DBPort:                     getEnv("DB_PORT", "5432"),
		DBUser:                     getEnv("DB_USER", "postgres"),
		DBPassword:                 getEnv("DB_PASSWORD", "postgres"),
		DBName:                     getEnv("DB_NAME", "logistic_bgs"),
		DBSSLMode:                  getEnv("DB_SSLMODE", "disable"),
		DBMaxOpenConns:             getEnvAsInt("DB_MAX_OPEN_CONNS", 25),
		DBMaxIdleConns:             getEnvAsInt("DB_MAX_IDLE_CONNS", 10),
		DBConnMaxLifetimeMinutes:   getEnvAsInt("DB_CONN_MAX_LIFETIME_MINUTES", 30),
		DBReplicaHosts:             getEnv("DB_REPLICA_HOSTS", ""),
		DBReplicaDSNs:              getEnv("DB_REPLICA_DSNS", ""),
		DBReplicationLagWindowSec:  getEnvAsInt("DB_REPLICATION_LAG_WINDOW_SECONDS", 5),
		JWTAccessPrivateKeyPath:    resolveFilePath(getSecretPemPath("JWT_SECRET", "JWT_ACCESS_PRIVATE_KEY_PATH", "certs/jwt_access_private.pem")),
		JWTAccessPublicKeyPath:     resolveFilePath(getEnv("JWT_ACCESS_PUBLIC_KEY_PATH", "certs/jwt_access_public.pem")),
		JWTRefreshPrivateKeyPath:   resolveFilePath(getSecretPemPath("REFRESH_SECRET", "JWT_REFRESH_PRIVATE_KEY_PATH", "certs/jwt_refresh_private.pem")),
		JWTRefreshPublicKeyPath:    resolveFilePath(getEnv("JWT_REFRESH_PUBLIC_KEY_PATH", "certs/jwt_refresh_public.pem")),
		JWTAccessExpirationMinutes: getEnvAsInt("JWT_ACCESS_EXPIRATION_MINUTES", 15),
		JWTRefreshExpirationDays:   getEnvAsInt("JWT_REFRESH_EXPIRATION_DAYS", 7),
		GOGC:                       getEnv("GOGC", "100"),
		GOMEMLIMIT:                 getEnv("GOMEMLIMIT", "512MiB"),
		RedisHost:                  getEnv("REDIS_HOST", "localhost"),
		RedisPort:                  getEnv("REDIS_PORT", "6379"),
		RedisPassword:              getEnv("REDIS_PASSWORD", ""),
		RedisDB:                    getEnvAsInt("REDIS_DB", 0),
		RateLimitRequests:          getEnvAsInt("RATE_LIMIT_REQUESTS", 5),
		RateLimitWindowSeconds:     getEnvAsInt("RATE_LIMIT_WINDOW_SECONDS", 60),
		GRPCPort:                   getEnv("GRPC_PORT", "50051"),
		RESTPort:                   getEnv("REST_PORT", getEnv("PORT", "8080")),
		AuthGRPCAddr:               getEnv("AUTH_GRPC_ADDR", "localhost:50051"),
		EnableGRPCReflection:       getEnvAsBool("ENABLE_GRPC_REFLECTION", defaultReflection),
		TrustedProxies:             getEnvAsSlice("TRUSTED_PROXIES", []string{"127.0.0.1", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}),
		PythonBin:                  resolvePythonBin(getEnv("PYTHON_BIN", "python3")),
		QuotationParserScript:      resolveFilePath(getEnv("QUOTATION_PARSER_SCRIPT", "python/parse_quotation.py")),
	}
}

// resolvePythonBin checks if local python virtualenv exists, falling back to specified binary.
func resolvePythonBin(bin string) string {
	if bin != "" && bin != "python3" && bin != "python" {
		if _, err := os.Stat(bin); err == nil {
			return bin
		}
	}
	for _, candidate := range []string{
		"python/venv/bin/python3",
		"../python/venv/bin/python3",
		"../../python/venv/bin/python3",
		"../../../python/venv/bin/python3",
	} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return bin
}

// resolveFilePath searches for path existence, checking parent directories if relative path was not found in cwd.
func resolveFilePath(path string) string {
	if path == "" {
		return ""
	}
	if _, err := os.Stat(path); err == nil {
		return path
	}
	for _, prefix := range []string{"../", "../../", "../../../"} {
		candidate := filepath.Join(prefix, path)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return path
}

// getEnv retrieves an environment variable by key or returns defaultVal if empty/absent.
func getEnv(key, defaultVal string) string {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		return val
	}
	return defaultVal
}

// getEnvAsInt retrieves an environment variable as an integer or returns defaultVal on failure.
func getEnvAsInt(key string, defaultVal int) int {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		if intVal, err := strconv.Atoi(val); err == nil {
			return intVal
		}
	}
	return defaultVal
}

// getEnvAsBool retrieves an environment variable as a boolean or returns defaultVal on failure.
func getEnvAsBool(key string, defaultVal bool) bool {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		if boolVal, err := strconv.ParseBool(val); err == nil {
			return boolVal
		}
	}
	return defaultVal
}

// getEnvAsSlice reads an environment variable and parses it as a comma-separated list of strings.
func getEnvAsSlice(key string, defaultVal []string) []string {
	if val := os.Getenv(key); strings.TrimSpace(val) != "" {
		parts := strings.Split(val, ",")
		var res []string
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				res = append(res, trimmed)
			}
		}
		if len(res) > 0 {
			return res
		}
	}
	return defaultVal
}

// getSecretPemPath resolves secret paths prioritizing primaryKey, then fallbackKey, then defaultVal.
func getSecretPemPath(primaryKey, fallbackKey, defaultVal string) string {
	if val := getEnv(primaryKey, ""); val != "" {
		return val
	}
	return getEnv(fallbackKey, defaultVal)
}

// GetBasePath extracts the normalized URL path prefix from BaseURL.
// Supports:
//   - "/api" -> "/api"
//   - "http://localhost:8080/api" -> "/api"
//   - "http://localhost:8080" -> ""
//   - "/" -> ""
//   - "" -> ""
func (c *Config) GetBasePath() string {
	if c == nil {
		return ""
	}
	raw := strings.TrimSpace(c.BaseURL)
	if raw == "" || raw == "/" {
		return ""
	}
	path := raw
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		if u, err := url.Parse(raw); err == nil {
			path = u.Path
		}
	}
	path = strings.TrimSpace(path)
	path = strings.TrimSuffix(path, "/")
	if path == "" || path == "/" {
		return ""
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path
}
