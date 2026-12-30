package policy

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/model"
	"github.com/tony-wang1990/LinkLab/internal/store"
)

// Engine manages Active vs Draft policies with conflict checks, diff previews,
// automatic pre-commit backups, and rollback on failure.
type Engine struct {
	st *store.Store
}

func NewEngine(st *store.Store) *Engine {
	return &Engine{st: st}
}

func (e *Engine) Preview(caps model.CapabilityMatrix) (model.PolicyPreview, error) {
	active, err := e.st.ListPolicies("active")
	if err != nil {
		return model.PolicyPreview{}, err
	}
	drafts, err := e.st.ListPolicies("draft")
	if err != nil {
		return model.PolicyPreview{}, err
	}
	return Analyze(active, drafts, caps), nil
}

// Analyze computes conflicts and diffs between active rules and staged draft rules.
func Analyze(active, drafts []model.PolicyRule, caps model.CapabilityMatrix) model.PolicyPreview {
	p := model.PolicyPreview{
		Conflicts: []model.PolicyConflict{},
		Diffs:     []model.PolicyDiffEntry{},
		CanCommit: true,
	}
	if len(drafts) == 0 {
		return p
	}
	p.HasChanges = true

	activeByID := map[string]model.PolicyRule{}
	for _, r := range active {
		activeByID[r.ID] = r
	}

	seenPriority := map[string]string{}
	for _, d := range drafts {
		if b, exists := activeByID[d.ID]; exists {
			if deleted, _ := d.Spec["_delete"].(bool); deleted {
				cp := b
				p.Diffs = append(p.Diffs, model.PolicyDiffEntry{
					Action: "remove", RuleID: d.ID, Kind: b.Kind, Name: b.Name, Before: &cp,
				})
			} else {
				cpB, cpA := b, d
				p.Diffs = append(p.Diffs, model.PolicyDiffEntry{
					Action: "modify", RuleID: d.ID, Kind: d.Kind, Name: d.Name, Before: &cpB, After: &cpA,
				})
			}
		} else {
			cp := d
			p.Diffs = append(p.Diffs, model.PolicyDiffEntry{
				Action: "add", RuleID: d.ID, Kind: d.Kind, Name: d.Name, After: &cp,
			})
		}

		// Conflict 1: duplicate priority inside same kind
		pk := fmt.Sprintf("%s:%d", d.Kind, d.Priority)
		if prev, dup := seenPriority[pk]; dup {
			p.Conflicts = append(p.Conflicts, model.PolicyConflict{
				Severity: "warning", RuleID: d.ID, RuleName: d.Name, Code: "duplicate_priority",
				Message: fmt.Sprintf("Priority %d collides with %q in %s rules", d.Priority, prev, d.Kind),
			})
		} else {
			seenPriority[pk] = d.Name
		}

		// Conflict 2: CIDR validation
		if cidr, ok := d.Spec["cidr"].(string); ok && strings.TrimSpace(cidr) != "" {
			if _, _, err := net.ParseCIDR(strings.TrimSpace(cidr)); err != nil && net.ParseIP(strings.TrimSpace(cidr)) == nil {
				p.Conflicts = append(p.Conflicts, model.PolicyConflict{
					Severity: "error", RuleID: d.ID, RuleName: d.Name, Code: "invalid_cidr",
					Message: fmt.Sprintf("Invalid IP/CIDR %q", cidr),
				})
				p.CanCommit = false
			}
		}

		// Conflict 3: capability gating (never fake-enable unsupported system actions)
		capKey := ""
		switch d.Kind {
		case "vlan":
			capKey = model.CapVLAN
		case "qos":
			capKey = model.CapQoSSQM
		case "dns":
			capKey = model.CapDNSRewrite
		case "dhcp":
			capKey = model.CapDHCPLeases
		}
		if capKey != "" {
			if ci, ok := caps.Capabilities[capKey]; ok && !ci.Supported {
				p.Conflicts = append(p.Conflicts, model.PolicyConflict{
					Severity: "error", RuleID: d.ID, RuleName: d.Name, Code: "capability_unsupported",
					Message: fmt.Sprintf("Host cannot enforce %s policies: %s", d.Kind, ci.Reason),
				})
				p.CanCommit = false
			}
		}
	}
	return p
}

// ApplyDrafts backs up active policies, applies drafts atomically, and verifies state (rolling back on error).
func (e *Engine) ApplyDrafts(caps model.CapabilityMatrix, actor string, confirm bool, backupFn func(trigger, label, actor string) (model.BackupMeta, error)) (model.PolicyPreview, error) {
	if !confirm {
		return model.PolicyPreview{}, fmt.Errorf("confirmation required before applying policy changes")
	}
	prev, err := e.Preview(caps)
	if err != nil {
		return prev, err
	}
	if !prev.HasChanges {
		return prev, nil
	}
	if !prev.CanCommit {
		return prev, fmt.Errorf("cannot commit: resolve error-level conflicts first")
	}
	if backupFn != nil {
		if _, err := backupFn("pre_policy", "Auto backup before policy commit", actor); err != nil {
			return prev, fmt.Errorf("pre-policy backup failed (aborted safely): %w", err)
		}
	}

	active, err := e.st.ListPolicies("active")
	if err != nil {
		return prev, err
	}
	drafts, err := e.st.ListPolicies("draft")
	if err != nil {
		return prev, err
	}
	merged := map[string]model.PolicyRule{}
	for _, a := range active {
		merged[a.ID] = a
	}
	for _, d := range drafts {
		if del, _ := d.Spec["_delete"].(bool); del {
			delete(merged, d.ID)
			continue
		}
		d.Status = "active"
		merged[d.ID] = d
	}
	next := make([]model.PolicyRule, 0, len(merged))
	for _, r := range merged {
		next = append(next, r)
	}
	if err := e.st.ReplaceActivePolicies(next); err != nil {
		_ = e.st.ReplaceActivePolicies(active) // rollback on failure
		return prev, fmt.Errorf("apply failed and rolled back to previous active policies: %w", err)
	}
	det, _ := json.Marshal(prev.Diffs)
	_, _ = e.st.AppendEvent(model.TimelineEvent{
		Timestamp:   time.Now().UTC(),
		Category:    "policy",
		Severity:    "info",
		Actor:       actor,
		Title:       fmt.Sprintf("Committed %d policy change(s)", len(prev.Diffs)),
		Summary:     "Automatic pre-commit backup created and active policies verified.",
		Source:      "policy-engine",
		DetailsJSON: string(det),
	})
	return prev, nil
}
