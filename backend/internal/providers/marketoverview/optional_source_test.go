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
	calls int
}

func (s *eastmoneyStub) MarketBillboard(context.Context, string, int) ([]foundation.MarketBillboardItem, foundation.SourceMeta, error) {
	s.calls++
	meta := foundation.SourceMeta{Source: "eastmoney:billboard"}
	return []foundation.MarketBillboardItem{{Symbol: "000030.SZ", Meta: meta}}, meta, nil
}

func (s *eastmoneyStub) MarketBillboardDetail(_ context.Context, symbol string, tradeDate string, reason string) (foundation.MarketBillboardDetail, foundation.SourceMeta, error) {
	s.calls++
	meta := foundation.SourceMeta{Source: "eastmoney:billboard-seats"}
	return foundation.MarketBillboardDetail{Symbol: symbol, TradeDate: tradeDate, Reason: reason, Meta: meta}, meta, nil
}

func (s *eastmoneyStub) MarketAnnouncements(context.Context, string, string, string, int) ([]foundation.MarketResearchItem, foundation.SourceMeta, error) {
	s.calls++
	meta := foundation.SourceMeta{Source: "eastmoney:announcement"}
	return []foundation.MarketResearchItem{{ID: "AN1", Meta: meta}}, meta, nil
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

func TestOptionalSourceOffKeepsEastmoneyUnchanged(t *testing.T) {
	primary := &eastmoneyStub{}
	optional := &optionalStub{enabled: false}
	provider := New(primary, nil, nil, nil, WithOptionalSource(optional))

	items, meta, err := provider.MarketAnnouncements(context.Background(), "", "600519.SH", "all", 10)
	if err != nil || len(items) != 1 || meta.Source != "eastmoney:announcement" || meta.FallbackReason != "" {
		t.Fatalf("announcements = %+v %+v %v", items, meta, err)
	}
	if _, meta, err := provider.MarketBillboard(context.Background(), "", 10); err != nil || meta.Source != "eastmoney:billboard" || meta.FallbackReason != "" {
		t.Fatalf("billboard meta = %+v %v", meta, err)
	}
	if _, meta, err := provider.MarketBillboardDetail(context.Background(), "000030.SZ", "2026-12-11", "x"); err != nil || meta.Source != "eastmoney:billboard-seats" || meta.FallbackReason != "" {
		t.Fatalf("billboard detail meta = %+v %v", meta, err)
	}
	if optional.calls != 0 {
		t.Fatalf("disabled optional source was called %d times", optional.calls)
	}
}

func TestOptionalSourceIsTriedFirstWhenEnabled(t *testing.T) {
	primary := &eastmoneyStub{}
	optional := &optionalStub{enabled: true}
	provider := New(primary, nil, nil, nil, WithOptionalSource(optional))

	if _, meta, err := provider.MarketAnnouncements(context.Background(), "", "600519.SH", "all", 10); err != nil || meta.Source != "firecrawl-alexandria" {
		t.Fatalf("announcements meta = %+v %v", meta, err)
	}
	if _, meta, err := provider.MarketBillboard(context.Background(), "2026-12-11", 10); err != nil || meta.Source != "firecrawl-alexandria" {
		t.Fatalf("billboard meta = %+v %v", meta, err)
	}
	if _, meta, err := provider.MarketBillboardDetail(context.Background(), "000030.SZ", "2026-12-11", "x"); err != nil || meta.Source != "firecrawl-alexandria" {
		t.Fatalf("billboard detail meta = %+v %v", meta, err)
	}
	if primary.calls != 0 {
		t.Fatalf("eastmoney was called %d times although the optional source succeeded", primary.calls)
	}
}

func TestOptionalSourceFailureFallsBackWithReason(t *testing.T) {
	primary := &eastmoneyStub{}
	optional := &optionalStub{enabled: true, err: errors.New("firecrawl alexandria: HTTP 401: Unauthorized")}
	provider := New(primary, nil, nil, nil, WithOptionalSource(optional))

	items, meta, err := provider.MarketAnnouncements(context.Background(), "", "600519.SH", "all", 10)
	if err != nil || meta.Source != "eastmoney:announcement" || !strings.Contains(meta.FallbackReason, "Firecrawl Alexandria") {
		t.Fatalf("announcements meta = %+v %v", meta, err)
	}
	if items[0].Meta.FallbackReason != meta.FallbackReason {
		t.Fatalf("item meta was not updated: %+v", items[0].Meta)
	}
	billboard, meta, err := provider.MarketBillboard(context.Background(), "2026-12-11", 10)
	if err != nil || meta.Source != "eastmoney:billboard" || meta.FallbackReason == "" || billboard[0].Meta.FallbackReason == "" {
		t.Fatalf("billboard = %+v %+v %v", billboard, meta, err)
	}
	detail, meta, err := provider.MarketBillboardDetail(context.Background(), "000030.SZ", "2026-12-11", "x")
	if err != nil || meta.Source != "eastmoney:billboard-seats" || detail.Meta.FallbackReason == "" {
		t.Fatalf("billboard detail = %+v %+v %v", detail, meta, err)
	}
	if primary.calls != 3 || optional.calls != 3 {
		t.Fatalf("calls: eastmoney=%d optional=%d", primary.calls, optional.calls)
	}
}

func TestOptionalSourceSkipsEastmoneyAnnouncementCategories(t *testing.T) {
	primary := &eastmoneyStub{}
	optional := &optionalStub{enabled: true}
	provider := New(primary, nil, nil, nil, WithOptionalSource(optional))

	_, meta, err := provider.MarketAnnouncements(context.Background(), "", "", "财务报告", 10)
	if err != nil || meta.Source != "eastmoney:announcement" || meta.FallbackReason != "" || optional.calls != 0 {
		t.Fatalf("meta = %+v err = %v optional calls = %d", meta, err, optional.calls)
	}
}

type billboardOutage struct{ eastmoneyStub }

func (*billboardOutage) MarketBillboard(context.Context, string, int) ([]foundation.MarketBillboardItem, foundation.SourceMeta, error) {
	return nil, foundation.SourceMeta{}, errors.New("eastmoney billboard: connection reset")
}

func TestOptionalSourceAndEastmoneyBothFailing(t *testing.T) {
	optional := &optionalStub{enabled: true, err: errors.New("timeout")}
	provider := New(&billboardOutage{}, nil, nil, nil, WithOptionalSource(optional))
	if _, _, err := provider.MarketBillboard(context.Background(), "", 10); err == nil || !strings.Contains(err.Error(), "firecrawl alexandria") {
		t.Fatalf("err = %v", err)
	}
}
