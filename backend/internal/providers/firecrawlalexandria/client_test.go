package firecrawlalexandria

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type recordedRequest struct {
	Method        string
	Path          string
	Authorization string
	Body          struct {
		Alexandria struct {
			Provider   string         `json:"provider"`
			Capability string         `json:"capability"`
			Options    map[string]any `json:"options"`
		} `json:"alexandria"`
		Origin string `json:"origin"`
	}
}

func alexandriaResponse(provider, capability, data string) string {
	return `{"success":true,"data":{"alexandria":[{"provider":"` + provider + `","capability":"` + capability + `","creditsCost":5,"upstreamStatus":200,"data":` + data + `}],"creditsCost":5}}`
}

func newTestClient(t *testing.T, status int, response string) (*Client, *[]recordedRequest) {
	t.Helper()
	t.Setenv(APIKeyEnv, "")
	var requests []recordedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var recorded recordedRequest
		recorded.Method = r.Method
		recorded.Path = r.URL.Path
		recorded.Authorization = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &recorded.Body); err != nil {
			t.Errorf("request body is not JSON: %v", err)
		}
		requests = append(requests, recorded)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)
	client := NewClient(WithBaseURL(server.URL), WithAPIKey(func() string { return "fc-test" }))
	return client, &requests
}

const announcementsFixture = `{"announcements":[{"adjunct_url":"finalpage/2026-12-12/1225720858.PDF","announcement_date":"2026-12-12","announcement_id":"1225720858","announcement_time_ms":1797004800000,"announcement_type":"01010503||010113||011301","detail_url":"https://www.cninfo.com.cn/new/disclosure/detail?stockCode=600519&announcementId=1225720858&orgId=gssh0600519&announcementTime=2026-12-12","file_size_kb":105,"file_type":"PDF","important":null,"org_id":"gssh0600519","page_column":"SHZB","pdf_url":"https://static.cninfo.com.cn/finalpage/2026-12-12/1225720858.PDF","sec_code":"600519","sec_name":"贵州茅台","title":"贵州茅台2026年中期权益分派实施公告"}],"count":1,"has_more":true,"next_page":2,"page":1,"page_size":3,"source_url":"https://www.cninfo.com.cn/new/hisAnnouncement/query"}`

func TestMarketAnnouncementsBuildsListRequestAndMapsFilings(t *testing.T) {
	client, requests := newTestClient(t, http.StatusOK, alexandriaResponse(ProviderCninfo, CapabilityListAnnouncements, announcementsFixture))

	items, meta, err := client.MarketAnnouncements(context.Background(), "权益分派", "600519.SH", "all", 80)
	if err != nil {
		t.Fatalf("MarketAnnouncements: %v", err)
	}
	if len(*requests) != 1 {
		t.Fatalf("requests = %d", len(*requests))
	}
	got := (*requests)[0]
	if got.Method != http.MethodPost || got.Path != "/v2/scrape" || got.Authorization != "Bearer fc-test" {
		t.Fatalf("request = %s %s auth=%q", got.Method, got.Path, got.Authorization)
	}
	if got.Body.Origin != "easy-stock" || got.Body.Alexandria.Provider != "cninfo-com-cn" || got.Body.Alexandria.Capability != "company-filings/list_announcements" {
		t.Fatalf("body = %+v", got.Body)
	}
	options := got.Body.Alexandria.Options
	if options["stock_code"] != "600519" || options["search_key"] != "权益分派" || options["page_size"] != float64(50) {
		t.Fatalf("options = %+v", options)
	}

	if meta.Source != "firecrawl-alexandria" || meta.SourceURL != "https://www.cninfo.com.cn/new/hisAnnouncement/query" {
		t.Fatalf("meta = %+v", meta)
	}
	if len(items) != 1 {
		t.Fatalf("items = %+v", items)
	}
	item := items[0]
	if item.Kind != "announcement" || item.ID != "1225720858" || item.Symbol != "600519" || item.StockName != "贵州茅台" || item.Title != "贵州茅台2026年中期权益分派实施公告" {
		t.Fatalf("item = %+v", item)
	}
	if item.URL != "https://static.cninfo.com.cn/finalpage/2026-12-12/1225720858.PDF" {
		t.Fatalf("url = %q", item.URL)
	}
	if item.PublishedAt.In(shanghai).Format("2006-01-02") != "2026-12-12" || item.Meta.Source != "firecrawl-alexandria" {
		t.Fatalf("published_at = %s meta = %+v", item.PublishedAt, item.Meta)
	}
}

