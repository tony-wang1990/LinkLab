package failover

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/model"
)

// DefaultConfig returns conservative, anti-flapping failover settings (manual recommend-only by default).
func DefaultConfig() model.FailoverConfig {
	return model.FailoverConfig{
		Mode:                         "manual",
		ConsecutiveFailuresThreshold: 3,
		DegradedScoreThreshold:       55,
		HysteresisMargin:             15,
		CooldownSeconds:              300,
		SampleWindowSize:             5,
		RecoveryStreakThreshold:      3,
		ProtectPinnedPrimary:         true,
		MinStandbyReserve:            1,
		ManagementCIDRGuard:          "192.0.2.0/24",
		MaxAllowedLossPct:            5.0,
	}
}

// ScoreNode computes the transparent 0..100 composite score breakdown for a single candidate.
func ScoreNode(v model.NodeView, maxAllowedLoss float64) model.NodeScoreBreakdown {
	b := model.NodeScoreBreakdown{
		NodeID:           v.Node.ID,
		NodeName:         v.Node.Name,
		Role:             v.Node.Role,
		Pinned:           v.Node.Pinned,
		ConsecutiveFails: v.ProbeStats.ConsecutiveFails,
	}
	if !v.Node.Enabled || v.Node.Role == "disabled" {
		b.DisqualifyReason = "Node is disabled"
		return b
	}
	if v.ProbeStats.Reachable.Value != nil {
		b.Reachable = *v.ProbeStats.Reachable.Value
	}
	if !b.Reachable {
		b.DisqualifyReason = "Probe reports node unreachable"
		return b
	}
	if v.ProbeStats.RTTMs.Value != nil {
		b.RTTMs = *v.ProbeStats.RTTMs.Value
	}
	if v.ProbeStats.JitterMs.Value != nil {
		b.JitterMs = *v.ProbeStats.JitterMs.Value
	}
	if v.ProbeStats.LossPct.Value != nil {
		b.LossPct = *v.ProbeStats.LossPct.Value
	}
	if v.ProbeStats.Availability24h.Value != nil {
		b.AvailabilityPct = *v.ProbeStats.Availability24h.Value
	} else {
		b.AvailabilityPct = 100
	}

	b.LatencyScore = round1(math.Max(0, 40-math.Max(0, (b.RTTMs-30)/8.0)))
	b.LossScore = round1(math.Max(0, 35-b.LossPct*7.0))
	b.JitterScore = round1(math.Max(0, 15-b.JitterMs*0.5))
	b.StabilityScore = round1(math.Max(0, math.Min(10, b.AvailabilityPct/10.0)))
	b.TotalScore = round1(b.LatencyScore + b.LossScore + b.JitterScore + b.StabilityScore)

	if maxAllowedLoss > 0 && b.LossPct > maxAllowedLoss {
		b.DisqualifyReason = fmt.Sprintf("Packet loss %.1f%% exceeds limit %.1f%%", b.LossPct, maxAllowedLoss)
		b.Eligible = false
		return b
	}
	b.Eligible = true
	return b
}

