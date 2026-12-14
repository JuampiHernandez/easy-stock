package firecrawlalexandria

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"easy-stock/backend/internal/foundation"
)

// LeaderboardRow is one security on the daily 龙虎榜 list.
type LeaderboardRow struct {
	TradeDate       string   `json:"trade_date"`
	Code            string   `json:"code"`
	SecuCode        string   `json:"secucode"`
	Name            string   `json:"name"`
	ClosePrice      float64  `json:"close_price"`
	ChangePct       float64  `json:"change_pct"`
	TurnoverRatePct float64  `json:"turnover_rate_pct"`
	Explanation     string   `json:"explanation"`
	Summary         string   `json:"summary"`
	BuyAmount       float64  `json:"billboard_buy_amount"`
	SellAmount      float64  `json:"billboard_sell_amount"`
	NetAmount       float64  `json:"billboard_net_amount"`
	DealAmount      float64  `json:"billboard_deal_amount"`
	FloatMarketCap  float64  `json:"float_market_cap"`
	ReturnD1Pct     *float64 `json:"return_d1_pct"`
	SourceURL       string   `json:"source_url"`
}

type LeaderboardDaily struct {
	Date   string           `json:"date"`
	DateTo string           `json:"date_to"`
	Page   int              `json:"page"`
	Pages  int              `json:"pages"`
	Total  int              `json:"total"`
	Rows   []LeaderboardRow `json:"rows"`
}

// LeaderboardDailyOptions mirrors the leaderboard_daily inputs.
type LeaderboardDailyOptions struct {
	Date     string
	DateTo   string
	SortBy   string
	Order    string
	Page     int
	PageSize int
}

type LeaderboardSeat struct {
	DeptCode  string  `json:"dept_code"`
	DeptName  string  `json:"dept_name"`
	Buy       float64 `json:"buy"`
	BuyRatio  float64 `json:"buy_ratio"`
	Sell      float64 `json:"sell"`
	SellRatio float64 `json:"sell_ratio"`
	Net       float64 `json:"net"`
}

type LeaderboardReason struct {
	Explanation string            `json:"explanation"`
	ClosePrice  float64           `json:"close_price"`
	ChangePct   float64           `json:"change_pct"`
	Buyers      []LeaderboardSeat `json:"buyers"`
	Sellers     []LeaderboardSeat `json:"sellers"`
}

type LeaderboardStock struct {
	Code      string              `json:"code"`
	SecuCode  string              `json:"secucode"`
	Name      string              `json:"name"`
	TradeDate string              `json:"trade_date"`
	Reasons   []LeaderboardReason `json:"reasons"`
	SourceURL string              `json:"source_url"`
}

type LeaderboardStockHistory struct {
	Code     string   `json:"code"`
	SecuCode string   `json:"secucode"`
	Name     string   `json:"name"`
	Dates    []string `json:"dates"`
	Page     int      `json:"page"`
	Pages    int      `json:"pages"`
	Total    int      `json:"total"`
	Stats    *struct {
		Appearances1M  int      `json:"appearances_1m"`
		Appearances3M  int      `json:"appearances_3m"`
		Appearances6M  int      `json:"appearances_6m"`
		AvgChange1MPct *float64 `json:"avg_change_1m_pct"`
		AvgChange3MPct *float64 `json:"avg_change_3m_pct"`
		AvgChange6MPct *float64 `json:"avg_change_6m_pct"`
	} `json:"stats"`
	SourceURL string `json:"source_url"`
}

func (c *Client) LeaderboardDaily(ctx context.Context, opts LeaderboardDailyOptions) (LeaderboardDaily, error) {
	if _, err := time.Parse("2006-01-02", opts.Date); err != nil {
		return LeaderboardDaily{}, fmt.Errorf("firecrawl alexandria: invalid trade date %q", opts.Date)
	}
	options := map[string]any{"date": opts.Date}
	setString(options, "date_to", opts.DateTo)
	setString(options, "sort_by", opts.SortBy)
	setString(options, "order", opts.Order)
	setInt(options, "page", opts.Page)
	setInt(options, "page_size", opts.PageSize)
	var result LeaderboardDaily
	_, err := c.Call(ctx, ProviderEastmoney, CapabilityLeaderboardDaily, options, &result)
	return result, err
}

