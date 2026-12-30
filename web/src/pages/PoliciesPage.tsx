import { useEffect, useState } from "react";
import { AlertTriangle, CheckCircle2, Pencil, Plus, ShieldCheck, Trash2 } from "lucide-react";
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
  const [editingRuleId, setEditingRuleId] = useState<string | null>(null);
  const [name, setName] = useState("");
  const [kind, setKind] = useState("routing");
  const [priority, setPriority] = useState(50);

  // Kind-aware spec fields
  const [cidr, setCidr] = useState("");
  const [group, setGroup] = useState("");
  const [action, setAction] = useState("direct");
  const [dnsDomain, setDnsDomain] = useState("");
  const [dnsUpstream, setDnsUpstream] = useState("");
  const [dhcpMAC, setDhcpMAC] = useState("");
  const [dhcpIP, setDhcpIP] = useState("");
  const [dhcpHost, setDhcpHost] = useState("");
  const [qosBW, setQosBW] = useState(500);
  const [qosQdisc, setQosQdisc] = useState("cake");
  const [vlanID, setVlanID] = useState(20);
  const [vlanIface, setVlanIface] = useState("eth1");
  const [vlanSubnet, setVlanSubnet] = useState("");

  const [msg, setMsg] = useState<{ kind: "ok" | "bad"; text: string } | null>(null);

  const load = async () => {
    const res = await apiRequest<{ active: PolicyRule[]; drafts: PolicyRule[]; preview: PolicyPreview }>("/api/v1/policies");
    setActive(res.active || []);
    setDrafts(res.drafts || []);
    setPreview(res.preview || null);
  };

  useEffect(() => {
    void load();
  }, []);

  const openNewDraft = () => {
    setEditingRuleId(null);
    setKind("routing");
    setName("");
    setPriority(50);
    setCidr(""); setGroup(""); setAction("direct");
    setDnsDomain(""); setDnsUpstream("");
    setDhcpMAC(""); setDhcpIP(""); setDhcpHost("");
    setQosBW(500); setQosQdisc("cake");
    setVlanID(20); setVlanIface("eth1"); setVlanSubnet("");
    setAddOpen(true);
  };

  const openEditRule = (r: PolicyRule) => {
    setEditingRuleId(r.id);
    setKind(r.kind);
    setName(r.name);
    setPriority(r.priority);
    const sp = r.spec || {};
    setCidr(String(sp.cidr || ""));
    setGroup(String(sp.group || ""));
    setAction(String(sp.action || "direct"));
    setDnsDomain(String(sp.domain || ""));
    setDnsUpstream(String(sp.upstream || ""));
    setDhcpMAC(String(sp.mac || ""));
    setDhcpIP(String(sp.static_ip || ""));
    setDhcpHost(String(sp.hostname || ""));
    setQosBW(Number(sp.bandwidth_mbps || 500));
    setQosQdisc(String(sp.qdisc || "cake"));
    setVlanID(Number(sp.vlan_id || 20));
    setVlanIface(String(sp.interface || "eth1"));
    setVlanSubnet(String(sp.subnet || ""));
    setAddOpen(true);
  };

  const buildSpec = (): Record<string, unknown> => {
    switch (kind) {
      case "dns":
        return { domain: dnsDomain, upstream: dnsUpstream };
      case "dhcp":
        return { mac: dhcpMAC, static_ip: dhcpIP, hostname: dhcpHost };
      case "qos":
        return { bandwidth_mbps: qosBW, qdisc: qosQdisc };
      case "vlan":
        return { vlan_id: vlanID, interface: vlanIface, ...(vlanSubnet ? { cidr: vlanSubnet, subnet: vlanSubnet } : {}) };
      default:
        return { action, ...(group ? { group } : {}), ...(cidr ? { cidr } : {}) };
    }
  };

  const stageDraft = async () => {
    try {
      await apiRequest("/api/v1/policies/drafts", {
        method: "POST",
        body: JSON.stringify({
          ...(editingRuleId ? { id: editingRuleId } : {}),
          kind,
          name,
          enabled: true,
          priority,
          spec: buildSpec(),
        }),
      });
      setAddOpen(false);
      setMsg({ kind: "ok", text: "Draft staged. Review conflicts and diff preview before committing." });
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Failed to stage draft" });
    }
  };

  const stageDeleteRule = async (r: PolicyRule) => {
    try {
      await apiRequest("/api/v1/policies/drafts", {
        method: "POST",
        body: JSON.stringify({
          id: r.id,
          kind: r.kind,
          name: r.name,
          enabled: false,
          priority: r.priority,
          spec: { _delete: true },
        }),
      });
      setMsg({ kind: "ok", text: `Staged removal for "${r.name}". Review and commit to apply.` });
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Failed to stage removal" });
    }
  };

  const commit = async () => {
    setCommitOpen(false);
    try {
      await apiRequest("/api/v1/policies/commit", { method: "POST", body: JSON.stringify({ confirm: true }) });
      setMsg({ kind: "ok", text: "Committed with automatic pre-commit backup snapshot." });
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Commit failed" });
    }
  };

  const discard = async () => {
    await apiRequest("/api/v1/policies/discard", { method: "POST" });
    setMsg({ kind: "ok", text: "Staged drafts discarded." });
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
          <button className="ll-btn ll-btn-primary" onClick={openNewDraft}>
            <Plus size={13} /> Stage Draft Rule
          </button>
        )}
      </div>

      {msg && <div className={`ll-banner ${msg.kind}`}>{msg.text}</div>}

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
          <div className="ll-row" style={{ gap: 6, flexWrap: "wrap" }}>
            {preview.diffs.map((d) => (
              <span key={d.rule_id} className={`ll-pill ${d.action === "remove" ? "bad" : "blue"}`}>{d.action.toUpperCase()} · {d.kind} · {d.name}</span>
            ))}
          </div>
        </div>
      )}

      <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
        <div style={{ padding: "12px 16px", borderBottom: "1px solid var(--ll-hairline)" }} className="ll-row-between">
          <h2 className="ll-card-title"><ShieldCheck size={15} />Active Effective Policies ({allShown.length})</h2>
          <span className="ll-small ll-muted">Changes never modify existing networks until explicitly committed</span>
        </div>
        <div className="ll-table-wrap">
          <table className="ll-table">
            <thead>
              <tr><th>Priority</th><th>Kind</th><th>Rule Name</th><th>Specification</th><th>Status</th>{isAdmin && <th></th>}</tr>
            </thead>
            <tbody>
              {allShown.length === 0 && <tr><td colSpan={isAdmin ? 6 : 5} className="ll-empty">No active policies configured for this category.</td></tr>}
              {allShown.map((r) => (
                <tr key={r.id}>
                  <td className="mono">{r.priority}</td>
                  <td><span className="ll-pill mono">{r.kind}</span></td>
                  <td style={{ fontWeight: 600 }}>{r.name}</td>
                  <td className="mono ll-small ll-muted">{JSON.stringify(r.spec)}</td>
                  <td><span className={`ll-pill ${r.enabled ? "ok" : ""}`}>{r.enabled ? "active" : "disabled"}</span></td>
                  {isAdmin && (
                    <td>
                      <div className="ll-row" style={{ gap: 4 }}>
                        <button className="ll-icon-btn" title="Stage edit" onClick={() => openEditRule(r)}><Pencil size={13} /></button>
                        <button className="ll-icon-btn" title="Stage removal" onClick={() => void stageDeleteRule(r)}><Trash2 size={13} /></button>
                      </div>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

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
            <div className="ll-modal-head">{editingRuleId ? `Stage Edit: ${name}` : "Stage Draft Policy Rule"}</div>
            <div className="ll-modal-body">
              <div className="ll-grid-2">
                <div className="ll-field">
                  <label>Category</label>
                  <select className="ll-select" value={kind} disabled={editingRuleId !== null} onChange={(e) => setKind(e.target.value)}>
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

              {kind === "routing" && (
                <>
                  <div className="ll-field"><label>Device Group (optional)</label><input className="ll-input" value={group} onChange={(e) => setGroup(e.target.value)} placeholder="work | iot | media" /></div>
                  <div className="ll-field"><label>Target CIDR (optional, validated)</label><input className="ll-input mono" value={cidr} onChange={(e) => setCidr(e.target.value)} placeholder="192.0.2.0/24" /></div>
                  <div className="ll-field"><label>Action</label><input className="ll-input mono" value={action} onChange={(e) => setAction(e.target.value)} placeholder="direct | exit:chi-01" /></div>
                </>
              )}
              {kind === "dns" && (
                <div className="ll-grid-2">
                  <div className="ll-field"><label>Domain</label><input className="ll-input mono" value={dnsDomain} onChange={(e) => setDnsDomain(e.target.value)} placeholder="lab.internal" /></div>
                  <div className="ll-field"><label>Upstream Resolver</label><input className="ll-input mono" value={dnsUpstream} onChange={(e) => setDnsUpstream(e.target.value)} placeholder="192.0.2.1" /></div>
                </div>
              )}
              {kind === "dhcp" && (
                <>
                  <div className="ll-grid-2">
                    <div className="ll-field"><label>MAC Address</label><input className="ll-input mono" value={dhcpMAC} onChange={(e) => setDhcpMAC(e.target.value)} placeholder="02:00:5e:10:00:99" /></div>
                    <div className="ll-field"><label>Static IP</label><input className="ll-input mono" value={dhcpIP} onChange={(e) => setDhcpIP(e.target.value)} placeholder="192.0.2.99" /></div>
                  </div>
                  <div className="ll-field"><label>Hostname</label><input className="ll-input" value={dhcpHost} onChange={(e) => setDhcpHost(e.target.value)} placeholder="nas-backup" /></div>
                </>
              )}
              {kind === "qos" && (
                <div className="ll-grid-2">
                  <div className="ll-field"><label>Bandwidth (Mbps)</label><input className="ll-input mono" type="number" min={1} value={qosBW} onChange={(e) => setQosBW(Number(e.target.value))} /></div>
                  <div className="ll-field"><label>Qdisc</label><select className="ll-select" value={qosQdisc} onChange={(e) => setQosQdisc(e.target.value)}><option value="cake">cake</option><option value="fq_codel">fq_codel</option></select></div>
                </div>
              )}
              {kind === "vlan" && (
                <div className="ll-grid-3">
                  <div className="ll-field"><label>VLAN ID</label><input className="ll-input mono" type="number" min={2} max={4094} value={vlanID} onChange={(e) => setVlanID(Number(e.target.value))} /></div>
                  <div className="ll-field"><label>Interface</label><input className="ll-input mono" value={vlanIface} onChange={(e) => setVlanIface(e.target.value)} placeholder="eth1" /></div>
                  <div className="ll-field"><label>Subnet CIDR</label><input className="ll-input mono" value={vlanSubnet} onChange={(e) => setVlanSubnet(e.target.value)} placeholder="192.0.2.0/24" /></div>
                </div>
              )}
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
