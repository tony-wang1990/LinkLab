package policy

import (
	"testing"

	"github.com/tony-wang1990/LinkLab/internal/model"
)

func TestAnalyzeDetectsInvalidCIDRAndUnsupportedCapability(t *testing.T) {
	caps := model.CapabilityMatrix{
		Capabilities: map[string]model.CapabilityItem{
			model.CapVLAN: {Key: model.CapVLAN, Supported: false, Reason: "not supported on host"},
		},
	}
	drafts := []model.PolicyRule{
		{ID: "d1", Kind: "routing", Name: "Bad CIDR", Priority: 10, Spec: map[string]any{"cidr": "not-a-cidr"}},
		{ID: "d2", Kind: "vlan", Name: "VLAN Edit", Priority: 20, Spec: map[string]any{"id": 20}},
	}
	prev := Analyze(nil, drafts, caps)
	if prev.CanCommit {
		t.Fatal("expected CanCommit=false due to error conflicts")
	}
	if len(prev.Conflicts) != 2 {
		t.Fatalf("expected 2 conflicts, got %+v", prev.Conflicts)
	}
}
