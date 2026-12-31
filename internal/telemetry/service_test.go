package telemetry

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/adapter"
	"github.com/tony-wang1990/LinkLab/internal/config"
	"github.com/tony-wang1990/LinkLab/internal/failover"
	"github.com/tony-wang1990/LinkLab/internal/model"
	"github.com/tony-wang1990/LinkLab/internal/store"
)

type mockProtoAdapter struct {
	name       string
	active     string
	switchErr  error
	switchHits int
	readback   string
}

func (m *mockProtoAdapter) Name() string { return m.name }
func (m *mockProtoAdapter) Status(context.Context) (adapter.ProtocolStatus, error) {
	return adapter.ProtocolStatus{Adapter: m.name, Reachable: true, Active: m.active, Source: "mock"}, nil
}
func (m *mockProtoAdapter) ProbeNodes(context.Context) ([]adapter.ProtocolNodeProbe, error) {
	return nil, nil
}
func (m *mockProtoAdapter) SwitchExit(_ context.Context, targetName string) (string, string, error) {
	m.switchHits++
	if m.switchErr != nil {
		return "", "failed", m.switchErr
	}
	rb := m.readback
	if rb == "" {
		rb = targetName
	}
	m.active = rb
	return rb, "mock verified switch", nil
}
func (m *mockProtoAdapter) ActiveFlows(context.Context) ([]map[string]any, error) { return nil, nil }
func (m *mockProtoAdapter) ParseConfig(string) ([]adapter.ParsedNodeConfig, error) {
	return nil, nil
}

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestIsInQuietWindow(t *testing.T) {
	wedNoon := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)     // Wednesday
	wedLate := time.Date(2026, 12, 30, 23, 30, 0, 0, time.UTC)    // Wednesday night
	thuEarly := time.Date(2026, 12, 31, 6, 15, 0, 0, time.UTC)    // Thursday early AM
	thuMorning := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)   // Thursday morning
	satLate := time.Date(2026, 12, 26, 23, 30, 0, 0, time.UTC)    // Saturday night
	sunEarly := time.Date(2026, 12, 27, 6, 0, 0, 0, time.UTC)     // Sunday morning
	monEarly := time.Date(2026, 12, 28, 6, 0, 0, 0, time.UTC)     // Monday morning (prev day Sunday)

	sameDay := `{"enabled":true,"start":"09:00","end":"17:00","days":"weekdays"}`
	if act, en := IsInQuietWindow(sameDay, wedNoon); !en || !act {
		t.Fatalf("expected wedNoon active in same-day weekdays window, got act=%v en=%v", act, en)
	}
	if act, en := IsInQuietWindow(sameDay, satLate); !en || act {
		t.Fatalf("expected satLate inactive in weekdays window, got act=%v en=%v", act, en)
	}

	overnight := `{"enabled":true,"start":"23:00","end":"07:00","days":"daily"}`
	if act, _ := IsInQuietWindow(overnight, wedLate); !act {
		t.Fatalf("expected wedLate active in overnight window")
	}
	if act, _ := IsInQuietWindow(overnight, thuEarly); !act {
		t.Fatalf("expected thuEarly active in overnight window")
	}
	if act, _ := IsInQuietWindow(overnight, thuMorning); act {
		t.Fatalf("expected thuMorning inactive in overnight window")
	}

	weekendsOvernight := `{"enabled":true,"start":"23:00","end":"07:00","days":"weekends"}`
	if act, _ := IsInQuietWindow(weekendsOvernight, satLate); !act {
		t.Fatalf("expected satLate active in weekends overnight window")
	}
	if act, _ := IsInQuietWindow(weekendsOvernight, sunEarly); !act {
		t.Fatalf("expected sunEarly active in weekends overnight window")
	}
	if act, _ := IsInQuietWindow(weekendsOvernight, monEarly); !act {
		t.Fatalf("expected monEarly active from Sunday night spillover")
	}

	if act, en := IsInQuietWindow(`{"enabled":false,"start":"00:00","end":"23:59","days":"daily"}`, wedNoon); act || en {
		t.Fatalf("disabled schedule must not trigger")
	}
	if act, en := IsInQuietWindow(`not-json`, wedNoon); act || en {
		t.Fatalf("invalid JSON must fail safe")
	}
}

