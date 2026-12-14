// Package firecrawlalexandria reads Cninfo filings and Eastmoney 龙虎榜 data
// through Firecrawl Alexandria (POST /v2/scrape with an "alexandria" call).
// It is optional: without a Firecrawl API key every call returns
// ErrMissingAPIKey and callers keep their existing sources.
package firecrawlalexandria

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	Source         = "firecrawl-alexandria"
	DefaultBaseURL = "https://api.firecrawl.dev"
	APIKeyEnv      = "FIRECRAWL_API_KEY"

	ProviderCninfo    = "cninfo-com-cn"
	ProviderEastmoney = "data-eastmoney-com"

	CapabilityListAnnouncements       = "company-filings/list_announcements"
	CapabilitySearchAnnouncements     = "company-filings/search_announcements"
	CapabilityGetAnnouncement         = "company-filings/get_announcement"
	CapabilityGetFinancialStatement   = "company-filings/get_financial_statement"
	CapabilityGetKeyIndicators        = "company-filings/get_key_indicators"
	CapabilityLeaderboardDaily        = "equities/leaderboard_daily"
	CapabilityLeaderboardStock        = "equities/leaderboard_stock"
	CapabilityLeaderboardStockHistory = "equities/leaderboard_stock_history"

	origin = "easy-stock"
)

// ErrMissingAPIKey means no Firecrawl API key is configured, so the provider is off.
var ErrMissingAPIKey = errors.New("firecrawl alexandria: FIRECRAWL_API_KEY is not configured")

// ErrNoData means Alexandria answered but the upstream had no matching record.
var ErrNoData = errors.New("firecrawl alexandria: no data")

// APIError is a non-2xx HTTP response from the Firecrawl API, or an error
// reported for the Alexandria call itself (Code is set in that case).
type APIError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("firecrawl alexandria: %s (%d): %s", e.Code, e.StatusCode, e.Message)
	}
	return fmt.Sprintf("firecrawl alexandria: HTTP %d: %s", e.StatusCode, e.Message)
}

// IsAuthError reports whether the key was rejected or lacks access.
func IsAuthError(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusForbidden)
}

type Client struct {
	baseURL    string
	httpClient *http.Client
	apiKey     func() string
}

type Option func(*Client)

func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		c.baseURL = strings.TrimRight(baseURL, "/")
	}
}

func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

// WithAPIKey sets where the key comes from, e.g. the saved settings
// credentials. When it returns an empty string FIRECRAWL_API_KEY is used.
func WithAPIKey(apiKey func() string) Option {
	return func(c *Client) {
		c.apiKey = apiKey
	}
}

func NewClient(opts ...Option) *Client {
	c := &Client{
		baseURL:    DefaultBaseURL,
		httpClient: &http.Client{Timeout: 60 * time.Second},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func (c *Client) key() string {
	if c.apiKey != nil {
		if key := strings.TrimSpace(c.apiKey()); key != "" {
			return key
		}
	}
	return strings.TrimSpace(os.Getenv(APIKeyEnv))
}

// Enabled reports whether a Firecrawl API key is configured.
func (c *Client) Enabled() bool {
	return c != nil && c.key() != ""
}

type call struct {
	Provider   string         `json:"provider"`
	Capability string         `json:"capability"`
	Options    map[string]any `json:"options,omitempty"`
}

type scrapeRequest struct {
	Alexandria call   `json:"alexandria"`
	Origin     string `json:"origin"`
}

type scrapeResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
	Data    struct {
		Alexandria []struct {
			Provider   string          `json:"provider"`
			Capability string          `json:"capability"`
			Data       json.RawMessage `json:"data"`
			Error      *struct {
				Code    string `json:"code"`
				Message string `json:"message"`
				Status  int    `json:"status"`
			} `json:"error"`
		} `json:"alexandria"`
	} `json:"data"`
}

// Call runs one Alexandria capability, decodes its data into out and returns
// the call latency.
func (c *Client) Call(ctx context.Context, provider, capability string, options map[string]any, out any) (time.Duration, error) {
	key := c.key()
	if key == "" {
		return 0, ErrMissingAPIKey
	}
	body, err := json.Marshal(scrapeRequest{Alexandria: call{Provider: provider, Capability: capability, Options: options}, Origin: origin})
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v2/scrape", bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "easy-stock")

	start := time.Now()
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("firecrawl alexandria %s/%s: %w", provider, capability, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	latency := time.Since(start)
	if err != nil {
		return latency, fmt.Errorf("firecrawl alexandria %s/%s: read response: %w", provider, capability, err)
	}
	var payload scrapeResponse
	decodeErr := json.Unmarshal(raw, &payload)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := strings.TrimSpace(payload.Error)
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return latency, &APIError{StatusCode: resp.StatusCode, Message: message}
	}
	if decodeErr != nil {
		return latency, fmt.Errorf("firecrawl alexandria %s/%s: parse response: %w", provider, capability, decodeErr)
	}
	if !payload.Success {
		return latency, &APIError{StatusCode: resp.StatusCode, Message: firstNonEmpty(payload.Error, "request was not successful")}
	}
	if len(payload.Data.Alexandria) == 0 {
		return latency, fmt.Errorf("firecrawl alexandria %s/%s: parse response: empty alexandria result", provider, capability)
	}
	result := payload.Data.Alexandria[0]
	if result.Error != nil {
		if result.Error.Code == "not_found" {
			return latency, fmt.Errorf("%w: %s", ErrNoData, result.Error.Message)
		}
		return latency, &APIError{StatusCode: result.Error.Status, Code: result.Error.Code, Message: result.Error.Message}
	}
	if len(result.Data) == 0 || string(result.Data) == "null" {
		return latency, fmt.Errorf("%w: %s/%s returned no data", ErrNoData, provider, capability)
	}
	if err := json.Unmarshal(result.Data, out); err != nil {
		return latency, fmt.Errorf("firecrawl alexandria %s/%s: parse data: %w", provider, capability, err)
	}
	return latency, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
