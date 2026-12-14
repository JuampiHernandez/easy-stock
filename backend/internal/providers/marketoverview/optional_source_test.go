package marketoverview

import (
	"context"
	"errors"
	"strings"
	"testing"

	"easy-stock/backend/internal/foundation"
)

type eastmoneyStub struct {
	failingPrimary
	err   error
	calls int
}

func (s *eastmoneyStub) MarketBillboard(context.Context, string, int) ([]foundation.MarketBillboardItem, foundation.SourceMeta, error) {
	s.calls++
	if s.err != nil {
		return nil, foundation.SourceMeta{}, s.err
	}
	meta := foundation.SourceMeta{Source: "eastmoney:billboard"}
	return []foundation.MarketBillboardItem{{Symbol: "000030.SZ", Meta: meta}}, meta, nil
}

func (s *eastmoneyStub) MarketBillboardDetail(_ context.Context, symbol string, tradeDate string, reason string) (foundation.MarketBillboardDetail, foundation.SourceMeta, error) {
	s.calls++
	if s.err != nil {
		return foundation.MarketBillboardDetail{}, foundation.SourceMeta{}, s.err
	}
	meta := foundation.SourceMeta{Source: "eastmoney:billboard-seats"}
	return foundation.MarketBillboardDetail{Symbol: symbol, TradeDate: tradeDate, Reason: reason, Meta: meta}, meta, nil
}

func (s *eastmoneyStub) MarketAnnouncements(context.Context, string, string, string, int) ([]foundation.MarketResearchItem, foundation.SourceMeta, error) {
	s.calls++
	if s.err != nil {
		return nil, foundation.SourceMeta{}, s.err
	}
	meta := foundation.SourceMeta{Source: "eastmoney:announcement"}
	return []foundation.MarketResearchItem{{ID: "AN1", Content: "正文", Meta: meta}}, meta, nil
}

func (s *eastmoneyStub) MarketAnnouncementContent(context.Context, string) (string, error) {
	s.calls++
	return "正文", nil
}

type optionalStub struct {
	enabled bool
	err     error
	calls   int
}

func (s *optionalStub) Enabled() bool { return s.enabled }

func (s *optionalStub) MarketBillboard(context.Context, string, int) ([]foundation.MarketBillboardItem, foundation.SourceMeta, error) {
	s.calls++
	if s.err != nil {
		return nil, foundation.SourceMeta{}, s.err
	}
	meta := foundation.SourceMeta{Source: "firecrawl-alexandria"}
	return []foundation.MarketBillboardItem{{Symbol: "000030.SZ", Meta: meta}}, meta, nil
}

func (s *optionalStub) MarketBillboardDetail(_ context.Context, symbol string, tradeDate string, reason string) (foundation.MarketBillboardDetail, foundation.SourceMeta, error) {
	s.calls++
	if s.err != nil {
		return foundation.MarketBillboardDetail{}, foundation.SourceMeta{}, s.err
	}
	meta := foundation.SourceMeta{Source: "firecrawl-alexandria"}
	return foundation.MarketBillboardDetail{Symbol: symbol, TradeDate: tradeDate, Reason: reason, Meta: meta}, meta, nil
}

func (s *optionalStub) MarketAnnouncements(context.Context, string, string, string, int) ([]foundation.MarketResearchItem, foundation.SourceMeta, error) {
	s.calls++
	if s.err != nil {
		return nil, foundation.SourceMeta{}, s.err
	}
	meta := foundation.SourceMeta{Source: "firecrawl-alexandria"}
	return []foundation.MarketResearchItem{{ID: "1225720858", Meta: meta}}, meta, nil
}

var eastmoneyOutage = errors.New("eastmoney: connection reset")

func TestEastmoneyStaysTheDefaultWhenOptionalSourceIsEnabled(t *testing.T) {
	primary := &eastmoneyStub{}
	optional := &optionalStub{enabled: true}
	provider := New(primary, nil, nil, nil, WithOptionalSource(optional))

	items, meta, err := provider.MarketAnnouncements(context.Background(), "", "600519.SH", "all", 10)
	if err != nil || meta.Source != "eastmoney:announcement" || meta.FallbackReason != "" || items[0].Content != "正文" {
		t.Fatalf("announcements = %+v %+v %v", items, meta, err)
	}
	if _, meta, err := provider.MarketBillboard(context.Background(), "", 10); err != nil || meta.Source != "eastmoney:billboard" || meta.FallbackReason != "" {
		t.Fatalf("billboard meta = %+v %v", meta, err)
	}
	if _, meta, err := provider.MarketBillboardDetail(context.Background(), "000030.SZ", "2026-12-11", "x"); err != nil || meta.Source != "eastmoney:billboard-seats" || meta.FallbackReason != "" {
		t.Fatalf("billboard detail meta = %+v %v", meta, err)
	}
	if optional.calls != 0 {
		t.Fatalf("optional source was called %d times although Eastmoney succeeded", optional.calls)
	}
}

