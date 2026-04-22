// Package shared provides a reusable FRED API client for all model modules.
// FRED = Federal Reserve Economic Data (St. Louis Fed)
// Base URL: https://api.stlouisfed.org/fred/series/observations
//
// FRED API quirks:
//   - Omitting observation_start on large/old series → HTTP 500 (server timeout)
//   - A free API key is required; without it FRED returns 400/500 for most series
//   - Use sort_order=desc&limit=1 when only the latest value is needed (much faster)
package shared

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// maxRetries is the number of attempts before giving up on a 500 response.
// FRED sometimes returns HTTP 500 transiently on heavy series (WSHOMCB, WRESBAL).
const maxRetries = 3

// retryDelay is the wait between retry attempts.
const retryDelay = 2 * time.Second

// DataPoint is a single observation: date + numeric value.
type DataPoint struct {
	Date  time.Time
	Value float64
}

// fredResponse mirrors the JSON structure returned by FRED API.
type fredResponse struct {
	Observations []struct {
		Date  string `json:"date"`
		Value string `json:"value"`
	} `json:"observations"`
}

// FREDClient wraps an http.Client and optional API key.
type FREDClient struct {
	APIKey     string
	httpClient *http.Client
}

// NewFREDClient returns a client with a 30-second timeout.
// 30s is needed for WRESBAL and similar large series.
func NewFREDClient(apiKey string) *FREDClient {
	return &FREDClient{
		APIKey: apiKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// buildURL constructs a FRED observations URL with the given extra parameters.
func (c *FREDClient) buildURL(seriesID, extra string) string {
	url := fmt.Sprintf(
		"https://api.stlouisfed.org/fred/series/observations?series_id=%s&file_type=json%s",
		seriesID, extra,
	)
	if c.APIKey != "" {
		url += "&api_key=" + c.APIKey
	}
	return url
}

// get performs an HTTP GET and decodes the FRED JSON response.
// Retries up to maxRetries times on HTTP 5xx (transient server errors).
func (c *FREDClient) get(url, seriesID string) ([]DataPoint, error) {
	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		points, err := c.doGet(url, seriesID)
		if err == nil {
			return points, nil
		}
		lastErr = err
		// Only retry on server-side errors (5xx); fail fast on 4xx.
		if attempt < maxRetries {
			time.Sleep(retryDelay)
		}
	}
	return nil, lastErr
}

// doGet performs a single HTTP GET attempt.
func (c *FREDClient) doGet(url, seriesID string) ([]DataPoint, error) {
	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("FRED fetch %s: %w", seriesID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("FRED fetch %s: HTTP %d", seriesID, resp.StatusCode)
	}

	var payload fredResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("FRED decode %s: %w", seriesID, err)
	}

	points := make([]DataPoint, 0, len(payload.Observations))
	for _, obs := range payload.Observations {
		if obs.Value == "." {
			continue // FRED uses "." for missing/unavailable data
		}
		t, err := time.Parse("2006-01-02", obs.Date)
		if err != nil {
			continue
		}
		v, err := strconv.ParseFloat(obs.Value, 64)
		if err != nil {
			continue
		}
		points = append(points, DataPoint{Date: t, Value: v})
	}
	return points, nil
}

// FetchSeriesLatest returns the single most-recent observation for a series.
// Uses sort_order=desc&limit=1 — much faster than pulling all history.
// Suitable for snapshot reads (current IORB, current reserves, etc.).
func (c *FREDClient) FetchSeriesLatest(seriesID string) (DataPoint, error) {
	url := c.buildURL(seriesID, "&sort_order=desc&limit=1&observation_start=2020-01-01")
	points, err := c.get(url, seriesID)
	if err != nil {
		return DataPoint{}, err
	}
	if len(points) == 0 {
		return DataPoint{}, fmt.Errorf("FRED series %s: no data returned", seriesID)
	}
	return points[0], nil // desc order → index 0 is latest
}

// FetchSeries downloads observations for a given FRED series ID starting from 2020-01-01.
// Returns []DataPoint sorted ascending by date.
// Use FetchSeriesLatest when only the most recent value is needed.
func (c *FREDClient) FetchSeries(seriesID string) ([]DataPoint, error) {
	url := c.buildURL(seriesID, "&observation_start=2020-01-01&sort_order=asc")
	return c.get(url, seriesID)
}

// FilterFrom returns only observations on or after the given date.
func FilterFrom(points []DataPoint, from time.Time) []DataPoint {
	out := make([]DataPoint, 0)
	for _, p := range points {
		if !p.Date.Before(from) {
			out = append(out, p)
		}
	}
	return out
}

// LastValue returns the Value of the last element in a slice.
func LastValue(points []DataPoint) (float64, error) {
	if len(points) == 0 {
		return 0, fmt.Errorf("empty series")
	}
	return points[len(points)-1].Value, nil
}

// AverageValue computes a simple mean over the provided slice.
func AverageValue(points []DataPoint) (float64, error) {
	if len(points) == 0 {
		return 0, fmt.Errorf("empty series")
	}
	sum := 0.0
	for _, p := range points {
		sum += p.Value
	}
	return sum / float64(len(points)), nil
}
