package diagnostics

import (
	"context"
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
