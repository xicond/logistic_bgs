package crawler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
)

// CathayCrawler handles Cathay Pacific Cargo (prefix 160).
type CathayCrawler struct {
	client *http.Client
}

func NewCathayCrawler() *CathayCrawler {
	return &CathayCrawler{
		client: DefaultHTTPClient(),
	}
}

func (c *CathayCrawler) CarrierName() string {
	return "Cathay Pacific Cargo (CX/160)"
}

func (c *CathayCrawler) Crawl(ctx context.Context, awb string) (float64, error) {
	prefix, suffix := SplitAWB(awb)
	if prefix != "160" || suffix == "" {
		return 0, fmt.Errorf("invalid Cathay Pacific AWB format: %s", awb)
	}

	formattedAWB := fmt.Sprintf("%s-%s", prefix, suffix)
	url := fmt.Sprintf("https://api.cathaypacific.com/cargo-shipments/v1/tracking?awbNumber=%s", formattedAWB)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
	req.Header.Set("Origin", "https://www.cathaycargo.com")
	req.Header.Set("Referer", "https://www.cathaycargo.com/en-us/track-and-trace.html")

	resp, err := c.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("failed to call Cathay Pacific tracking API: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("failed to read Cathay response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("crawl Cathay Pacific API returned status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	// Parse JSON looking for weight
	var rawData map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &rawData); err != nil {
		// Fallback to regex on body
		re := regexp.MustCompile(`(?i)"(?:grossWeight|weight|totalWeight)"\s*:\s*"?([0-9\.]+)"?`)
		if m := re.FindStringSubmatch(string(bodyBytes)); len(m) > 1 {
			return ParseWeightString(m[1])
		}
		return 0, fmt.Errorf("failed to decode Cathay JSON: %w", err)
	}

	// Look for weight in response map
	for _, k := range []string{"grossWeight", "weight", "totalWeight", "actualWeight"} {
		if val, exists := rawData[k]; exists && val != nil {
			return ParseWeightString(fmt.Sprintf("%v", val))
		}
	}

	return 0, fmt.Errorf("gross weight not found in Cathay Pacific response for AWB %s", awb)
}
