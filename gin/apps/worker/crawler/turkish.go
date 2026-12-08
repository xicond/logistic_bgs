package crawler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
)

// TurkishCrawler handles Turkish Cargo (prefix 235).
type TurkishCrawler struct {
	client *http.Client
}

func NewTurkishCrawler() *TurkishCrawler {
	return &TurkishCrawler{
		client: DefaultHTTPClient(),
	}
}

func (c *TurkishCrawler) CarrierName() string {
	return "Turkish Cargo (TK/235)"
}

func (c *TurkishCrawler) Crawl(ctx context.Context, awb string) (float64, error) {
	prefix, suffix := SplitAWB(awb)
	if prefix != "235" || suffix == "" {
		return 0, fmt.Errorf("invalid Turkish Cargo AWB format: %s", awb)
	}

	formattedAWB := fmt.Sprintf("%s-%s", prefix, suffix)
	url := "https://www.turkishcargo.com/api/tracking/search"

	payload := map[string]interface{}{
		"awbNumber": formattedAWB,
		"prefix":    prefix,
		"serial":    suffix,
	}

	bodyBytes, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return 0, err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
	req.Header.Set("Referer", "https://www.turkishcargo.com/en/cargo-tracking")

	resp, err := c.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("failed to call Turkish Cargo API: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("failed to read Turkish Cargo response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("crawl Turkish Cargo API returned status %d: %s", resp.StatusCode, string(body))
	}

	var rawData map[string]interface{}
	if err := json.Unmarshal(body, &rawData); err != nil {
		re := regexp.MustCompile(`(?i)"(?:grossWeight|weight|totalWeight)"\s*:\s*"?([0-9\.]+)"?`)
		if m := re.FindStringSubmatch(string(body)); len(m) > 1 {
			return ParseWeightString(m[1])
		}
		return 0, fmt.Errorf("failed to decode Turkish Cargo JSON: %w", err)
	}

	for _, k := range []string{"grossWeight", "weight", "totalWeight", "actualWeight"} {
		if val, exists := rawData[k]; exists && val != nil {
			return ParseWeightString(fmt.Sprintf("%v", val))
		}
	}

	return 0, fmt.Errorf("gross weight not found in Turkish Cargo response for AWB %s", awb)
}
