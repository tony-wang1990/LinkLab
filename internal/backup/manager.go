package backup

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/config"
	"github.com/tony-wang1990/LinkLab/internal/model"
	"github.com/tony-wang1990/LinkLab/internal/store"
)

// SnapshotBundle represents a portable, redacted LinkLab configuration backup.
type SnapshotBundle struct {
	Version    string                      `json:"version"`
	CreatedAt  time.Time                   `json:"created_at"`
	Redacted   bool                        `json:"redacted"`
	Nodes      []model.NodeRecord          `json:"nodes"`
	Policies   []model.PolicyRule          `json:"policies"`
	Controls   []model.DeviceControlPolicy `json:"device_controls"`
	Failover   model.FailoverConfig        `json:"failover"`
	Overrides  []store.TopologyOverride    `json:"topology_overrides"`
}

type Manager struct {
	st *store.Store
}

func NewManager(st *store.Store) *Manager {
	return &Manager{st: st}
}

func newBackupID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "bkp-" + time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b)
}

// CreateSnapshot captures current redacted configuration into SQLite with SHA256 integrity hash.
func (m *Manager) CreateSnapshot(trigger, label, actor string) (model.BackupMeta, error) {
	bundle, err := m.captureBundle()
	if err != nil {
		return model.BackupMeta{}, err
	}
	raw, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return model.BackupMeta{}, err
	}
	// Ensure zero credentials leak into backups.
	redacted := []byte(config.RedactString(string(raw)))
	sum := sha256.Sum256(redacted)
	meta := model.BackupMeta{
		ID:        newBackupID(),
		CreatedAt: time.Now().UTC(),
		CreatedBy: actor,
		Label:     label,
		Trigger:   trigger,
		Redacted:  true,
		SizeBytes: int64(len(redacted)),
		SHA256:    hex.EncodeToString(sum[:]),
	}
	if err := m.st.InsertBackup(meta, string(redacted)); err != nil {
		return model.BackupMeta{}, err
	}
	_, _ = m.st.AppendEvent(model.TimelineEvent{
		Timestamp: meta.CreatedAt,
		Category:  "backup",
		Severity:  "info",
		Actor:     actor,
		Title:     "Configuration snapshot created",
		Summary:   fmt.Sprintf("%s (%s, %d bytes)", label, trigger, meta.SizeBytes),
		Source:    "backup:" + meta.ID,
	})
	return meta, nil
}

func (m *Manager) captureBundle() (SnapshotBundle, error) {
	nodes, err := m.st.ListNodes()
	if err != nil {
		return SnapshotBundle{}, err
	}
	policies, err := m.st.ListPolicies("active")
	if err != nil {
		return SnapshotBundle{}, err
	}
	controls, err := m.st.ListDeviceControls()
	if err != nil {
		return SnapshotBundle{}, err
	}
	overrides, err := m.st.ListTopologyOverrides()
	if err != nil {
		return SnapshotBundle{}, err
	}
	var fo model.FailoverConfig
	_, _ = m.st.GetSetting("failover_config", &fo)
	return SnapshotBundle{
		Version:   "1",
		CreatedAt: time.Now().UTC(),
		Redacted:  true,
		Nodes:     nodes,
		Policies:  policies,
		Controls:  controls,
		Failover:  fo,
		Overrides: overrides,
	}, nil
}

// Diff compares a stored backup against current live state before restore.
func (m *Manager) Diff(id string) ([]model.BackupDiffEntry, error) {
	_, raw, found, err := m.st.GetBackupPayload(id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("backup %q not found", id)
	}
	var target SnapshotBundle
	if err := json.Unmarshal([]byte(raw), &target); err != nil {
		return nil, err
	}
	cur, err := m.captureBundle()
	if err != nil {
		return nil, err
	}
	diffs := []model.BackupDiffEntry{}
	if len(cur.Nodes) != len(target.Nodes) {
		diffs = append(diffs, model.BackupDiffEntry{
			Section: "nodes", Key: "count", Change: "modify",
			Before: fmt.Sprintf("%d", len(cur.Nodes)),
			After:  fmt.Sprintf("%d", len(target.Nodes)),
		})
	}
	curPols := map[string]model.PolicyRule{}
	for _, p := range cur.Policies {
		curPols[p.ID] = p
	}
	tgtPols := map[string]model.PolicyRule{}
	for _, p := range target.Policies {
		tgtPols[p.ID] = p
		if prev, ok := curPols[p.ID]; !ok {
			diffs = append(diffs, model.BackupDiffEntry{Section: "policies", Key: p.Name, Change: "add", After: p.Kind})
		} else if prev.Priority != p.Priority || prev.Enabled != p.Enabled {
			diffs = append(diffs, model.BackupDiffEntry{
				Section: "policies", Key: p.Name, Change: "modify",
				Before: fmt.Sprintf("enabled=%v prio=%d", prev.Enabled, prev.Priority),
				After:  fmt.Sprintf("enabled=%v prio=%d", p.Enabled, p.Priority),
			})
		}
	}
	for id, prev := range curPols {
		if _, ok := tgtPols[id]; !ok {
			diffs = append(diffs, model.BackupDiffEntry{Section: "policies", Key: prev.Name, Change: "remove", Before: prev.Kind})
		}
	}
	if cur.Failover.Mode != target.Failover.Mode || cur.Failover.DegradedScoreThreshold != target.Failover.DegradedScoreThreshold {
		diffs = append(diffs, model.BackupDiffEntry{
			Section: "failover", Key: "config", Change: "modify",
			Before: fmt.Sprintf("mode=%s threshold=%d", cur.Failover.Mode, cur.Failover.DegradedScoreThreshold),
			After:  fmt.Sprintf("mode=%s threshold=%d", target.Failover.Mode, target.Failover.DegradedScoreThreshold),
		})
	}
	return diffs, nil
}

// Restore takes a pre_restore safety snapshot before restoring policies, failover settings, and controls.
func (m *Manager) Restore(id, actor string, confirm bool) error {
	if !confirm {
		return fmt.Errorf("confirmation required before restoring configuration backup")
	}
	meta, raw, found, err := m.st.GetBackupPayload(id)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("backup %q not found", id)
	}
	sum := sha256.Sum256([]byte(raw))
	if hex.EncodeToString(sum[:]) != meta.SHA256 {
		return fmt.Errorf("backup SHA256 integrity check failed")
	}
	var bundle SnapshotBundle
	if err := json.Unmarshal([]byte(raw), &bundle); err != nil {
		return err
	}
	if _, err := m.CreateSnapshot("pre_restore", "Auto backup before restoring "+id, actor); err != nil {
		return err
	}
	if err := m.st.ReplaceActivePolicies(bundle.Policies); err != nil {
		return err
	}
	if bundle.Failover.Mode != "" {
		_ = m.st.SetSetting("failover_config", bundle.Failover)
	}
	for _, c := range bundle.Controls {
		_ = m.st.UpsertDeviceControl(c)
	}
	_, _ = m.st.AppendEvent(model.TimelineEvent{
		Timestamp: time.Now().UTC(),
		Category:  "backup",
		Severity:  "warn",
		Actor:     actor,
		Title:     "Restored backup " + id,
		Summary:   fmt.Sprintf("Restored %d policies and %d device controls (pre-restore backup preserved).", len(bundle.Policies), len(bundle.Controls)),
		Source:    "backup:" + id,
	})
	return nil
}