func (c *Client) LeaderboardStock(ctx context.Context, symbol string, tradeDate string) (LeaderboardStock, error) {
	code, err := aShareCode(symbol)
	if err != nil {
		return LeaderboardStock{}, err
	}
	if _, err := time.Parse("2006-01-02", tradeDate); err != nil {
		return LeaderboardStock{}, fmt.Errorf("firecrawl alexandria: invalid trade date %q", tradeDate)
	}
	var result LeaderboardStock
	_, err = c.Call(ctx, ProviderEastmoney, CapabilityLeaderboardStock, map[string]any{"code": code, "date": tradeDate}, &result)
	return result, err
}

func (c *Client) LeaderboardStockHistory(ctx context.Context, symbol string, page int, pageSize int) (LeaderboardStockHistory, error) {
	code, err := aShareCode(symbol)
	if err != nil {
		return LeaderboardStockHistory{}, err
	}
	options := map[string]any{"code": code}
	setInt(options, "page", page)
	setInt(options, "page_size", pageSize)
	var result LeaderboardStockHistory
	_, err = c.Call(ctx, ProviderEastmoney, CapabilityLeaderboardStockHistory, options, &result)
	return result, err
}

// MarketBillboard matches the billboard provider contract. Without a trade
// date it walks back from today (Asia/Shanghai) to the latest published list,
// like the Eastmoney client does.
func (c *Client) MarketBillboard(ctx context.Context, tradeDate string, limit int) ([]foundation.MarketBillboardItem, foundation.SourceMeta, error) {
	if !c.Enabled() {
		return nil, foundation.SourceMeta{}, ErrMissingAPIKey
	}
	if limit <= 0 {
		limit = 50
	}
	explicit := strings.TrimSpace(tradeDate) != ""
	date := time.Now().In(shanghai)
	if explicit {
		parsed, err := time.ParseInLocation("2006-01-02", tradeDate, shanghai)
		if err != nil {
			return nil, foundation.SourceMeta{}, fmt.Errorf("invalid trade_date")
		}
		date = parsed
	}
	for attempt := 0; attempt < 8; attempt++ {
		if date.Weekday() == time.Saturday || date.Weekday() == time.Sunday {
			date = date.AddDate(0, 0, -1)
			continue
		}
		day := date.Format("2006-01-02")
		start := time.Now()
		result, err := c.LeaderboardDaily(ctx, LeaderboardDailyOptions{Date: day, SortBy: "BILLBOARD_NET_AMT", Order: "desc", PageSize: min(limit, 500)})
		if err != nil {
			return nil, foundation.SourceMeta{}, err
		}
		meta := foundation.SourceMeta{Source: Source, SourceURL: "https://data.eastmoney.com/stock/tradedetail.html", FetchedAt: time.Now(), LatencyMS: time.Since(start).Milliseconds(), TradeDate: day}
		items := billboardItems(result.Rows, day, limit, meta)
		if len(items) > 0 || explicit {
			return items, meta, nil
		}
		date = date.AddDate(0, 0, -1)
	}
	return nil, foundation.SourceMeta{}, fmt.Errorf("%w: no 龙虎榜 list in the last 8 days", ErrNoData)
}