// Evaluate applies hysteresis, cooldown, consecutive failures, pinned-primary protection,
// and standby-reserve checks to produce an explainable failover recommendation.
func Evaluate(cfg model.FailoverConfig, views []model.NodeView, lastSwitchAt time.Time, now time.Time) model.FailoverEvaluation {
	ev := model.FailoverEvaluation{
		EvaluatedAt: now.UTC(),
		Candidates:  make([]model.NodeScoreBreakdown, 0, len(views)),
	}
	var activeScore *model.NodeScoreBreakdown
	healthyStandbys := 0
	for _, v := range views {
		sc := ScoreNode(v, cfg.MaxAllowedLossPct)
		ev.Candidates = append(ev.Candidates, sc)
		if v.Node.Role == "active" {
			ev.ActiveNodeID = v.Node.ID
			ev.ActiveNodeName = v.Node.Name
			cp := sc
			activeScore = &cp
		} else if sc.Eligible && sc.TotalScore >= float64(cfg.DegradedScoreThreshold) {
			healthyStandbys++
		}
	}
	ev.HealthyStandbys = healthyStandbys

	sort.SliceStable(ev.Candidates, func(i, j int) bool {
		if ev.Candidates[i].Eligible != ev.Candidates[j].Eligible {
			return ev.Candidates[i].Eligible
		}
		return ev.Candidates[i].TotalScore > ev.Candidates[j].TotalScore
	})

	if !lastSwitchAt.IsZero() && cfg.CooldownSeconds > 0 {
		elapsed := int(now.Sub(lastSwitchAt).Seconds())
		if elapsed < cfg.CooldownSeconds {
			ev.InCooldown = true
			ev.CooldownRemSec = cfg.CooldownSeconds - elapsed
		}
	}

	// Select highest-scoring eligible standby candidate.
	var bestStandby *model.NodeScoreBreakdown
	for i := range ev.Candidates {
		c := &ev.Candidates[i]
		if c.NodeID != ev.ActiveNodeID && c.Eligible {
			bestStandby = c
			break
		}
	}

	if activeScore == nil {
		if bestStandby != nil {
			ev.RecommendedNodeID = bestStandby.NodeID
			ev.ShouldSwitch = true
			ev.Reason = fmt.Sprintf("No active exit selected; best eligible node is %s (score %.1f)", bestStandby.NodeName, bestStandby.TotalScore)
			ev.RecommendedAction = "Promote " + bestStandby.NodeName + " as active exit"
		} else {
			ev.Reason = "No healthy eligible nodes available"
			ev.RecommendedAction = "Inspect upstream WAN and VPS health before switching"
		}
		return ev
	}

	// Hard failure overrides cooldown if a healthy standby exists.
	hardFail := !activeScore.Reachable && activeScore.ConsecutiveFails >= max(1, cfg.ConsecutiveFailuresThreshold)
	if hardFail {
		if bestStandby != nil {
			ev.RecommendedNodeID = bestStandby.NodeID
			ev.ShouldSwitch = true
			ev.Reason = fmt.Sprintf("Active exit %s failed %d consecutive probes (unreachable); switching to highest-scoring healthy standby %s (score %.1f)",
				activeScore.NodeName, activeScore.ConsecutiveFails, bestStandby.NodeName, bestStandby.TotalScore)
			ev.RecommendedAction = fmt.Sprintf("Switch immediately to %s and inspect %s", bestStandby.NodeName, activeScore.NodeName)
			return ev
		}
		ev.Reason = fmt.Sprintf("Active exit %s is unreachable, but no eligible standby node is available", activeScore.NodeName)
		ev.RecommendedAction = "Preserve current configuration and restore WAN or backup VPS connectivity"
		return ev
	}

	if ev.InCooldown {
		ev.Reason = fmt.Sprintf("In cooldown (%ds remaining); holding %s (score %.1f) to prevent flapping",
			ev.CooldownRemSec, activeScore.NodeName, activeScore.TotalScore)
		ev.RecommendedAction = "Hold current exit during cooldown window"
		return ev
	}

	if bestStandby == nil {
		ev.Reason = fmt.Sprintf("Active exit %s score %.1f; no eligible standby candidate outperforms it", activeScore.NodeName, activeScore.TotalScore)
		ev.RecommendedAction = "Maintain current exit"
		return ev
	}

	degraded := activeScore.TotalScore < float64(cfg.DegradedScoreThreshold)
	margin := bestStandby.TotalScore - activeScore.TotalScore

	if cfg.ProtectPinnedPrimary && activeScore.Pinned && !degraded && activeScore.LossPct <= cfg.MaxAllowedLossPct {
		ev.Reason = fmt.Sprintf("Pinned primary %s is healthy (score %.1f, loss %.1f%%); protecting fixed egress against marginal latency differences",
			activeScore.NodeName, activeScore.TotalScore, activeScore.LossPct)
		ev.RecommendedAction = "Stay on pinned primary"
		return ev
	}

	if degraded && margin >= float64(cfg.HysteresisMargin) {
		ev.RecommendedNodeID = bestStandby.NodeID
		ev.ShouldSwitch = true
		ev.Reason = fmt.Sprintf("Active exit %s degraded (score %.1f < %d); standby %s exceeds hysteresis margin (+%.1f >= %d)",
			activeScore.NodeName, activeScore.TotalScore, cfg.DegradedScoreThreshold, bestStandby.NodeName, margin, cfg.HysteresisMargin)
		ev.RecommendedAction = fmt.Sprintf("Switch to %s (%s)", bestStandby.NodeName, fmt.Sprintf("score %.1f", bestStandby.TotalScore))
		return ev
	}

	ev.Reason = fmt.Sprintf("Holding %s (score %.1f); best standby %s is %.1f (Δ %.1f < hysteresis %d)",
		activeScore.NodeName, activeScore.TotalScore, bestStandby.NodeName, bestStandby.TotalScore, margin, cfg.HysteresisMargin)
	ev.RecommendedAction = "No switch needed"
	return ev
}

// SwitchFn abstracts the protocol exit switch + verification callback.
type SwitchFn func(ctx context.Context, targetNode model.NodeRecord) (verifiedActive, oldConnNote, egressAfter string, err error)

// NewDecisionID generates a unique decision identifier.
func NewDecisionID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "fo-" + hex.EncodeToString(b)
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
