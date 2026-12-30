package capability

import (
	"testing"

	"github.com/tony-wang1990/LinkLab/internal/model"
)

func TestProbeLinuxHost(t *testing.T) {
	caps := Probe(ProbeOptions{})
	if caps.OS != "linux" || caps.Arch == "" || caps.CPUCores <= 0 || caps.MemoryTotalMB <= 0 {
		t.Fatalf("unexpected probe output: %+v", caps)
	}
	if _, ok := caps.Capabilities[model.CapVerifiedUpdates]; !ok {
		t.Fatalf("missing verified_updates capability")
	}
	if caps.Capabilities[model.CapWirelessTelemetry].Supported {
		t.Fatalf("wireless_telemetry must be unsupported when no AP configured")
	}
}