func TestOptionalSourceIsTriedWhenEastmoneyFails(t *testing.T) {
	primary := &eastmoneyStub{err: eastmoneyOutage}
	optional := &optionalStub{enabled: true}
	provider := New(primary, nil, nil, nil, WithOptionalSource(optional))

	items, meta, err := provider.MarketAnnouncements(context.Background(), "", "600519.SH", "all", 10)
	if err != nil || meta.Source != "firecrawl-alexandria" || !strings.Contains(meta.FallbackReason, "Firecrawl Alexandria") {
		t.Fatalf("announcements meta = %+v %v", meta, err)
	}
	if items[0].Meta.FallbackReason != meta.FallbackReason {
		t.Fatalf("item meta was not updated: %+v", items[0].Meta)
	}
	billboard, meta, err := provider.MarketBillboard(context.Background(), "2026-12-11", 10)
	if err != nil || meta.Source != "firecrawl-alexandria" || meta.FallbackReason == "" || billboard[0].Meta.FallbackReason == "" {
		t.Fatalf("billboard = %+v %+v %v", billboard, meta, err)
	}
	detail, meta, err := provider.MarketBillboardDetail(context.Background(), "000030.SZ", "2026-12-11", "x")
	if err != nil || meta.Source != "firecrawl-alexandria" || detail.Meta.FallbackReason == "" {
		t.Fatalf("billboard detail = %+v %+v %v", detail, meta, err)
	}
	if primary.calls != 3 || optional.calls != 3 {
		t.Fatalf("calls: eastmoney=%d optional=%d", primary.calls, optional.calls)
	}
}

func TestOptionalSourceOffKeepsEastmoneyErrors(t *testing.T) {
	primary := &eastmoneyStub{err: eastmoneyOutage}
	optional := &optionalStub{enabled: false}
	provider := New(primary, nil, nil, nil, WithOptionalSource(optional))

	if _, _, err := provider.MarketBillboard(context.Background(), "", 10); !errors.Is(err, eastmoneyOutage) {
		t.Fatalf("billboard err = %v", err)
	}
	if _, _, err := provider.MarketAnnouncements(context.Background(), "", "600519", "all", 10); !errors.Is(err, eastmoneyOutage) {
		t.Fatalf("announcements err = %v", err)
	}
	if optional.calls != 0 {
		t.Fatalf("disabled optional source was called %d times", optional.calls)
	}
}

func TestOptionalSourceSkipsEastmoneyAnnouncementCategories(t *testing.T) {
	primary := &eastmoneyStub{err: eastmoneyOutage}
	optional := &optionalStub{enabled: true}
	provider := New(primary, nil, nil, nil, WithOptionalSource(optional))

	if _, _, err := provider.MarketAnnouncements(context.Background(), "", "", "财务报告", 10); !errors.Is(err, eastmoneyOutage) || optional.calls != 0 {
		t.Fatalf("err = %v optional calls = %d", err, optional.calls)
	}
}

func TestOptionalSourceAndEastmoneyBothFailing(t *testing.T) {
	primary := &eastmoneyStub{err: eastmoneyOutage}
	optional := &optionalStub{enabled: true, err: errors.New("firecrawl alexandria: HTTP 401: Unauthorized")}
	provider := New(primary, nil, nil, nil, WithOptionalSource(optional))

	_, _, err := provider.MarketBillboard(context.Background(), "", 10)
	if !errors.Is(err, eastmoneyOutage) || !strings.Contains(err.Error(), "firecrawl alexandria") {
		t.Fatalf("err = %v", err)
	}
}

func TestCninfoAnnouncementIDsDoNotReachEastmoneyContent(t *testing.T) {
	primary := &eastmoneyStub{}
	provider := New(primary, nil, nil, nil, WithOptionalSource(&optionalStub{enabled: true}))

	if _, err := provider.MarketAnnouncementContent(context.Background(), "1225720858"); err == nil || !strings.Contains(err.Error(), "PDF") {
		t.Fatalf("cninfo id err = %v", err)
	}
	if content, err := provider.MarketAnnouncementContent(context.Background(), "AN202612111234567890"); err != nil || content != "正文" {
		t.Fatalf("eastmoney content = %q %v", content, err)
	}
	if primary.calls != 1 {
		t.Fatalf("eastmoney content calls = %d", primary.calls)
	}
}
