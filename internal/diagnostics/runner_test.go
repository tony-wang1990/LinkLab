package diagnostics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/model"
)

func TestRunHostDiagnostics(t *testing.T) {
	caps := model.CapabilityMatrix{HasIPv4: true, HasIPv6: false, DefaultWANIf: "eth0"}
	rep := RunHostDiagnostics(context.Background(), caps, "chi-01", true)
	if rep.Overall != "warn" {
		t.Fatalf("expected warn overall when IPv6 absent, got %q", rep.Overall)
	}
	if len(rep.Checks) != 4 {
		t.Fatalf("expected 4 checks, got %d", len(rep.Checks))
	}
	if rep.Checks[0].Status != "pass" || rep.Checks[1].Status != "warn" || rep.Checks[3].Status != "pass" {
		t.Fatalf("unexpected check statuses: %+v", rep.Checks)
	}
}

func TestRunHostDiagnosticsWithEgress(t *testing.T) {
	caps := model.CapabilityMatrix{HasIPv4: true, HasIPv6: true, DefaultWANIf: "eth0"}

	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("203.0.113.42\n"))
	}))
	defer okSrv.Close()

	rep := RunHostDiagnosticsWithEgress(context.Background(), caps, "chi-01", true, okSrv.URL)
	if len(rep.Checks) != 5 {
		t.Fatalf("expected 5 checks with egress_check_url, got %d", len(rep.Checks))
	}
	egressCheck := rep.Checks[4]
	if egressCheck.Key != "egress_ip" || egressCheck.Status != "pass" || !strings.Contains(egressCheck.Summary, "203.0.113.42") {
		t.Fatalf("unexpected egress pass check: %+v", egressCheck)
	}

	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("not-an-ip-address"))
	}))
	defer badSrv.Close()

	repBad := RunHostDiagnosticsWithEgress(context.Background(), caps, "chi-01", true, badSrv.URL)
	if len(repBad.Checks) != 5 || repBad.Checks[4].Status != "warn" {
		t.Fatalf("expected warn for non-IP egress body, got %+v", repBad.Checks)
	}
}

func TestRunLocalThroughputBenchmark(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	lan := RunLocalThroughputBenchmark(ctx, "lan", "Loopback")
	if lan.Status != "completed" || lan.DownloadMbps == nil || *lan.DownloadMbps <= 0 {
		t.Fatalf("expected completed lan loopback benchmark, got %+v", lan)
	}

	wan := RunLocalThroughputBenchmark(ctx, "wan", "WAN")
	if wan.Status != "unsupported" {
		t.Fatalf("expected unsupported for unconfigured wan benchmark, got %+v", wan)
	}
}
