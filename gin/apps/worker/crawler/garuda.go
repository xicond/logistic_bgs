package crawler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// GarudaCrawler handles Garuda Indonesia Cargo (prefixes 126 and 888).
type GarudaCrawler struct {
	client      *http.Client
	carrierCode string
}

func NewGarudaCrawler(carrierCode string) *GarudaCrawler {
	if carrierCode == "" {
		carrierCode = "888"
	}
	return &GarudaCrawler{
		client:      DefaultHTTPClient(),
		carrierCode: carrierCode,
	}
}

func (c *GarudaCrawler) CarrierName() string {
	return fmt.Sprintf("Garuda Indonesia Cargo (GA/%s)", c.carrierCode)
}

type garudaRecord struct {
	AWBNo            string `json:"AWBNo"`
	TrackAWBNo       string `json:"TrackAWBNo"`
	AWBStatus        string `json:"AWBStatus"`
	GrossWeight      string `json:"GrossWeight"`
	TotalGrossWeight string `json:"TotalGrossWeight"`
	ChargeableWeight string `json:"ChargeableWeight"`
}

type garudaResponse struct {
	Table0 []garudaRecord `json:"Table0"`
}

func (c *GarudaCrawler) Crawl(ctx context.Context, awb string) (float64, error) {
	prefix, suffix := SplitAWB(awb)
	carrierCode := c.carrierCode
	if prefix == "126" || prefix == "888" {
		carrierCode = prefix
	}

	awbNo := suffix
	if awbNo == "" {
		awbNo = awb
	}

	params := url.Values{}
	params.Set("AWBNo", awbNo)
	params.Set("CarrierCode", carrierCode)
	params.Set("BasedOn", "0")
	params.Set("AccountSNo", "0")
	params.Set("flag", "0")
	params.Set("AWBTrackingCaptchaCode", "")

	reqURL := fmt.Sprintf("https://icms.garuda-indonesia.com/Services/Shipment/AWBTrackingService.svc/GetAWBTrackingRecord?%s", params.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return 0, err
	}

	req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
	req.Header.Set("Referer", "https://icms.garuda-indonesia.com/HtmlFiles/AWBTracking/AWBTracking.html")

	resp, err := c.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("failed to call Garuda Indonesia API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBytes, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("crawl Garuda Indonesia API returned status %d: %s", resp.StatusCode, string(respBytes))
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("failed to read Garuda response body: %w", err)
	}

	// Garuda WCF returns a JSON string, which when parsed contains the inner JSON or directly parsed
	var rawStr string
	var res garudaResponse

	if err := json.Unmarshal(bodyBytes, &rawStr); err == nil {
		// Response is wrapped in a JSON string
		if err := json.Unmarshal([]byte(rawStr), &res); err != nil {
			return 0, fmt.Errorf("failed to unmarshal inner Garuda JSON: %w", err)
		}
	} else {
		// Response is direct JSON object
		if err := json.Unmarshal(bodyBytes, &res); err != nil {
			return 0, fmt.Errorf("failed to unmarshal Garuda JSON: %w", err)
		}
	}

	if len(res.Table0) == 0 {
		return 0, fmt.Errorf("crawl Garuda response contains no records for AWB %s", awb)
	}

	rec := res.Table0[0]
	weightStr := rec.GrossWeight
	if weightStr == "" || weightStr == "0" || weightStr == "0.000" {
		weightStr = rec.TotalGrossWeight
	}

	if weightStr == "" {
		return 0, fmt.Errorf("no gross weight found for Garuda AWB %s", awb)
	}

	return ParseWeightString(weightStr)
}
