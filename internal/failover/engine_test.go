package failover

import (
	"testing"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/model"
)

func mkView(id, role string, pinned, reach bool, rtt, jit, loss, avail float64, fails int) model.NodeView {
	now := time.Now().UTC()
	return model.NodeView{
		Node: model.NodeRecord{ID: id, Name: id, Role: role, Enabled: true, Pinned: pinned},
		ProbeStats: model.NodeProbeStats{
			Reachable:        model.OK(reach, "", "probe", now),
			RTTMs:            model.OK(rtt, "ms", "probe", now),
			JitterMs:         model.OK(jit, "ms", "probe", now),
			LossPct:          model.OK(loss, "%", "probe", now),
			Availability24h:  model.OK(avail, "%", "probe", now),
			ConsecutiveFails: fails,
		},
	}
}

func TestFailoverHysteresisCooldownAndPinnedProtection(t *testing.T) {
	now := time.Now().UTC()
	cfg := DefaultConfig()

	// 1. Pinned healthy primary must not flap for slightly better RTT on standby
	ev := Evaluate(cfg, []model.NodeView{
		mkView("chi", "active", true, true, 145, 4, 0.1, 99.9, 0),
		mkView("lax", "standby", false, true, 125, 3, 0.0, 99.9, 0),
	}, time.Time{}, now)
	if ev.ShouldSwitch {
		t.Fatalf("should protect pinned healthy primary: %+v", ev)
	}

	// 2. Cooldown blocks switching a degraded node (non-hard failure)
	evCool := Evaluate(cfg, []model.NodeView{
		mkView("chi", "active", false, true, 400, 30, 4.5, 92, 0),
		mkView("lax", "standby", false, true, 120, 3, 0.0, 99.9, 0),
	}, now.Add(-60*time.Second), now)
	if evCool.ShouldSwitch || !evCool.InCooldown {
		t.Fatalf("cooldown should prevent flapping: %+v", evCool)
	}

	// 3. Confirmed hard failure overrides cooldown and picks healthy standby
	evHard := Evaluate(cfg, []model.NodeView{
		mkView("chi", "active", true, false, 0, 0, 100, 80, 3),
		mkView("lax", "standby", false, true, 120, 3, 0.0, 99.9, 0),
	}, now.Add(-10*time.Second), now)
	if !evHard.ShouldSwitch || evHard.RecommendedNodeID != "lax" {
		t.Fatalf("hard failure must trigger switch to lax: %+v", evHard)
	}
}
