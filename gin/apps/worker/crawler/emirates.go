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

// EmiratesCrawler handles Emirates SkyCargo (prefix 176).
type EmiratesCrawler struct {
	client *http.Client
}

func NewEmiratesCrawler() *EmiratesCrawler {
	return &EmiratesCrawler{
		client: DefaultHTTPClient(),
	}
}

func (c *EmiratesCrawler) CarrierName() string {
	return "Emirates SkyCargo (EK/176)"
}

func (c *EmiratesCrawler) Crawl(ctx context.Context, awb string) (float64, error) {
	prefix, suffix := SplitAWB(awb)
	if prefix != "176" || suffix == "" {
		return 0, fmt.Errorf("invalid Emirates SkyCargo AWB format: %s", awb)
	}

	formattedAWB := fmt.Sprintf("%s-%s", prefix, suffix)
	url := "https://eskycargo.emirates.com/app/offerandorder/api/track-request"

	payload := map[string]interface{}{
		"awbNumber": formattedAWB,
		"prefix":    prefix,
		"suffix":    suffix,
	}

	bodyBytes, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return 0, err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
	req.Header.Set("Referer", "https://eskycargo.emirates.com/app/offerandorder/#/home/find-offer")

	resp, err := c.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("failed to call Emirates SkyCargo API: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("failed to read Emirates response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("crawl Emirates SkyCargo API returned status %d: %s", resp.StatusCode, string(body))
	}

	var rawData map[string]interface{}
	if err := json.Unmarshal(body, &rawData); err != nil {
		re := regexp.MustCompile(`(?i)"(?:grossWeight|weight|totalWeight)"\s*:\s*"?([0-9\.]+)"?`)
		if m := re.FindStringSubmatch(string(body)); len(m) > 1 {
			return ParseWeightString(m[1])
		}
		return 0, fmt.Errorf("failed to decode Emirates JSON: %w", err)
	}

	for _, k := range []string{"grossWeight", "weight", "totalWeight", "actualWeight"} {
		if val, exists := rawData[k]; exists && val != nil {
			return ParseWeightString(fmt.Sprintf("%v", val))
		}
	}

	return 0, fmt.Errorf("gross weight not found in Emirates SkyCargo response for AWB %s", awb)
}
