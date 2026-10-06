package config_test

import (
	"testing"

	"logistic_bgs/pkg/config"
)

func TestConfig_GetBasePath(t *testing.T) {
	tests := []struct {
		name     string
		baseURL  string
		expected string
	}{
		{
			name:     "path only with leading slash",
			baseURL:  "/api",
			expected: "/api",
		},
		{
			name:     "path only without leading slash",
			baseURL:  "api",
			expected: "/api",
		},
		{
			name:     "path with trailing slash",
			baseURL:  "/api/",
			expected: "/api",
		},
		{
			name:     "full URL with /api path",
			baseURL:  "http://localhost:8080/api",
			expected: "/api",
		},
		{
			name:     "full URL with /api/ and trailing slash",
			baseURL:  "http://localhost:8080/api/",
			expected: "/api",
		},
		{
			name:     "full URL without path",
			baseURL:  "http://localhost:8080",
			expected: "",
		},
		{
			name:     "full URL with root path",
			baseURL:  "http://localhost:8080/",
			expected: "",
		},
		{
			name:     "root slash only",
			baseURL:  "/",
			expected: "",
		},
		{
			name:     "empty string",
			baseURL:  "",
			expected: "",
		},
		{
			name:     "whitespace only",
			baseURL:  "   ",
			expected: "",
		},
		{
			name:     "nested path",
			baseURL:  "https://example.com/api/v2",
			expected: "/api/v2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{BaseURL: tt.baseURL}
			got := cfg.GetBasePath()
			if got != tt.expected {
				t.Errorf("GetBasePath() for BaseURL=%q = %q; want %q", tt.baseURL, got, tt.expected)
			}
		})
	}

	// Test nil config safely returns ""
	var nilCfg *config.Config
	if got := nilCfg.GetBasePath(); got != "" {
		t.Errorf("GetBasePath() for nil config = %q; want empty string", got)
	}
}