func billboardItems(rows []LeaderboardRow, tradeDate string, limit int, meta foundation.SourceMeta) []foundation.MarketBillboardItem {
	items := make([]foundation.MarketBillboardItem, 0, min(limit, len(rows)))
	seen := map[string]bool{}
	for _, row := range rows {
		symbol := firstNonEmpty(row.SecuCode, row.Code)
		key := symbol + "|" + row.Explanation
		if symbol == "" || seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, foundation.MarketBillboardItem{
			TradeDate: firstNonEmpty(row.TradeDate, tradeDate), Symbol: symbol, Name: row.Name,
			ClosePrice: row.ClosePrice, ChangePercent: row.ChangePct, TurnoverRate: row.TurnoverRatePct,
			Reason: row.Explanation, Summary: row.Summary,
			BuyAmount: row.BuyAmount, SellAmount: row.SellAmount, NetAmount: row.NetAmount,
			InstitutionBuyers: institutionCount(row.Summary), Meta: meta,
		})
		if len(items) >= limit {
			break
		}
	}
	return items
}

// MarketBillboardDetail returns the top-5 buying and selling seats for one
// listing reason. Ratios are converted from fractions to percent, the unit
// the Eastmoney seat endpoint uses.
func (c *Client) MarketBillboardDetail(ctx context.Context, symbol string, tradeDate string, reason string) (foundation.MarketBillboardDetail, foundation.SourceMeta, error) {
	if !c.Enabled() {
		return foundation.MarketBillboardDetail{}, foundation.SourceMeta{}, ErrMissingAPIKey
	}
	normalized, err := foundation.NormalizeSymbol(symbol)
	if err != nil {
		return foundation.MarketBillboardDetail{}, foundation.SourceMeta{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return foundation.MarketBillboardDetail{}, foundation.SourceMeta{}, fmt.Errorf("reason is required")
	}
	start := time.Now()
	result, err := c.LeaderboardStock(ctx, normalized.Canonical, tradeDate)
	if err != nil {
		return foundation.MarketBillboardDetail{}, foundation.SourceMeta{}, err
	}
	var matched *LeaderboardReason
	for index := range result.Reasons {
		if strings.TrimSpace(result.Reasons[index].Explanation) == reason {
			matched = &result.Reasons[index]
			break
		}
	}
	if matched == nil {
		return foundation.MarketBillboardDetail{}, foundation.SourceMeta{}, fmt.Errorf("%w: reason %q not listed for %s on %s", ErrNoData, reason, normalized.Canonical, tradeDate)
	}
	meta := foundation.SourceMeta{Source: Source, SourceURL: firstNonEmpty(result.SourceURL, "https://data.eastmoney.com/stock/lhb/"+normalized.RawCode+".html"), FetchedAt: time.Now(), LatencyMS: time.Since(start).Milliseconds(), TradeDate: tradeDate}
	detail := foundation.MarketBillboardDetail{
		TradeDate: tradeDate,
		Symbol:    normalized.Canonical,
		Reason:    reason,
		BuySeats:  billboardSeats(matched.Buyers, "buy"),
		SellSeats: billboardSeats(matched.Sellers, "sell"),
		Meta:      meta,
	}
	return detail, meta, nil
}

func billboardSeats(seats []LeaderboardSeat, direction string) []foundation.MarketBillboardSeat {
	result := make([]foundation.MarketBillboardSeat, 0, min(len(seats), 5))
	for index, seat := range seats {
		if index >= 5 {
			break
		}
		result = append(result, foundation.MarketBillboardSeat{
			Direction:   direction,
			Rank:        index + 1,
			Name:        seat.DeptName,
			BuyAmount:   seat.Buy,
			BuyRatio:    seat.BuyRatio * 100,
			SellAmount:  seat.Sell,
			SellRatio:   seat.SellRatio * 100,
			NetAmount:   seat.Buy - seat.Sell,
			Institution: strings.Contains(seat.DeptName, "机构专用"),
		})
	}
	return result
}

// institutionCount reads "3家机构卖出" style summaries, as the Eastmoney client does.
func institutionCount(summary string) int {
	index := strings.Index(summary, "家机构")
	if index <= 0 {
		return 0
	}
	start := index
	for start > 0 && summary[start-1] >= '0' && summary[start-1] <= '9' {
		start--
	}
	count, _ := strconv.Atoi(summary[start:index])
	return count
}
