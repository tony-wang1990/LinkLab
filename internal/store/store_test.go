package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestMigrationPreservesExistingRows(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "linklab.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	v, err := st.SchemaVersion()
	if err != nil || v < 2 {
		t.Fatalf("expected schema >= 2, got %d (%v)", v, err)
	}

	// Simulate an existing v1 database by dropping v2 marker & inserting data
	_, err = st.DB().Exec(`INSERT INTO kv_settings (key, value_json, updated_at) VALUES ('keep_me', '{"ok":true}', ?)`, fmtTime(time.Now()))
	if err != nil {
		t.Fatalf("insert setting: %v", err)
	}
	_, _ = st.DB().Exec(`DELETE FROM schema_migrations WHERE version = 2`)
	_ = st.Close()

	// Re-open triggers idempotent re-migration to v2; existing data MUST stay intact.
	st2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer st2.Close()

	var got map[string]bool
	found, err := st2.GetSetting("keep_me", &got)
	if err != nil || !found || !got["ok"] {
		t.Fatalf("migration lost existing data: found=%v got=%v err=%v", found, got, err)
	}
}

func TestNodeTrafficLedgerCounterResetSafe(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	now := time.Now().UTC()
	_, err = st.DB().Exec(`INSERT INTO nodes (id, name, host, created_at, updated_at) VALUES ('n1', 'n1', '203.0.113.1', ?, ?)`, fmtTime(now), fmtTime(now))
	if err != nil {
		t.Fatalf("insert node: %v", err)
	}
	// Baseline sample (does not attribute pre-existing uptime bytes)
	if err := st.RecordNodeTrafficCounter("n1", "vps_agent_nic", 1000, 5000, now); err != nil {
		t.Fatal(err)
	}
	// Normal monotonic increment (+300 up, +1000 down)
	if err := st.RecordNodeTrafficCounter("n1", "vps_agent_nic", 1300, 6000, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	// Simulated daemon restart counter reset (smaller than last)
	if err := st.RecordNodeTrafficCounter("n1", "vps_agent_nic", 200, 400, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}

	entries, err := st.GetNodeTrafficLedger("n1", now)
	if err != nil {
		t.Fatal(err)
	}
	var dayUp, dayDown uint64
	for _, e := range entries {
		if e.Period == "day" && e.MeasurementBasis == "vps_agent_nic" {
			dayUp = *e.UploadBytes.Value
			dayDown = *e.DownloadBytes.Value
		}
	}
	if dayUp != 500 || dayDown != 1400 {
		t.Fatalf("expected upload=500 download=1400 after reset, got up=%d down=%d", dayUp, dayDown)
	}
}

func TestGatewayAndDeviceTrafficCountersResetSafe(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "counters.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	now := time.Now().UTC()
	// Gateway WAN counter: baseline (0 delta), increment (+400 tx, +900 rx), reboot reset (100 tx, 200 rx)
	if err := st.RecordGatewayTrafficCounter(10000, 50000, now); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordGatewayTrafficCounter(10400, 50900, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordGatewayTrafficCounter(100, 200, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	tr, tt, wr, wt, mr, mt, has, err := st.GetGatewayTrafficTotals(now)
	if err != nil || !has {
		t.Fatalf("expected gateway totals, has=%v err=%v", has, err)
	}
	if tr != 1100 || tt != 500 || wr != 1100 || wt != 500 || mr != 1100 || mt != 500 {
		t.Fatalf("unexpected gateway totals: today=(%d,%d) week=(%d,%d) month=(%d,%d)", tr, tt, wr, wt, mr, mt)
	}

	// Device counter (requires device row for FK)
	const mac = "02:00:5e:10:00:42"
	if err := st.UpsertDeviceMeta(mac, "192.0.2.42", "", "lab-pc", "", "work", "pc", "", "wired", "", "", nil, true, "", now); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordDeviceTrafficCounter(mac, 5000, 2000, now); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordDeviceTrafficCounter(mac, 5800, 2300, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordDeviceTrafficCounter(mac, 250, 100, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	sums, err := st.GetDeviceTrafficSummary(now)
	if err != nil {
		t.Fatal(err)
	}
	sm := sums[mac]
	if sm.TodayRx != 1050 || sm.TodayTx != 400 || sm.WeekTotal != 1450 || sm.MonthTotal != 1450 {
		t.Fatalf("unexpected device traffic summary: %+v", sm)
	}
}
