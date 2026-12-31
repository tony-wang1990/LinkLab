package gateway

import (
	"context"
	"strings"
	"testing"

	"github.com/tony-wang1990/LinkLab/internal/model"
)

func TestBuildRateLimitRulesAndHandleParser(t *testing.T) {
	rules := BuildRateLimitRules("02:00:5E:10:00:22", 20, 4)
	if len(rules) != 2 {
		t.Fatalf("expected 2 rules, got %d", len(rules))
	}
	if !strings.Contains(rules[0], "ether daddr 02:00:5e:10:00:22 limit rate over 2500 kbytes/second drop comment \"ll_rate:02:00:5e:10:00:22\"") {
		t.Fatalf("unexpected down rule: %s", rules[0])
	}
	if !strings.Contains(rules[1], "ether saddr 02:00:5e:10:00:22 limit rate over 500 kbytes/second drop comment \"ll_rate:02:00:5e:10:00:22\"") {
		t.Fatalf("unexpected up rule: %s", rules[1])
	}

	listOut := `
table inet linklab_guard {
	chain rate_limit { # handle 3
		ether daddr 02:00:5e:10:00:22 limit rate over 2500 kbytes/second drop comment "ll_rate:02:00:5e:10:00:22" # handle 14
		ether saddr 02:00:5e:10:00:22 limit rate over 500 kbytes/second drop comment "ll_rate:02:00:5e:10:00:22" # handle 15
		ether daddr 02:00:5e:10:00:99 limit rate over 100 kbytes/second drop comment "ll_rate:02:00:5e:10:00:99" # handle 16
	}
}`
	handles := ParseNFTHandlesByComment(listOut, "ll_rate:02:00:5e:10:00:22")
	if len(handles) != 2 || handles[0] != "14" || handles[1] != "15" {
		t.Fatalf("unexpected handles: %+v", handles)
	}
}

func TestParseNFTAccountingJSON(t *testing.T) {
	raw := []byte(`{
  "nftables": [
    {"metainfo": {"version": "1.0.9"}},
    {"rule": {"comment": "ll_rx:02:00:5e:10:00:10", "expr": [{"match": {}}, {"counter": {"packets": 120, "bytes": 409600}}]}},
    {"rule": {"comment": "ll_tx:02:00:5e:10:00:10", "expr": [{"match": {}}, {"counter": {"packets": 80, "bytes": 102400}}]}},
    {"rule": {"comment": "unrelated", "expr": [{"counter": {"bytes": 999}}]}}
  ]
}`)
	got := ParseNFTAccountingJSON(raw)
	c, ok := got["02:00:5e:10:00:10"]
	if !ok || c.RxBytes != 409600 || c.TxBytes != 102400 {
		t.Fatalf("unexpected counters: %+v", got)
	}
	if len(got) != 1 {
		t.Fatalf("expected only 1 parsed MAC, got %d", len(got))
	}
}

func TestProtectedMACRefusesPause(t *testing.T) {
	gw := NewLinuxGateway()
	state, _, err := gw.ApplyDeviceControl(
		context.Background(),
		model.DeviceControlPolicy{MAC: "02:00:5e:10:00:01", Paused: true},
		nil,
		[]string{"02:00:5e:10:00:01"},
	)
	if err == nil || state != "error" {
		t.Fatalf("expected protected MAC pause refusal, got state=%q err=%v", state, err)
	}
}
