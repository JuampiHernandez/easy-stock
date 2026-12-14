package firecrawlalexandria

import (
	"context"
	"fmt"
	"strings"
	"time"

	"easy-stock/backend/internal/foundation"
)

var shanghai = time.FixedZone("Asia/Shanghai", 8*60*60)

// Announcement is one Cninfo filing record. PDFURL points at the document on
// static.cninfo.com.cn; the filing text itself is only in that PDF.
type Announcement struct {
	ID         string  `json:"announcement_id"`
	Title      string  `json:"title"`
	Date       string  `json:"announcement_date"`
	TimeMS     int64   `json:"announcement_time_ms"`
	Type       string  `json:"announcement_type"`
	SecCode    string  `json:"sec_code"`
	SecName    string  `json:"sec_name"`
	OrgID      string  `json:"org_id"`
	PageColumn string  `json:"page_column"`
	FileType   string  `json:"file_type"`
	FileSizeKB float64 `json:"file_size_kb"`
	PDFURL     string  `json:"pdf_url"`
	DetailURL  string  `json:"detail_url"`
	SourceURL  string  `json:"source_url"`
}

type AnnouncementPage struct {
	Announcements []Announcement `json:"announcements"`
	Count         int            `json:"count"`
	HasMore       bool           `json:"has_more"`
	Page          int            `json:"page"`
	SourceURL     string         `json:"source_url"`
}

// ListAnnouncementsOptions mirrors the list_announcements inputs.
type ListAnnouncementsOptions struct {
	StockCode string
	SearchKey string
	Category  string
	DateFrom  string
	DateTo    string
	Page      int
	PageSize  int
}

func (o ListAnnouncementsOptions) values() map[string]any {
	options := map[string]any{}
	setString(options, "stock_code", o.StockCode)
	setString(options, "search_key", o.SearchKey)
	setString(options, "category", o.Category)
	setString(options, "date_from", o.DateFrom)
	setString(options, "date_to", o.DateTo)
	setInt(options, "page", o.Page)
	setInt(options, "page_size", o.PageSize)
	return options
}

// SearchAnnouncementsOptions mirrors the search_announcements inputs.
type SearchAnnouncementsOptions struct {
	Query    string
	InBody   bool
	DateFrom string
	DateTo   string
	Page     int
	PageSize int
}

func (c *Client) ListAnnouncements(ctx context.Context, opts ListAnnouncementsOptions) (AnnouncementPage, error) {
	var page AnnouncementPage
	_, err := c.Call(ctx, ProviderCninfo, CapabilityListAnnouncements, opts.values(), &page)
	return page, err
}

func (c *Client) SearchAnnouncements(ctx context.Context, opts SearchAnnouncementsOptions) (AnnouncementPage, error) {
	if strings.TrimSpace(opts.Query) == "" {
		return AnnouncementPage{}, fmt.Errorf("firecrawl alexandria: search query is required")
	}
	options := map[string]any{"query": strings.TrimSpace(opts.Query)}
	if opts.InBody {
		options["in_body"] = true
	}
	setString(options, "date_from", opts.DateFrom)
	setString(options, "date_to", opts.DateTo)
	setInt(options, "page", opts.Page)
	setInt(options, "page_size", opts.PageSize)
	var page AnnouncementPage
	_, err := c.Call(ctx, ProviderCninfo, CapabilitySearchAnnouncements, options, &page)
	return page, err
}

func (c *Client) GetAnnouncement(ctx context.Context, announcementID string) (Announcement, error) {
	announcementID = strings.TrimSpace(announcementID)
	if announcementID == "" {
		return Announcement{}, fmt.Errorf("firecrawl alexandria: announcement id is required")
	}
	var announcement Announcement
	_, err := c.Call(ctx, ProviderCninfo, CapabilityGetAnnouncement, map[string]any{"announcement_id": announcementID}, &announcement)
	return announcement, err
}

// StatementLine is one line item (营业总收入, 总资产, ...) with its values per period.
type StatementLine struct {
	Label  string `json:"label"`
	Values []struct {
		Period string   `json:"period"`
		Value  *float64 `json:"value"`
	} `json:"values"`
}

type FinancialStatement struct {
	StockCode string          `json:"stock_code"`
	Name      string          `json:"name"`
	Statement string          `json:"statement"`
	Currency  string          `json:"currency"`
	Unit      string          `json:"unit"`
	Annual    []StatementLine `json:"annual"`
	HalfYear  []StatementLine `json:"half_year"`
	Q1        []StatementLine `json:"q1"`
	Q3        []StatementLine `json:"q3"`
	SourceURL string          `json:"source_url"`
}

// GetFinancialStatement reads the income, balance or cashflow statement.
func (c *Client) GetFinancialStatement(ctx context.Context, stockCode string, statement string) (FinancialStatement, error) {
	code, err := aShareCode(stockCode)
	if err != nil {
		return FinancialStatement{}, err
	}
	switch statement {
	case "income", "balance", "cashflow":
	default:
		return FinancialStatement{}, fmt.Errorf("firecrawl alexandria: statement must be income, balance or cashflow")
	}
	var result FinancialStatement
	_, err = c.Call(ctx, ProviderCninfo, CapabilityGetFinancialStatement, map[string]any{"stock_code": code, "statement": statement}, &result)
	return result, err
}

