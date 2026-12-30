import { useEffect, useState } from "react";
import { AlertTriangle, CheckCircle2, Plus, ShieldCheck } from "lucide-react";
import { apiRequest } from "../api";
import type { CapabilityMatrix, PolicyPreview, PolicyRule } from "../types";
import { ConfirmModal } from "../components/ConfirmModal";

interface Props {
  caps: CapabilityMatrix | null;
  isAdmin: boolean;
  t: (k: string) => string;
}

export function PoliciesPage({ caps, isAdmin, t }: Props) {
  const [active, setActive] = useState<PolicyRule[]>([]);
  const [drafts, setDrafts] = useState<PolicyRule[]>([]);
  const [preview, setPreview] = useState<PolicyPreview | null>(null);
  const [kindTab, setKindTab] = useState("all");
  const [addOpen, setAddOpen] = useState(false);
  const [commitOpen, setCommitOpen] = useState(false);
  const [name, setName] = useState("");
  const [kind, setKind] = useState("routing");
  const [priority, setPriority] = useState(50);
  const [cidr, setCidr] = useState("");
  const [action, setAction] = useState("direct");
  const [msg, setMsg] = useState("");

  const load = async () => {
    const res = await apiRequest<{ active: PolicyRule[]; drafts: PolicyRule[]; preview: PolicyPreview }>("/api/v1/policies");
    setActive(res.active || []);
    setDrafts(res.drafts || []);
    setPreview(res.preview || null);
  };

  useEffect(() => {
    void load();
  }, []);

  const stageDraft = async () => {
    await apiRequest("/api/v1/policies/drafts", {
      method: "POST",
      body: JSON.stringify({
        kind,
        name,
        enabled: true,
        priority,
        spec: { action, ...(cidr ? { cidr } : {}) },
      }),
    });
    setAddOpen(false);
    setName("");
    setCidr("");
    setMsg("Draft staged. Review conflicts and diff preview before committing.");
    await load();
  };

  const commit = async () => {
    setCommitOpen(false);
    try {
      await apiRequest("/api/v1/policies/commit", { method: "POST", body: JSON.stringify({ confirm: true }) });
      setMsg("Committed with automatic pre-commit backup snapshot.");
      await load();
    } catch (ex) {
      setMsg(ex instanceof Error ? ex.message : "Commit failed");
    }
  };

  const discard = async () => {
    await apiRequest("/api/v1/policies/discard", { method: "POST" });
    setMsg("Staged drafts discarded.");
    await load();
  };

  const allShown = active.filter((r) => kindTab === "all" || r.kind === kindTab);

  return (
    <div className="ll-page">
      <div className="ll-page-head">
        <div className="ll-row">
          <h1 className="ll-page-title">{t("nav.policies")}</h1>
          <div className="ll-seg">
            {["all", "routing", "dns", "dhcp", "qos", "vlan"].map((k) => (
              <button key={k} className={`ll-seg-btn ${kindTab === k ? "active" : ""}`} onClick={() => setKindTab(k)}>
                {k.toUpperCase()}
              </button>
            ))}
          </div>
        </div>
        {isAdmin && (
          <button className="ll-btn ll-btn-primary" onClick={() => setAddOpen(true)}>
            <Plus size={13} /> Stage Draft Rule
          </button>
        )}
      </div>

      {msg && <div className="ll-banner ok">{msg}</div>}

      {/* Draft Review Banner */}
      {preview && preview.has_changes && (
        <div className={`ll-card ${preview.can_commit ? "" : "ll-banner bad"}`}>
          <div className="ll-row-between" style={{ marginBottom: 10 }}>
            <div className="ll-row">
              {preview.can_commit ? <CheckCircle2 size={15} color="var(--ll-blue)" /> : <AlertTriangle size={15} color="var(--ll-red)" />}
              <strong>{drafts.length} Pending Draft Change(s)</strong>
              <span className="ll-pill">{preview.diffs.length} diff(s)</span>
            </div>
            {isAdmin && (
              <div className="ll-row">
                <button className="ll-btn" onClick={() => void discard()}>Discard</button>
                <button className="ll-btn ll-btn-primary" disabled={!preview.can_commit} onClick={() => setCommitOpen(true)}>
                  Backup & Commit
                </button>
              </div>
            )}
          </div>
          {preview.conflicts.map((c, i) => (
            <div key={i} className={`ll-banner ${c.severity === "error" ? "bad" : "warn"}`} style={{ marginBottom: 6 }}>
              <span><strong>{c.code}:</strong> {c.message}</span>
            </div>
          ))}
          <div className="ll-row" style={{ gap: 6 }}>
            {preview.diffs.map((d) => (
              <span key={d.rule_id} className="ll-pill blue">{d.action.toUpperCase()} · {d.kind} · {d.name}</span>
            ))}
          </div>
        </div>
      )}

      {/* Active Policy Table */}
      <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
        <div style={{ padding: "12px 16px", borderBottom: "1px solid var(--ll-hairline)" }} className="ll-row-between">
          <h2 className="ll-card-title"><ShieldCheck size={15} />Active Effective Policies ({allShown.length})</h2>
          <span className="ll-small ll-muted">Changes never modify existing networks until explicitly committed</span>
        </div>
        <div className="ll-table-wrap">
          <table className="ll-table">
            <thead>
              <tr><th>Priority</th><th>Kind</th><th>Rule Name</th><th>Specification</th><th>Status</th></tr>
            </thead>
            <tbody>
              {allShown.length === 0 && <tr><td colSpan={5} className="ll-empty">No active policies configured for this category.</td></tr>}
              {allShown.map((r) => (
                <tr key={r.id}>
                  <td className="mono">{r.priority}</td>
                  <td><span className="ll-pill mono">{r.kind}</span></td>
                  <td style={{ fontWeight: 600 }}>{r.name}</td>
                  <td className="mono ll-small ll-muted">{JSON.stringify(r.spec)}</td>
                  <td><span className={`ll-pill ${r.enabled ? "ok" : ""}`}>{r.enabled ? "active" : "disabled"}</span></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {/* Capability Gating Summary */}
      {caps && (
        <div className="ll-card">
          <div className="ll-card-head"><h2 className="ll-card-title">Host Enforcement Capabilities</h2></div>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(175px, 1fr))", gap: 12 }}>
            {["policy_routing", "dns_rewrite", "dhcp_leases", "qos_sqm", "vlan"].map((k) => {
              const ci = caps.capabilities[k];
              return (
                <div key={k} className="ll-card ll-card-tight" style={{ background: "var(--ll-surface-2)" }}>
                  <div className="ll-row-between">
                    <span className="mono" style={{ fontWeight: 600, fontSize: 11 }}>{k}</span>
                    <span className={`ll-pill ${ci?.supported ? "ok" : ""}`}>{ci?.supported ? ci.mode : "disabled"}</span>
                  </div>
                  <div className="ll-small ll-muted" style={{ marginTop: 4 }}>{ci?.backend || ci?.reason || "—"}</div>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {addOpen && (
        <div className="ll-modal-backdrop" onClick={() => setAddOpen(false)}>
          <div className="ll-modal" onClick={(e) => e.stopPropagation()}>
            <div className="ll-modal-head">Stage Draft Policy Rule</div>
            <div className="ll-modal-body">
              <div className="ll-grid-2">
                <div className="ll-field">
                  <label>Category</label>
                  <select className="ll-select" value={kind} onChange={(e) => setKind(e.target.value)}>
                    <option value="routing">routing</option>
                    <option value="dns">dns</option>
                    <option value="dhcp">dhcp</option>
                    <option value="qos">qos</option>
                    <option value="vlan">vlan</option>
                  </select>
                </div>
                <div className="ll-field"><label>Priority</label><input className="ll-input mono" type="number" value={priority} onChange={(e) => setPriority(Number(e.target.value))} /></div>
              </div>
              <div className="ll-field"><label>Name</label><input className="ll-input" value={name} onChange={(e) => setName(e.target.value)} placeholder="e.g. Media Direct Route" /></div>
              <div className="ll-field"><label>Target CIDR (optional, validated)</label><input className="ll-input mono" value={cidr} onChange={(e) => setCidr(e.target.value)} placeholder="192.0.2.0/24" /></div>
              <div className="ll-field"><label>Action</label><input className="ll-input mono" value={action} onChange={(e) => setAction(e.target.value)} placeholder="direct | exit:chi-01" /></div>
            </div>
            <div className="ll-modal-foot">
              <button className="ll-btn" onClick={() => setAddOpen(false)}>Cancel</button>
              <button className="ll-btn ll-btn-primary" disabled={!name} onClick={() => void stageDraft()}>Stage Draft</button>
            </div>
          </div>
        </div>
      )}

      <ConfirmModal
        open={commitOpen}
        title="Commit staged policy changes?"
        description="LinkLab will automatically save a pre-commit configuration backup before applying drafts, and roll back if application fails."
        impact={(preview?.diffs || []).map((d) => `${d.action.toUpperCase()}: ${d.kind} — ${d.name}`)}
        onConfirm={() => void commit()}
        onClose={() => setCommitOpen(false)}
      />
    </div>
  );
}