func TestMarketAnnouncementsWithoutSymbolUsesFullTextSearch(t *testing.T) {
	client, requests := newTestClient(t, http.StatusOK, alexandriaResponse(ProviderCninfo, CapabilitySearchAnnouncements, announcementsFixture))

	if _, _, err := client.MarketAnnouncements(context.Background(), "年度报告", "", "", 6); err != nil {
		t.Fatalf("MarketAnnouncements: %v", err)
	}
	body := (*requests)[0].Body.Alexandria
	if body.Capability != "company-filings/search_announcements" || body.Options["query"] != "年度报告" || body.Options["page_size"] != float64(6) {
		t.Fatalf("body = %+v", body)
	}
}

func TestMarketAnnouncementsRejectsEastmoneyCategories(t *testing.T) {
	client, requests := newTestClient(t, http.StatusOK, "{}")
	if _, _, err := client.MarketAnnouncements(context.Background(), "", "600519", "财务报告", 10); err == nil {
		t.Fatal("expected an unsupported category error")
	}
	if len(*requests) != 0 {
		t.Fatalf("unexpected request: %+v", *requests)
	}
}

const leaderboardDailyFixture = `{"date":"2026-12-11","date_to":"2026-12-11","page":1,"page_size":5,"pages":16,"total":78,"rows":[
{"billboard_buy_amount":89503899.21,"billboard_deal_amount":143035206.97,"billboard_net_amount":35972591.45,"billboard_sell_amount":53531307.76,"change_pct":9.973,"close_price":4.08,"code":"000030","explanation":"连续三个交易日内，涨幅偏离值累计达到20%的证券","name":"富奥股份","secucode":"000030.SZ","source_url":"https://data.eastmoney.com/stock/lhb/000030.html","summary":"主力做T，成功率32.73%","trade_date":"2026-12-11","turnover_rate_pct":2.6687},
{"billboard_buy_amount":30159358.74,"billboard_net_amount":-21013686.02,"billboard_sell_amount":51173044.76,"change_pct":-1.2531,"close_price":3.94,"code":"000428","explanation":"日振幅值达到15%的前5只证券","name":"华天酒店","secucode":"000428.SZ","summary":"3家机构卖出，成功率31.96%","trade_date":"2026-12-11","turnover_rate_pct":10.6004},
{"billboard_buy_amount":30159358.74,"billboard_net_amount":-21013686.02,"billboard_sell_amount":51173044.76,"change_pct":-1.2531,"close_price":3.94,"code":"000428","explanation":"日振幅值达到15%的前5只证券","name":"华天酒店","secucode":"000428.SZ","summary":"3家机构卖出，成功率31.96%","trade_date":"2026-12-11","turnover_rate_pct":10.6004}]}`

func TestMarketBillboardBuildsDailyRequestAndMapsRows(t *testing.T) {
	client, requests := newTestClient(t, http.StatusOK, alexandriaResponse(ProviderEastmoney, CapabilityLeaderboardDaily, leaderboardDailyFixture))

	items, meta, err := client.MarketBillboard(context.Background(), "2026-12-11", 100)
	if err != nil {
		t.Fatalf("MarketBillboard: %v", err)
	}
	body := (*requests)[0].Body.Alexandria
	if body.Provider != "data-eastmoney-com" || body.Capability != "equities/leaderboard_daily" {
		t.Fatalf("body = %+v", body)
	}
	if body.Options["date"] != "2026-12-11" || body.Options["sort_by"] != "BILLBOARD_NET_AMT" || body.Options["order"] != "desc" || body.Options["page_size"] != float64(100) {
		t.Fatalf("options = %+v", body.Options)
	}
	if meta.Source != "firecrawl-alexandria" || meta.TradeDate != "2026-12-11" {
		t.Fatalf("meta = %+v", meta)
	}
	if len(items) != 2 {
		t.Fatalf("duplicate rows were not merged: %+v", items)
	}
	first, second := items[0], items[1]
	if first.Symbol != "000030.SZ" || first.Name != "富奥股份" || first.ClosePrice != 4.08 || first.ChangePercent != 9.973 || first.TurnoverRate != 2.6687 {
		t.Fatalf("first = %+v", first)
	}
	if first.BuyAmount != 89503899.21 || first.SellAmount != 53531307.76 || first.NetAmount != 35972591.45 || first.Reason == "" || first.Summary != "主力做T，成功率32.73%" {
		t.Fatalf("first amounts = %+v", first)
	}
	if second.InstitutionBuyers != 3 || second.Meta.Source != "firecrawl-alexandria" {
		t.Fatalf("second = %+v", second)
	}
}