func TestEffectiveDevicePaused(t *testing.T) {
	wedNoon := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	paused, _ := EffectiveDevicePaused(model.DeviceControlPolicy{Paused: true}, 0, wedNoon)
	if !paused {
		t.Fatalf("manual pause must pause")
	}
	paused, reason := EffectiveDevicePaused(model.DeviceControlPolicy{
		ScheduleJSON: `{"enabled":true,"start":"11:00","end":"13:00","days":"daily"}`,
	}, 0, wedNoon)
	if !paused || reason == "" {
		t.Fatalf("quiet window must pause with reason")
	}
	paused, reason = EffectiveDevicePaused(model.DeviceControlPolicy{
		DailyQuotaMB: 100,
	}, 105*1024*1024, wedNoon)
	if !paused || reason == "" {
		t.Fatalf("exceeded daily quota must pause with reason")
	}
	paused, _ = EffectiveDevicePaused(model.DeviceControlPolicy{
		DailyQuotaMB: 100,
		ScheduleJSON: `{"enabled":true,"start":"23:00","end":"07:00","days":"daily"}`,
	}, 50*1024*1024, wedNoon)
	if paused {
		t.Fatalf("normal device under quota outside quiet hours must not pause")
	}
}

func TestBuildTrafficTotalsAndNodeProbeWindow(t *testing.T) {
	st := openTestStore(t)
	svc := NewService(config.Default(), st, NewSSEHub())
	now := time.Now().UTC()

	emptyTotals := svc.BuildTrafficTotals()
	if emptyTotals.TodayRxBytes.Validity != model.ValidityMissing {
		t.Fatalf("expected missing validity before baseline, got %s", emptyTotals.TodayRxBytes.Validity)
	}

	// Seed baseline + delta for gateway WAN counters.
	if err := st.RecordGatewayTrafficCounter(1000, 2000, now.Add(-1*time.Minute)); err != nil {
		t.Fatalf("seed baseline: %v", err)
	}
	if err := st.RecordGatewayTrafficCounter(1600, 3500, now); err != nil {
		t.Fatalf("seed delta: %v", err)
	}
	totals := svc.BuildTrafficTotals()
	if totals.TodayRxBytes.Validity != model.ValidityOK || *totals.TodayRxBytes.Value != 1500 {
		t.Fatalf("unexpected today rx: %+v", totals.TodayRxBytes)
	}
	if *totals.TodayTxBytes.Value != 600 || *totals.MonthRxBytes.Value != 1500 {
		t.Fatalf("unexpected tx/month totals: tx=%v monthRx=%v", *totals.TodayTxBytes.Value, *totals.MonthRxBytes.Value)
	}

	// Seed node + probe samples: RTTs 100, 120, 110, fail -> jitter = (20+10)/2 = 15ms, loss = 25%, avail = 75%
	n := model.NodeRecord{ID: "n1", Name: "exit-a", Region: "us", Host: "198.51.100.1", Port: 443, Protocol: "yamabiko-tsubasa", Enabled: true, Role: "active"}
	if err := st.UpsertNode(n, "", ""); err != nil {
		t.Fatalf("upsert node: %v", err)
	}
	okT, okF := true, false
	rtt1, rtt2, rtt3 := 100.0, 120.0, 110.0
	_ = st.InsertNodeSample("n1", "probe", model.NodeHistoryPoint{SampledAt: now.Add(-4 * time.Minute), SourceKind: "probe", RTTMs: &rtt1, Reachable: &okT}, "", "", "")
	_ = st.InsertNodeSample("n1", "probe", model.NodeHistoryPoint{SampledAt: now.Add(-3 * time.Minute), SourceKind: "probe", RTTMs: &rtt2, Reachable: &okT}, "", "", "")
	_ = st.InsertNodeSample("n1", "probe", model.NodeHistoryPoint{SampledAt: now.Add(-2 * time.Minute), SourceKind: "probe", RTTMs: &rtt3, Reachable: &okT}, "", "", "")
	_ = st.InsertNodeSample("n1", "probe", model.NodeHistoryPoint{SampledAt: now.Add(-1 * time.Minute), SourceKind: "probe", Reachable: &okF}, "", "", "")

	views, err := svc.BuildNodeViews()
	if err != nil || len(views) != 1 {
		t.Fatalf("BuildNodeViews failed: %v len=%d", err, len(views))
	}
	pr := views[0].ProbeStats
	if pr.JitterMs.Validity != model.ValidityOK || *pr.JitterMs.Value != 15.0 {
		t.Fatalf("expected jitter=15.0, got %+v", pr.JitterMs)
	}
	if pr.LossPct.Validity != model.ValidityOK || *pr.LossPct.Value != 25.0 {
		t.Fatalf("expected loss=25.0, got %+v", pr.LossPct)
	}
	if pr.Availability24h.Validity != model.ValidityOK || *pr.Availability24h.Value != 75.0 {
		t.Fatalf("expected avail24h=75.0, got %+v", pr.Availability24h)
	}
	if pr.HealthScore == nil {
		t.Fatalf("expected non-nil HealthScore")
	}
	if pr.ConsecutiveFails != 1 {
		t.Fatalf("expected ConsecutiveFails=1 derived from DB tail, got %d", pr.ConsecutiveFails)
	}
}

