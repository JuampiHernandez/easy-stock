package providers_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/providers/firecrawlalexandria"
)

// Firecrawl Alexandria is optional and needs FIRECRAWL_API_KEY; each call
// below uses Firecrawl credits on that account.
func requireFirecrawlAlexandria(t *testing.T) *firecrawlalexandria.Client {
	t.Helper()
	requireLive(t)
	client := firecrawlalexandria.NewClient()
	if !client.Enabled() {
		t.Skip("auth missing: set FIRECRAWL_API_KEY to run Firecrawl Alexandria live tests")
	}
	return client
}

// alexandriaFailure names the cause the data-source rules ask live tests to report.
func alexandriaFailure(t *testing.T, step string, err error) {
	t.Helper()
	var apiErr *firecrawlalexandria.APIError
	switch {
	case errors.Is(err, firecrawlalexandria.ErrMissingAPIKey):
		t.Fatalf("%s: auth missing: %v", step, err)
	case firecrawlalexandria.IsAuthError(err):
		t.Fatalf("%s: auth rejected: %v", step, err)
	case errors.As(err, &apiErr):
		t.Fatalf("%s: HTTP status %d: %v", step, apiErr.StatusCode, err)
	case errors.Is(err, firecrawlalexandria.ErrNoData):
		t.Fatalf("%s: no data: %v", step, err)
	case errors.Is(err, context.DeadlineExceeded):
		t.Fatalf("%s: timeout: %v", step, err)
	case strings.Contains(err.Error(), "parse"):
		t.Fatalf("%s: parse failure: %v", step, err)
	default:
		t.Fatalf("%s: %v", step, err)
	}
}

func TestLiveFirecrawlAlexandriaCninfoFilings(t *testing.T) {
	client := requireFirecrawlAlexandria(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	items, meta, err := client.MarketAnnouncements(ctx, "", "600519.SH", "all", 3)
	if err != nil {
		alexandriaFailure(t, "list_announcements", err)
	}
	if len(items) == 0 || meta.Source != firecrawlalexandria.Source {
		t.Fatalf("list_announcements: no data: %+v / %+v", items, meta)
	}
	if items[0].ID == "" || items[0].Title == "" || !strings.HasPrefix(items[0].URL, "https://static.cninfo.com.cn/") || items[0].PublishedAt.IsZero() {
		t.Fatalf("list_announcements: unexpected record: %+v", items[0])
	}

	if _, _, err := client.MarketAnnouncements(ctx, "年度报告", "", "", 3); err != nil {
		alexandriaFailure(t, "search_announcements", err)
	}

	announcement, err := client.GetAnnouncement(ctx, items[0].ID)
	if err != nil {
		alexandriaFailure(t, "get_announcement", err)
	}
	if announcement.PDFURL == "" || announcement.SecCode != "600519" {
		t.Fatalf("get_announcement: unexpected record: %+v", announcement)
	}

	statement, err := client.GetFinancialStatement(ctx, "600519", "income")
	if err != nil {
		alexandriaFailure(t, "get_financial_statement", err)
	}
	if len(statement.Annual) == 0 || statement.Annual[0].Label == "" {
		t.Fatalf("get_financial_statement: no data: %+v", statement)
	}

	indicators, err := client.GetKeyIndicators(ctx, "600519")
	if err != nil {
		alexandriaFailure(t, "get_key_indicators", err)
	}
	if len(indicators.Annual) == 0 || indicators.Annual[0].EndDate == "" {
		t.Fatalf("get_key_indicators: no data: %+v", indicators)
	}
	t.Logf("cninfo: %s %s (%s); %d statement lines; latest indicators %s", items[0].ID, items[0].Title, items[0].PublishedAt.Format("2006-01-02"), len(statement.Annual), indicators.Annual[0].EndDate)
}

func TestLiveFirecrawlAlexandriaEastmoneyBillboard(t *testing.T) {
	client := requireFirecrawlAlexandria(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	items, meta, err := client.MarketBillboard(ctx, "", 5)
	if err != nil {
		alexandriaFailure(t, "leaderboard_daily", err)
	}
	if len(items) == 0 || meta.Source != firecrawlalexandria.Source || meta.TradeDate == "" {
		t.Fatalf("leaderboard_daily: no data: %+v / %+v", items, meta)
	}
	first := items[0]
	if first.Symbol == "" || first.Reason == "" {
		t.Fatalf("leaderboard_daily: unexpected row: %+v", first)
	}

	detail, _, err := client.MarketBillboardDetail(ctx, first.Symbol, meta.TradeDate, first.Reason)
	if err != nil {
		alexandriaFailure(t, "leaderboard_stock", err)
	}
	if len(detail.BuySeats) == 0 && len(detail.SellSeats) == 0 {
		t.Fatalf("leaderboard_stock: no seats: %+v", detail)
	}

	history, err := client.LeaderboardStockHistory(ctx, first.Symbol, 1, 5)
	if err != nil {
		alexandriaFailure(t, "leaderboard_stock_history", err)
	}
	if len(history.Dates) == 0 {
		t.Fatalf("leaderboard_stock_history: no data: %+v", history)
	}
	t.Logf("billboard %s: %d rows, %s %s, %d buy / %d sell seats, %d listed days", meta.TradeDate, len(items), first.Symbol, first.Name, len(detail.BuySeats), len(detail.SellSeats), history.Total)
}