func TestMarketBillboardWithoutDateWalksBackToLatestList(t *testing.T) {
	t.Setenv(APIKeyEnv, "")
	var dates []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body scrapeRequest
		_ = json.NewDecoder(r.Body).Decode(&body)
		dates = append(dates, body.Alexandria.Options["date"].(string))
		if len(dates) == 1 {
			_, _ = w.Write([]byte(alexandriaResponse(ProviderEastmoney, CapabilityLeaderboardDaily, `{"date":"x","rows":[]}`)))
			return
		}
		_, _ = w.Write([]byte(alexandriaResponse(ProviderEastmoney, CapabilityLeaderboardDaily, leaderboardDailyFixture)))
	}))
	defer server.Close()
	client := NewClient(WithBaseURL(server.URL), WithAPIKey(func() string { return "fc-test" }))

	items, meta, err := client.MarketBillboard(context.Background(), "", 10)
	if err != nil || len(items) == 0 {
		t.Fatalf("items = %+v err = %v", items, err)
	}
	if len(dates) != 2 || dates[0] == dates[1] || meta.TradeDate != dates[1] {
		t.Fatalf("dates = %v meta = %+v", dates, meta)
	}
	for _, date := range dates {
		day, _ := time.Parse("2006-01-02", date)
		if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
			t.Fatalf("requested a weekend: %v", dates)
		}
	}
}

const leaderboardStockFixture = `{"code":"000030","name":"富奥股份","secucode":"000030.SZ","trade_date":"2026-12-11","source_url":"https://data.eastmoney.com/stock/lhb/000030.html","reasons":[
{"explanation":"连续三个交易日内，涨幅偏离值累计达到20%的证券","close_price":4.08,"change_pct":9.973,
 "buyers":[{"dept_code":"10485107","dept_name":"国新证券股份有限公司北京分公司","buy":17337545.54,"buy_ratio":0.069084798158,"sell":0,"sell_ratio":0,"net":17337545.54},
           {"dept_code":"1","dept_name":"机构专用","buy":14269720,"buy_ratio":0.056860454884,"sell":15699432,"sell_ratio":0.062557418431,"net":-1429712}],
 "sellers":[{"dept_code":"10026970","dept_name":"广发证券股份有限公司武汉京汉大道证券营业部","buy":1695000,"buy_ratio":0.006754054812,"sell":12751600,"sell_ratio":0.050811212588,"net":-11056600}]}]}`

func TestMarketBillboardDetailMapsSeatsForTheRequestedReason(t *testing.T) {
	client, requests := newTestClient(t, http.StatusOK, alexandriaResponse(ProviderEastmoney, CapabilityLeaderboardStock, leaderboardStockFixture))

	detail, meta, err := client.MarketBillboardDetail(context.Background(), "000030", "2026-12-11", "连续三个交易日内，涨幅偏离值累计达到20%的证券")
	if err != nil {
		t.Fatalf("MarketBillboardDetail: %v", err)
	}
	body := (*requests)[0].Body.Alexandria
	if body.Capability != "equities/leaderboard_stock" || body.Options["code"] != "000030" || body.Options["date"] != "2026-12-11" {
		t.Fatalf("body = %+v", body)
	}
	if detail.Symbol != "000030.SZ" || meta.Source != "firecrawl-alexandria" || meta.SourceURL != "https://data.eastmoney.com/stock/lhb/000030.html" {
		t.Fatalf("detail = %+v meta = %+v", detail, meta)
	}
	if len(detail.BuySeats) != 2 || len(detail.SellSeats) != 1 {
		t.Fatalf("seats = %+v / %+v", detail.BuySeats, detail.SellSeats)
	}
	buy := detail.BuySeats[0]
	if buy.Direction != "buy" || buy.Rank != 1 || buy.Name != "国新证券股份有限公司北京分公司" || buy.BuyAmount != 17337545.54 || buy.NetAmount != 17337545.54 {
		t.Fatalf("buy seat = %+v", buy)
	}
	if buy.BuyRatio < 6.90 || buy.BuyRatio > 6.91 {
		t.Fatalf("buy ratio should be a percentage, got %v", buy.BuyRatio)
	}
	if !detail.BuySeats[1].Institution || detail.BuySeats[1].Rank != 2 || detail.BuySeats[1].NetAmount != -1429712 {
		t.Fatalf("institution seat = %+v", detail.BuySeats[1])
	}
	if sell := detail.SellSeats[0]; sell.Direction != "sell" || sell.SellAmount != 12751600 || sell.SellRatio < 5.08 || sell.SellRatio > 5.09 {
		t.Fatalf("sell seat = %+v", sell)
	}

	if _, _, err := client.MarketBillboardDetail(context.Background(), "000030", "2026-12-11", "其他原因"); !errors.Is(err, ErrNoData) {
		t.Fatalf("unknown reason err = %v", err)
	}
}