func TestEvaluateAndApplyFailover(t *testing.T) {
	st := openTestStore(t)
	svc := NewService(config.Default(), st, NewSSEHub())
	mock := &mockProtoAdapter{name: "mock", active: "chi-01"}
	svc.SetProtocol(mock)

	now := time.Now().UTC()
	_ = st.UpsertNode(model.NodeRecord{ID: "n1", Name: "chi-01", Host: "198.51.100.1", Port: 443, Enabled: true, Role: "active"}, "", "")
	_ = st.UpsertNode(model.NodeRecord{ID: "n2", Name: "lax-01", Host: "198.51.100.2", Port: 443, Enabled: true, Role: "standby"}, "", "")

	okF, okT := false, true
	rtt := 45.0
	for i := 3; i >= 1; i-- {
		_ = st.InsertNodeSample("n1", "probe", model.NodeHistoryPoint{SampledAt: now.Add(-time.Duration(i) * time.Minute), SourceKind: "probe", Reachable: &okF}, "", "", "")
		_ = st.InsertNodeSample("n2", "probe", model.NodeHistoryPoint{SampledAt: now.Add(-time.Duration(i) * time.Minute), SourceKind: "probe", RTTMs: &rtt, Reachable: &okT}, "", "", "")
	}

	// 1. Default mode is manual -> must recommend but NEVER switch.
	ev, dec := svc.EvaluateAndApplyFailover(context.Background(), now)
	if !ev.ShouldSwitch || ev.RecommendedNodeID != "n2" {
		t.Fatalf("expected failover recommendation to n2, got %+v", ev)
	}
	if dec != nil || mock.switchHits != 0 {
		t.Fatalf("manual mode must not execute switch: dec=%+v hits=%d", dec, mock.switchHits)
	}

	// 2. Switch to auto mode -> must execute switch, verify read-back, update DB active node, and log decision.
	cfg := failover.DefaultConfig()
	cfg.Mode = "auto"
	_ = st.SetSetting("failover_config", cfg)

	ev, dec = svc.EvaluateAndApplyFailover(context.Background(), now)
	if dec == nil || dec.Outcome != "switched" || !dec.NewConnVerified || mock.switchHits != 1 {
		t.Fatalf("expected verified auto switch, got ev=%+v dec=%+v hits=%d", ev, dec, mock.switchHits)
	}
	if svc.LastSwitchAt().IsZero() {
		t.Fatalf("expected LastSwitchAt updated after auto switch")
	}
	n2, found, _ := st.GetNode("n2")
	if !found || n2.Role != "active" {
		t.Fatalf("expected n2 role=active after switch, got %+v", n2)
	}

	// 3. Re-evaluating immediately during cooldown with healthy new active holds steady.
	ev, dec = svc.EvaluateAndApplyFailover(context.Background(), now.Add(10*time.Second))
	if !ev.InCooldown || dec != nil || mock.switchHits != 1 {
		t.Fatalf("expected cooldown hold without switching, got ev=%+v dec=%+v hits=%d", ev, dec, mock.switchHits)
	}
}
