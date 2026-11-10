package crawler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// SIACrawler handles Singapore Airlines Cargo (prefix 618).
type SIACrawler struct {
	client          *http.Client
	targetServiceID string
}

func NewSIACrawler() *SIACrawler {
	return &SIACrawler{
		client:          DefaultHTTPClient(),
		targetServiceID: "618f5141-5855-4f64-b29c-992dc23daa2f",
	}
}

func (c *SIACrawler) CarrierName() string {
	return "Singapore Airlines Cargo (SQ/618)"
}

type siaDetailsRequest struct {
	AWBPrefix string `json:"awbPrefix"`
	AWBSuffix string `json:"awbSuffix"`
	Type      string `json:"type"`
}

type siaDetailsResponse struct {
	AWBNumber string `json:"awbNumber"`
	Status    string `json:"status"`
	Weight    string `json:"weight"`
	Pieces    string `json:"pieces"`
	Message   string `json:"message"`
}

func (c *SIACrawler) Crawl(ctx context.Context, awb string) (float64, error) {
	prefix, suffix := SplitAWB(awb)
	if prefix != "618" || suffix == "" {
		return 0, fmt.Errorf("invalid SIA Cargo AWB format: %s", awb)
	}

	url := fmt.Sprintf("https://cube.ccnexchange.com/quick-service/%s/PP/1/TrackSearch_Details", c.targetServiceID)

	payload := siaDetailsRequest{
		AWBPrefix: prefix,
		AWBSuffix: suffix,
		Type:      "public",
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return 0, err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://www.siacargo.com")
	req.Header.Set("Referer", "https://www.siacargo.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")

	resp, err := c.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("failed to call SIA Cargo API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBytes, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("SIA Cargo API returned status %d: %s", resp.StatusCode, string(respBytes))
	}

	var res siaDetailsResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return 0, fmt.Errorf("failed to decode SIA response: %w", err)
	}

	if res.Weight == "" {
		return 0, fmt.Errorf("SIA response for AWB %s contains no weight: status=%s", awb, res.Status)
	}

	return ParseWeightString(res.Weight)
}