func TestCapabilityMethodsBuildRequests(t *testing.T) {
	cases := []struct {
		name       string
		provider   string
		capability string
		data       string
		run        func(*Client) error
		options    map[string]any
	}{
		{"get_announcement", ProviderCninfo, CapabilityGetAnnouncement, `{"announcement_id":"1225720858","pdf_url":"https://static.cninfo.com.cn/x.PDF"}`,
			func(c *Client) error {
				a, err := c.GetAnnouncement(context.Background(), "1225720858")
				if err == nil && a.PDFURL != "https://static.cninfo.com.cn/x.PDF" {
					return errors.New("pdf_url not decoded")
				}
				return err
			}, map[string]any{"announcement_id": "1225720858"}},
		{"get_financial_statement", ProviderCninfo, CapabilityGetFinancialStatement, `{"stock_code":"600519","statement":"income","annual":[{"label":"营业总收入","values":[{"period":"2025","value":17205417.19}]}]}`,
			func(c *Client) error {
				s, err := c.GetFinancialStatement(context.Background(), "600519.SH", "income")
				if err == nil && (len(s.Annual) != 1 || *s.Annual[0].Values[0].Value != 17205417.19) {
					return errors.New("statement not decoded")
				}
				return err
			}, map[string]any{"stock_code": "600519", "statement": "income"}},
		{"get_key_indicators", ProviderCninfo, CapabilityGetKeyIndicators, `{"stock_code":"600519","annual":[{"end_date":"2025-12-31","eps":65.66,"roe_weighted_pct":32.53}]}`,
			func(c *Client) error {
				k, err := c.GetKeyIndicators(context.Background(), "sh600519")
				if err == nil && (len(k.Annual) != 1 || *k.Annual[0].EPS != 65.66) {
					return errors.New("indicators not decoded")
				}
				return err
			}, map[string]any{"stock_code": "600519"}},
		{"search_announcements", ProviderCninfo, CapabilitySearchAnnouncements, announcementsFixture,
			func(c *Client) error {
				_, err := c.SearchAnnouncements(context.Background(), SearchAnnouncementsOptions{Query: "回购", InBody: true, DateFrom: "2026-12-01"})
				return err
			}, map[string]any{"query": "回购", "in_body": true, "date_from": "2026-12-01"}},
		{"leaderboard_stock_history", ProviderEastmoney, CapabilityLeaderboardStockHistory, `{"code":"000030","dates":["2026-12-11","2020-07-14"],"total":50,"stats":{"appearances_1m":1}}`,
			func(c *Client) error {
				h, err := c.LeaderboardStockHistory(context.Background(), "000030.SZ", 1, 5)
				if err == nil && (len(h.Dates) != 2 || h.Stats == nil || h.Stats.Appearances1M != 1) {
					return errors.New("history not decoded")
				}
				return err
			}, map[string]any{"code": "000030", "page": float64(1), "page_size": float64(5)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, requests := newTestClient(t, http.StatusOK, alexandriaResponse(tc.provider, tc.capability, tc.data))
			if err := tc.run(client); err != nil {
				t.Fatalf("call: %v", err)
			}
			body := (*requests)[0].Body.Alexandria
			if body.Provider != tc.provider || body.Capability != tc.capability {
				t.Fatalf("body = %+v", body)
			}
			if len(body.Options) != len(tc.options) {
				t.Fatalf("options = %+v want %+v", body.Options, tc.options)
			}
			for key, want := range tc.options {
				if body.Options[key] != want {
					t.Fatalf("options[%s] = %v want %v", key, body.Options[key], want)
				}
			}
		})
	}
}

