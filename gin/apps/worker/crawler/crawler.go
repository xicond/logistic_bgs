package crawler

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	ErrCarrierUnsupported = errors.New("carrier unsupported or invalid prefix")
	ErrGrossWeightNotFound = errors.New("gross weight not found in tracking response")
)

// CarrierCrawler defines the interface for carrier tracking crawlers.
type CarrierCrawler interface {
	CarrierName() string
	Crawl(ctx context.Context, awb string) (float64, error)
}

// SplitAWB extracts prefix and suffix from an AWB string (e.g. "618-56360894" -> "618", "56360894").
func SplitAWB(awb string) (string, string) {
	cleaned := strings.TrimSpace(awb)
	cleaned = strings.Trim(cleaned, "()[]{}:.")

	if idx := strings.Index(cleaned, "-"); idx > 0 {
		return cleaned[:idx], cleaned[idx+1:]
	}
	if len(cleaned) > 3 {
		return cleaned[:3], cleaned[3:]
	}
	return cleaned, ""
}

// ParseWeightString parses weights like "281K", "281 KG", "281.50", "281,50", "150L" (lbs -> kg) into kg float64.
func ParseWeightString(val string) (float64, error) {
	s := strings.TrimSpace(val)
	if s == "" {
		return 0, ErrGrossWeightNotFound
	}

	upper := strings.ToUpper(s)
	isLbs := strings.HasSuffix(upper, "L") || strings.HasSuffix(upper, "LBS") || strings.HasSuffix(upper, "LB")

	// Strip units
	cleaned := regexp.MustCompile(`(?i)[a-z]+`).ReplaceAllString(s, "")
	cleaned = strings.TrimSpace(cleaned)
	cleaned = strings.ReplaceAll(cleaned, ",", ".")

	w, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, fmt.Errorf("failed to parse weight %q: %w", val, err)
	}

	if isLbs {
		w = w * 0.45359237 // convert lbs to kg
	}

	return math.Round(w*100) / 100, nil
}

// DefaultHTTPClient provides a pooled HTTP client with reasonable timeouts.
func DefaultHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        100,
			MaxIdleConnsPerHost: 20,
			IdleConnTimeout:     60 * time.Second,
		},
	}
}

// GetCrawler returns the carrier crawler corresponding to the AWB prefix.
func GetCrawler(awb string) (CarrierCrawler, error) {
	prefix, _ := SplitAWB(awb)
	switch prefix {
	case "618":
		return NewSIACrawler(), nil
	case "126", "888":
		return NewGarudaCrawler(prefix), nil
	case "160":
		return NewCathayCrawler(), nil
	case "176":
		return NewEmiratesCrawler(), nil
	case "235":
		return NewTurkishCrawler(), nil
	default:
		return nil, fmt.Errorf("%w: %s (prefix: %s)", ErrCarrierUnsupported, awb, prefix)
	}
}