type KeyIndicatorPeriod struct {
	EndDate            string   `json:"end_date"`
	EPS                *float64 `json:"eps"`
	BVPS               *float64 `json:"bvps"`
	ROEWeightedPct     *float64 `json:"roe_weighted_pct"`
	GrossMarginPct     *float64 `json:"gross_margin_pct"`
	DebtToAssetsPct    *float64 `json:"debt_to_assets_pct"`
	RevenueGrowthPct   *float64 `json:"revenue_growth_pct"`
	NetProfitGrowthPct *float64 `json:"net_profit_growth_pct"`
}

type KeyIndicators struct {
	StockCode string               `json:"stock_code"`
	Name      string               `json:"name"`
	Annual    []KeyIndicatorPeriod `json:"annual"`
	HalfYear  []KeyIndicatorPeriod `json:"half_year"`
	Q1        []KeyIndicatorPeriod `json:"q1"`
	Q3        []KeyIndicatorPeriod `json:"q3"`
	SourceURL string               `json:"source_url"`
}

func (c *Client) GetKeyIndicators(ctx context.Context, stockCode string) (KeyIndicators, error) {
	code, err := aShareCode(stockCode)
	if err != nil {
		return KeyIndicators{}, err
	}
	var result KeyIndicators
	_, err = c.Call(ctx, ProviderCninfo, CapabilityGetKeyIndicators, map[string]any{"stock_code": code}, &result)
	return result, err
}

// MarketAnnouncements matches the announcement provider contract: a symbol
// lists that company's Cninfo filings (query filters titles), a query alone
// runs a Cninfo full-text title search, and neither lists the latest filings.
// Cninfo does not use Eastmoney's announcement columns, so a specific
// category is reported as unsupported and the caller keeps its own source.
func (c *Client) MarketAnnouncements(ctx context.Context, query string, symbol string, category string, limit int) ([]foundation.MarketResearchItem, foundation.SourceMeta, error) {
	if !c.Enabled() {
		return nil, foundation.SourceMeta{}, ErrMissingAPIKey
	}
	if category = strings.TrimSpace(category); category != "" && category != "all" {
		return nil, foundation.SourceMeta{}, fmt.Errorf("firecrawl alexandria: announcement category %q is not supported by cninfo", category)
	}
	if limit <= 0 {
		limit = 50
	}
	pageSize := min(limit, 50)
	query = strings.TrimSpace(query)
	start := time.Now()
	var (
		page AnnouncementPage
		err  error
	)
	if strings.TrimSpace(symbol) == "" && query != "" {
		page, err = c.SearchAnnouncements(ctx, SearchAnnouncementsOptions{Query: query, PageSize: pageSize})
	} else {
		options := ListAnnouncementsOptions{SearchKey: query, PageSize: pageSize}
		if strings.TrimSpace(symbol) != "" {
			if options.StockCode, err = aShareCode(symbol); err != nil {
				return nil, foundation.SourceMeta{}, err
			}
		}
		page, err = c.ListAnnouncements(ctx, options)
	}
	if err != nil {
		return nil, foundation.SourceMeta{}, err
	}
	meta := foundation.SourceMeta{
		Source:          Source,
		SourceURL:       firstNonEmpty(page.SourceURL, "https://www.cninfo.com.cn/"),
		FetchedAt:       time.Now(),
		LatencyMS:       time.Since(start).Milliseconds(),
		AvailableFields: []string{"title", "published_at", "symbol", "stock_name", "url"},
	}
	items := make([]foundation.MarketResearchItem, 0, min(limit, len(page.Announcements)))
	for _, raw := range page.Announcements {
		items = append(items, announcementItem(raw, meta))
		if len(items) >= limit {
			break
		}
	}
	return items, meta, nil
}

func announcementItem(raw Announcement, meta foundation.SourceMeta) foundation.MarketResearchItem {
	publishedAt := time.Time{}
	if raw.TimeMS > 0 {
		publishedAt = time.UnixMilli(raw.TimeMS).In(shanghai)
	} else if parsed, err := time.ParseInLocation("2006-01-02", raw.Date, shanghai); err == nil {
		publishedAt = parsed
	}
	return foundation.MarketResearchItem{
		Kind:        "announcement",
		ID:          raw.ID,
		Symbol:      raw.SecCode,
		StockName:   raw.SecName,
		Title:       raw.Title,
		Category:    "其他",
		PublishedAt: publishedAt,
		URL:         firstNonEmpty(raw.PDFURL, raw.DetailURL),
		Meta:        meta,
	}
}

// aShareCode turns 600519, 600519.SH or sh600519 into the 6-digit code that
// Cninfo and the Eastmoney data center expect. Hong Kong codes are rejected.
func aShareCode(symbol string) (string, error) {
	normalized, err := foundation.NormalizeSymbol(symbol)
	if err != nil {
		return "", fmt.Errorf("firecrawl alexandria: %w", err)
	}
	if normalized.Market == "HK" {
		return "", fmt.Errorf("firecrawl alexandria: %s is not an A-share symbol", symbol)
	}
	return normalized.RawCode, nil
}

func setString(options map[string]any, key, value string) {
	if value = strings.TrimSpace(value); value != "" {
		options[key] = value
	}
}

func setInt(options map[string]any, key string, value int) {
	if value > 0 {
		options[key] = value
	}
}