func TestMissingKeyDisablesProviderWithoutRequests(t *testing.T) {
	t.Setenv(APIKeyEnv, "")
	requested := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requested = true }))
	defer server.Close()
	client := NewClient(WithBaseURL(server.URL), WithAPIKey(func() string { return "  " }))

	if client.Enabled() {
		t.Fatal("client without a key reports enabled")
	}
	if _, _, err := client.MarketAnnouncements(context.Background(), "", "600519", "", 5); !errors.Is(err, ErrMissingAPIKey) {
		t.Fatalf("announcements err = %v", err)
	}
	if _, _, err := client.MarketBillboard(context.Background(), "2026-12-11", 5); !errors.Is(err, ErrMissingAPIKey) {
		t.Fatalf("billboard err = %v", err)
	}
	if _, err := client.GetKeyIndicators(context.Background(), "600519"); !errors.Is(err, ErrMissingAPIKey) {
		t.Fatalf("indicators err = %v", err)
	}
	if requested {
		t.Fatal("a request was sent without an API key")
	}
}

func TestAPIKeyFromSettingsWinsOverEnvironment(t *testing.T) {
	t.Setenv(APIKeyEnv, "fc-from-env")
	var auth []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = append(auth, r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(alexandriaResponse(ProviderCninfo, CapabilityGetKeyIndicators, `{"stock_code":"600519"}`)))
	}))
	defer server.Close()

	saved := "fc-from-settings"
	client := NewClient(WithBaseURL(server.URL), WithAPIKey(func() string { return saved }))
	if _, err := client.GetKeyIndicators(context.Background(), "600519"); err != nil {
		t.Fatal(err)
	}
	saved = ""
	if _, err := client.GetKeyIndicators(context.Background(), "600519"); err != nil {
		t.Fatal(err)
	}
	if len(auth) != 2 || auth[0] != "Bearer fc-from-settings" || auth[1] != "Bearer fc-from-env" {
		t.Fatalf("authorization headers = %v", auth)
	}
}

func TestAuthErrorIsReported(t *testing.T) {
	client, _ := newTestClient(t, http.StatusUnauthorized, `{"success":false,"error":"Unauthorized: Invalid token"}`)

	_, _, err := client.MarketBillboard(context.Background(), "2026-12-11", 10)
	if !IsAuthError(err) {
		t.Fatalf("err = %v, want an auth error", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized || !strings.Contains(apiErr.Message, "Invalid token") {
		t.Fatalf("api error = %+v", apiErr)
	}
	if strings.Contains(err.Error(), "fc-test") {
		t.Fatal("error message leaks the API key")
	}
}

func TestCallErrorsAreClassified(t *testing.T) {
	t.Run("not found", func(t *testing.T) {
		client, _ := newTestClient(t, http.StatusOK, `{"success":true,"data":{"alexandria":[{"provider":"data-eastmoney-com","capability":"equities/leaderboard_stock","error":{"code":"not_found","message":"600519 was not on the leaderboard on 2026-12-11","status":404}}],"creditsCost":0}}`)
		if _, err := client.LeaderboardStock(context.Background(), "600519", "2026-12-11"); !errors.Is(err, ErrNoData) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("terms required", func(t *testing.T) {
		client, _ := newTestClient(t, http.StatusOK, `{"success":true,"data":{"alexandria":[{"error":{"code":"THIRD_PARTY_DATA_TERMS_REQUIRED","message":"accept the provider terms","status":403}}],"creditsCost":0}}`)
		_, err := client.GetKeyIndicators(context.Background(), "600519")
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Code != "THIRD_PARTY_DATA_TERMS_REQUIRED" || !IsAuthError(err) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("parse failure", func(t *testing.T) {
		client, _ := newTestClient(t, http.StatusOK, `<html>gateway</html>`)
		if _, err := client.GetKeyIndicators(context.Background(), "600519"); err == nil || !strings.Contains(err.Error(), "parse") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("server error", func(t *testing.T) {
		client, _ := newTestClient(t, http.StatusBadGateway, `{"success":false,"error":"upstream failed"}`)
		var apiErr *APIError
		if _, err := client.GetKeyIndicators(context.Background(), "600519"); !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadGateway {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("invalid symbol", func(t *testing.T) {
		client, requests := newTestClient(t, http.StatusOK, "{}")
		if _, err := client.LeaderboardStock(context.Background(), "00700.HK", "2026-12-11"); err == nil {
			t.Fatal("expected an error for a Hong Kong code")
		}
		if len(*requests) != 0 {
			t.Fatal("invalid input reached the API")
		}
	})
}
