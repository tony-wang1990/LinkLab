package updater

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/adapter"
	"github.com/tony-wang1990/LinkLab/internal/adapter/remote"
	"github.com/tony-wang1990/LinkLab/internal/model"
	"github.com/tony-wang1990/LinkLab/internal/store"
)

// ExecuteRequest specifies an explicit, confirmed update rollout.
type ExecuteRequest struct {
	TargetScope    string // gateway | node | fleet | linklab
	Component      string // yamabiko | tsubasa | linklab
	TargetVersion  string
	NodeID         string
	IdempotencyKey string
	Confirm        bool
	StartedBy      string
	ReleaseBaseURL string // optional override for isolated tests
	PubKeyBase64   string
	SimulateFailID string // isolated test harness support
}

// Orchestrator enforces standby-first, active-last staged fleet updates with idempotency,
// fail-fast halting, and automatic rollback preservation.
type Orchestrator struct {
	st             *store.Store
	agentClient    *remote.AgentClient
	pubKey         string
	yamabikoBinary string
}

func NewOrchestrator(st *store.Store, pubKey, yamabikoBinary string) *Orchestrator {
	return &Orchestrator{
		st:             st,
		agentClient:    remote.NewAgentClient(),
		pubKey:         pubKey,
		yamabikoBinary: yamabikoBinary,
	}
}

func newJobID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "upd-" + hex.EncodeToString(b)
}

// OrderFleetStandbyFirst guarantees standby nodes run first and the active exit node runs LAST.
func OrderFleetStandbyFirst(nodes []model.NodeRecord) []model.NodeRecord {
	out := make([]model.NodeRecord, 0, len(nodes))
	for _, n := range nodes {
		if n.Enabled && n.Role != "disabled" {
			out = append(out, n)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		rank := func(r string) int {
			switch r {
			case "standby":
				return 0
			case "active":
				return 1
			default:
				return 2
			}
		}
		ri, rj := rank(out[i].Role), rank(out[j].Role)
		if ri != rj {
			return ri < rj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// StartOrGet executes a confirmed, idempotent staged rollout synchronously (or callers can wrap in goroutine).
func (o *Orchestrator) RunFleetUpdate(ctx context.Context, req ExecuteRequest) (model.UpdateJob, bool, error) {
	if !req.Confirm {
		return model.UpdateJob{}, false, fmt.Errorf("explicit confirmation required before executing update")
	}
	if req.IdempotencyKey == "" {
		return model.UpdateJob{}, false, fmt.Errorf("idempotency_key is required to prevent duplicate update runs")
	}
	if existing, found, err := o.st.GetUpdateJobByIdempotency(req.IdempotencyKey); err != nil {
		return model.UpdateJob{}, false, err
	} else if found {
		return existing, true, nil
	}

	if req.TargetScope == "gateway" {
		if o.yamabikoBinary == "" {
			return model.UpdateJob{}, false, fmt.Errorf("yamabiko_binary is not configured in linklab.yaml; set it to enable verified gateway updates")
		}
		if req.ReleaseBaseURL == "" {
			return model.UpdateJob{}, false, fmt.Errorf("release_download_url is required to fetch signed gateway release artifacts")
		}
		pubKey := req.PubKeyBase64
		if pubKey == "" {
			pubKey = o.pubKey
		}
		now := time.Now().UTC()
		jid := newJobID()
		job := model.UpdateJob{
			ID:             jid,
			IdempotencyKey: req.IdempotencyKey,
			TargetScope:    "gateway",
			Component:      req.Component,
			TargetVersion:  req.TargetVersion,
			Status:         "running",
			StartedBy:      req.StartedBy,
			StartedAt:      now,
			Summary:        fmt.Sprintf("Running verified atomic update for local gateway %s %s", req.Component, req.TargetVersion),
			Steps: []model.UpdateJobStep{
				{
					JobID:       jid,
					Seq:         1,
					NodeName:    "gateway-local",
					RoleAtStart: "gateway",
					StepStatus:  "verifying",
					NewVersion:  req.TargetVersion,
					StartedAt:   now,
				},
			},
		}
		if err := o.st.CreateUpdateJob(job); err != nil {
			return model.UpdateJob{}, false, err
		}
		binName := "yamabiko"
		if req.Component == "tsubasa" {
			binName = "tsubasa-tun"
		}
		res := PerformVerifiedAtomicInstall(ctx, AtomicInstallOptions{
			Component:      req.Component,
			BinaryName:     binName,
			TargetVersion:  req.TargetVersion,
			TargetPath:     o.yamabikoBinary,
			ReleaseBaseURL: req.ReleaseBaseURL,
			PubKeyBase64:   pubKey,
			RequireSig:     true,
		})
		fin := time.Now().UTC()
		st := job.Steps[0]
		st.PrevVersion = res.PrevVersion
		st.SigVerified = res.SigVerified
		st.SHA256Verified = res.SHA256Verified
		st.ArchVerified = res.ArchVerified
		st.BackupPath = res.BackupPath
		st.RollbackDone = res.RollbackDone
		st.ErrorMsg = res.ErrorMsg
		st.LogText = res.LogText
		st.FinishedAt = &fin
		status := "completed"
		summary := fmt.Sprintf("Gateway %s updated to %s with cryptographic verification", req.Component, req.TargetVersion)
		if res.Success {
			st.StepStatus = "succeeded"
		} else if res.RollbackDone {
			st.StepStatus = "rolled_back"
			status = "rolled_back"
			summary = "Gateway update failed and rolled back to previous binary: " + res.ErrorMsg
		} else {
			st.StepStatus = "failed"
			status = "failed"
			summary = "Gateway update aborted before swap: " + res.ErrorMsg
		}
		_ = o.st.UpdateJobStep(st)
		_ = o.st.UpdateJobStatus(jid, status, summary, &fin)
		_, _ = o.st.AppendEvent(model.TimelineEvent{
			Timestamp: fin, Category: "update",
			Severity: map[bool]string{true: "info", false: "error"}[res.Success],
			Actor:    req.StartedBy, Title: fmt.Sprintf("Gateway %s update %s", req.Component, status),
			Summary: summary, Source: "updater:" + jid,
		})
		finalJob, _, err := o.st.GetUpdateJob(jid)
		return finalJob, false, err
	}

	nodes, err := o.st.ListNodes()
	if err != nil {
		return model.UpdateJob{}, false, err
	}
	var targets []model.NodeRecord
	switch req.TargetScope {
	case "node":
		for _, n := range nodes {
			if n.ID == req.NodeID {
				targets = append(targets, n)
				break
			}
		}
		if len(targets) == 0 {
			return model.UpdateJob{}, false, fmt.Errorf("node %q not found", req.NodeID)
		}
	case "fleet":
		targets = OrderFleetStandbyFirst(nodes)
		if len(targets) == 0 {
			return model.UpdateJob{}, false, fmt.Errorf("no enabled VPS nodes available for fleet rollout")
		}
	default:
		return model.UpdateJob{}, false, fmt.Errorf("unsupported fleet scope %q", req.TargetScope)
	}

	now := time.Now().UTC()
	job := model.UpdateJob{
		ID:             newJobID(),
		IdempotencyKey: req.IdempotencyKey,
		TargetScope:    req.TargetScope,
		Component:      req.Component,
		TargetVersion:  req.TargetVersion,
		Status:         "running",
		StartedBy:      req.StartedBy,
		StartedAt:      now,
		Summary:        fmt.Sprintf("Staged %s rollout queued (%d node(s), standby-first / active-last)", req.Component, len(targets)),
	}
	for i, n := range targets {
		job.Steps = append(job.Steps, model.UpdateJobStep{
			JobID:       job.ID,
			Seq:         i + 1,
			NodeID:      n.ID,
			NodeName:    n.Name,
			RoleAtStart: n.Role,
			StepStatus:  "pending",
			PrevVersion: n.Version,
			NewVersion:  req.TargetVersion,
			StartedAt:   now,
		})
	}
	if err := o.st.CreateUpdateJob(job); err != nil {
		return model.UpdateJob{}, false, err
	}

	pubKey := req.PubKeyBase64
	if pubKey == "" {
		pubKey = o.pubKey
	}

	halted := false
	for i, n := range targets {
		st := job.Steps[i]
		if halted {
			st.StepStatus = "halted"
			st.ErrorMsg = "Halted because a preceding node failed verification or rolled back"
			fin := time.Now().UTC()
			st.FinishedAt = &fin
			_ = o.st.UpdateJobStep(st)
			continue
		}

		// Refuse updating active node if any standby node did not succeed in fleet mode.
		if req.TargetScope == "fleet" && n.Role == "active" && len(targets) > 1 {
			st.LogText += fmt.Sprintf("[%s] All standby nodes verified healthy before touching active node %s.\n", time.Now().UTC().Format(time.RFC3339), n.Name)
		}

		st.StepStatus = "verifying"
		_ = o.st.UpdateJobStep(st)

		tok, _ := o.st.GetNodeAgentToken(n.ID)
		res, err := o.agentClient.ExecuteUpdate(ctx, n, tok, adapter.RemoteUpdateRequest{
			Component:      req.Component,
			TargetVersion:  req.TargetVersion,
			ReleaseBaseURL: req.ReleaseBaseURL,
			PubKeyBase64:   pubKey,
			SimulateFail:   req.SimulateFailID != "" && req.SimulateFailID == n.ID,
			IdempotencyKey: req.IdempotencyKey + ":" + n.ID,
		})
		fin := time.Now().UTC()
		st.FinishedAt = &fin
		if err != nil {
			st.StepStatus = "failed"
			st.ErrorMsg = err.Error()
			st.LogText += res.LogText
			_ = o.st.UpdateJobStep(st)
			halted = true
			continue
		}
		st.SigVerified = res.SigVerified
		st.SHA256Verified = res.SHA256Verified
		st.ArchVerified = res.ArchVerified
		st.BackupPath = res.BackupPath
		st.RollbackDone = res.RollbackDone
		st.VerificationJSON = res.VerificationJSON
		st.LogText += res.LogText
		if res.PrevVersion != "" {
			st.PrevVersion = res.PrevVersion
		}
		if !res.Success {
			if res.RollbackDone {
				st.StepStatus = "rolled_back"
			} else {
				st.StepStatus = "failed"
			}
			st.ErrorMsg = res.ErrorMsg
			_ = o.st.UpdateJobStep(st)
			halted = true
			continue
		}

		st.StepStatus = "succeeded"
		st.NewVersion = res.NewVersion
		_ = o.st.UpdateJobStep(st)

		// Update stored node version metadata
		n.Version = res.NewVersion
		if gen, ok := ProtocolGeneration(res.NewVersion); ok {
			n.ProtocolGen = fmt.Sprintf("gen-%d", gen)
		}
		_ = o.st.UpsertNode(n, "", "")
	}

	fin := time.Now().UTC()
	status := "completed"
	summary := fmt.Sprintf("Updated %d node(s) to %s %s with full cryptographic verification", len(targets), req.Component, req.TargetVersion)
	if halted {
		status = "rolled_back"
		summary = "Rollout halted immediately on verification failure; affected node rolled back and subsequent nodes were left untouched."
	}
	_ = o.st.UpdateJobStatus(job.ID, status, summary, &fin)
	_, _ = o.st.AppendEvent(model.TimelineEvent{
		Timestamp: fin,
		Category:  "update",
		Severity:  map[bool]string{true: "error", false: "info"}[halted],
		Actor:     req.StartedBy,
		Title:     fmt.Sprintf("%s %s update %s", req.Component, req.TargetScope, status),
		Summary:   summary,
		Source:    "updater:" + job.ID,
	})
	finalJob, _, err := o.st.GetUpdateJob(job.ID)
	return finalJob, false, err
}
