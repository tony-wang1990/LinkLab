import { useEffect, useMemo, useState } from "react";
import { CheckCircle2, ChevronDown, ChevronRight, RefreshCw, RotateCcw, Upload } from "lucide-react";
import { apiRequest } from "../api";
import type { ComponentUpdateInfo, NodeView, UpdateJob } from "../types";
import { ConfirmModal } from "../components/ConfirmModal";
import { formatRelativeTime } from "../format";

interface Props {
  isAdmin: boolean;
  demoMode: boolean;
  t: (k: string) => string;
}

export function UpdatesPage({ isAdmin, demoMode, t }: Props) {
  const [components, setComponents] = useState<ComponentUpdateInfo[]>([]);
  const [nodes, setNodes] = useState<NodeView[]>([]);
  const [jobs, setJobs] = useState<UpdateJob[]>([]);
  const [expandedJob, setExpandedJob] = useState<string>("");
  const [expandedNotes, setExpandedNotes] = useState<Record<string, boolean>>({});
  const [pending, setPending] = useState<{ scope: string; component: string; version: string; nodeId?: string; nodeName?: string; simulateFail?: boolean } | null>(null);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ kind: "ok" | "bad"; text: string } | null>(null);

  const load = async () => {
    const [st, nd, jb] = await Promise.all([
      apiRequest<{ components: ComponentUpdateInfo[] }>("/api/v1/updates/status"),
      apiRequest<{ nodes: NodeView[] }>("/api/v1/nodes"),
      apiRequest<{ jobs: UpdateJob[] }>("/api/v1/updates/jobs"),
    ]);
    setComponents(st.components || []);
    setNodes(nd.nodes || []);
    const list = jb.jobs || [];
    setJobs(list);
    if (!expandedJob && list.length > 0) setExpandedJob(list[0].id);
  };

  useEffect(() => {
    void load();
  }, []);

  const orderedNodes = useMemo(() => {
    const enabled = nodes.filter((n) => n.node.enabled && n.node.role !== "disabled");
    return [...enabled].sort((a, b) => {
      const ra = a.node.role === "standby" ? 0 : 1;
      const rb = b.node.role === "standby" ? 0 : 1;
      if (ra !== rb) return ra - rb;
      return a.node.name.localeCompare(b.node.name);
    });
  }, [nodes]);

  const checkNow = async () => {
    setBusy(true);
    try {
      const res = await apiRequest<{ components: ComponentUpdateInfo[] }>("/api/v1/updates/check", { method: "POST" });
      setComponents(res.components || []);
      setMsg({ kind: "ok", text: "Checked official GitHub Releases metadata (no packages installed)." });
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Check failed" });
    } finally {
      setBusy(false);
    }
  };

  const execute = async () => {
    if (!pending) return;
    const req = pending;
    setPending(null);
    setBusy(true);
    try {
      const idem = `ui-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
      const res = await apiRequest<{ job: UpdateJob }>("/api/v1/updates/execute", {
        method: "POST",
        body: JSON.stringify({
          target_scope: req.scope,
          component: req.component,
          target_version: req.version,
          node_id: req.nodeId || "",
          idempotency_key: idem,
          confirm: true,
          simulate_fail: Boolean(req.simulateFail),
        }),
      });
      setExpandedJob(res.job.id);
      setMsg({ kind: res.job.status === "completed" ? "ok" : "bad", text: res.job.summary });
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Update failed" });
    } finally {
      setBusy(false);
    }
  };

  const tsubasaInfo = components.find((c) => c.component === "tsubasa");
  const yamabikoInfo = components.find((c) => c.component === "yamabiko");
  const targetVer = tsubasaInfo?.latest_version || "314.03";

  return (
    <div className="ll-page">
      <div className="ll-page-head">
        <h1 className="ll-page-title">{t("upd.title")}</h1>
        <div className="ll-row" style={{ gap: 10 }}>
          <span className="ll-small ll-muted mono">Ed25519 · SHA-256 · ELF</span>
          {isAdmin && (
            <button className="ll-btn" disabled={busy} onClick={() => void checkNow()}>
              <RefreshCw size={12} /> {t("upd.checkNow")}
            </button>
          )}
        </div>
      </div>

      <div className="ll-banner">
        <span>{t("upd.notifyPolicy")}</span>
        <span className="ll-small ll-muted mono">auto_install: false</span>
      </div>

      {msg && <div className={`ll-banner ${msg.kind}`}>{msg.text}</div>}

      <div className="ll-bench-3">
        {components.map((c) => (
          <div key={c.component} className="ll-bench-pane">
            <div className="ll-card-head">
              <div>
                <h2 className="ll-card-title" style={c.component === "linklab" ? undefined : { textTransform: "capitalize" }}>
                  {c.component === "linklab" ? "LinkLab" : c.component}
                </h2>
                <div className="ll-small ll-muted mono">{c.repo}</div>
              </div>
              {c.update_available ? (
                <span className="ll-pill warn">Update</span>
              ) : c.error ? (
                <span className="ll-pill">{c.error.slice(0, 22)}</span>
              ) : (
                <span className="ll-pill ok">Current</span>
              )}
            </div>

            <div className="ll-kv-list">
              <div className="ll-kv-row"><span className="ll-muted">Installed</span><span className="mono">{c.current_version || "—"}</span></div>
              <div className="ll-kv-row"><span className="ll-muted">Latest Official</span><span className="mono" style={{ fontWeight: 650 }}>{c.latest_version || "—"}</span></div>
              <div className="ll-kv-row"><span className="ll-muted">Arch / Asset</span><span className="mono ll-small">{c.arch}{c.asset_name ? " · tar.gz" : ""}</span></div>
              <div className="ll-kv-row">
                <span className="ll-muted">Verification</span>
                <span className="ll-verify-line">
                  <span className={c.signature_present ? "ll-verify-ok" : "ll-muted"}>{c.signature_present ? "✓" : "—"} Sig</span>
                  <span className={c.checksum_present ? "ll-verify-ok" : "ll-muted"}>{c.checksum_present ? "✓" : "—"} SHA</span>
                  <span className={c.protocol_gen_ok ? "ll-verify-ok" : "ll-verify-bad"}>{c.protocol_gen_ok ? "✓" : "✕"} Gen</span>
                </span>
              </div>
            </div>

            {c.protocol_gen_note && <div className="ll-small ll-muted" style={{ marginTop: 10 }}>{c.protocol_gen_note}</div>}
            {c.release_notes && (
              <div className="ll-small" style={{ marginTop: 6, color: "var(--ll-ink-2)", lineHeight: 1.5 }}>
                {expandedNotes[c.component] || c.release_notes.length <= 140
                  ? c.release_notes
                  : `${c.release_notes.slice(0, 140)}…`}
                {c.release_notes.length > 140 && (
                  <button
                    className="ll-btn ll-btn-ghost"
                    style={{ height: 20, padding: "0 4px", fontSize: 11, marginLeft: 4 }}
                    onClick={() => setExpandedNotes((prev) => ({ ...prev, [c.component]: !prev[c.component] }))}
                  >
                    {expandedNotes[c.component] ? "Less" : "More"}
                  </button>
                )}
              </div>
            )}

            {isAdmin && c.component === "linklab" && c.update_available && (
              <div className="ll-small ll-muted" style={{ marginTop: 10, padding: "8px 10px", background: "var(--ll-surface-2)", borderRadius: 6 }}>
                Self-update uses the official tarball + <span className="mono">deploy/install.sh</span> (preserving <span className="mono">linklab.db</span>).
              </div>
            )}

            {isAdmin && c.component === "yamabiko" && c.update_available && (
              <div style={{ marginTop: "auto", paddingTop: 14 }}>
                <button
                  className="ll-btn ll-btn-primary"
                  style={{ width: "100%" }}
                  disabled={busy}
                  onClick={() => setPending({ scope: "gateway", component: "yamabiko", version: c.latest_version })}
                >
                  <Upload size={12} /> {t("upd.updateGw")} ({c.latest_version})
                </button>
              </div>
            )}
          </div>
        ))}
      </div>

      {/* Flagship Per-Node Sequence & Fleet Rollout Panel */}
      <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
        <div style={{ padding: "14px 16px", borderBottom: "1px solid var(--ll-hairline)" }} className="ll-row-between">
          <div>
            <h2 className="ll-card-title" style={{ marginBottom: 4 }}>{t("upd.rolloutOrder")}</h2>
            <div className="ll-small ll-muted">
              Any failed signature, SHA256, ELF check, or post-reload health check rolls back that node immediately and halts all subsequent steps.
            </div>
          </div>
          {isAdmin && (
            <div className="ll-row">
              {demoMode && (
                <button
                  className="ll-btn ll-btn-danger"
                  disabled={busy}
                  onClick={() => setPending({ scope: "fleet", component: "tsubasa", version: targetVer, simulateFail: true })}
                >
                  <RotateCcw size={13} /> {t("upd.failureDrill")}
                </button>
              )}
              <button
                className="ll-btn ll-btn-primary"
                disabled={busy || orderedNodes.length === 0 || !tsubasaInfo?.latest_version}
                onClick={() => setPending({ scope: "fleet", component: "tsubasa", version: targetVer })}
              >
                <Upload size={13} /> {t("upd.fleetRollout")}
              </button>
            </div>
          )}
        </div>
        <div className="ll-table-wrap">
          <table className="ll-table">
            <thead>
              <tr><th>Order</th><th>Node</th><th>Role</th><th>Current</th><th>Target</th><th>Agent</th><th>{t("common.actions")}</th></tr>
            </thead>
            <tbody>
              {orderedNodes.length === 0 && <tr><td colSpan={7} className="ll-empty">No VPS nodes registered yet.</td></tr>}
              {orderedNodes.map((nv, idx) => {
                const isLast = nv.node.role === "active";
                const upToDate = nv.node.version === targetVer;
                return (
                  <tr key={nv.node.id}>
                    <td className="mono">{isLast ? `#${idx + 1} (LAST)` : `#${idx + 1}`}</td>
                    <td className="mono" style={{ fontWeight: 650 }}>{nv.node.name}</td>
                    <td><span className={`ll-pill ${isLast ? "blue" : ""}`}>{nv.node.role}</span></td>
                    <td className="mono">{nv.node.version || "—"}</td>
                    <td className="mono">{tsubasaInfo?.latest_version || "—"}</td>
                    <td><span className={`ll-pill ${nv.server_stats.agent_bound ? "ok" : ""}`}>{nv.server_stats.agent_bound ? "paired" : "unbound"}</span></td>
                    <td>
                      {isAdmin ? (
                        <button
                          className="ll-btn"
                          style={{ height: 26, padding: "0 8px" }}
                          disabled={busy || !tsubasaInfo?.latest_version || upToDate || !nv.server_stats.agent_bound}
                          onClick={() => setPending({ scope: "node", component: "tsubasa", version: targetVer, nodeId: nv.node.id, nodeName: nv.node.name })}
                        >
                          {upToDate ? "Current" : t("upd.updateNode")}
                        </button>
                      ) : (
                        <span className="ll-small ll-muted">{t("role.viewer")}</span>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </div>

      {/* Job History */}
      <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
        <div style={{ padding: "12px 16px", borderBottom: "1px solid var(--ll-hairline)" }}>
          <h2 className="ll-card-title">{t("upd.jobs")}</h2>
        </div>
        {jobs.length === 0 ? (
          <div className="ll-empty">No update jobs executed yet.</div>
        ) : (
          <div>
            {jobs.map((j) => {
              const open = expandedJob === j.id;
              return (
                <div key={j.id} style={{ borderBottom: "1px solid var(--ll-hairline)" }}>
                  <button
                    className="ll-nav-item"
                    style={{ height: "auto", padding: "12px 16px", borderRadius: 0 }}
                    onClick={() => setExpandedJob(open ? "" : j.id)}
                  >
                    {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                    <span className="mono" style={{ fontWeight: 650 }}>{j.component} → {j.target_version}</span>
                    <span className="ll-pill">{j.target_scope}</span>
                    <span className={`ll-pill ${j.status === "completed" ? "ok" : j.status === "rolled_back" ? "warn" : "bad"}`}>{j.status}</span>
                    <span className="ll-small ll-muted" style={{ marginLeft: 4 }}>{j.summary.slice(0, 72)}</span>
                    <span className="ll-small ll-muted mono" style={{ marginLeft: "auto" }}>{formatRelativeTime(j.started_at)}</span>
                  </button>
                  {open && (
                    <div style={{ padding: "0 16px 16px 38px", display: "flex", flexDirection: "column", gap: 8 }}>
                      {(j.steps || []).map((st) => (
                        <div key={st.seq} className="ll-card ll-card-tight" style={{ background: "var(--ll-surface-2)" }}>
                          <div className="ll-row-between">
                            <div className="ll-row">
                              <span className="mono ll-small">#{st.seq}</span>
                              <span className="mono" style={{ fontWeight: 650 }}>{st.node_name}</span>
                              <span className={`ll-pill ${st.role_at_start === "active" ? "blue" : ""}`}>{st.role_at_start}</span>
                              <span className={`ll-pill ${st.step_status === "succeeded" ? "ok" : st.step_status === "rolled_back" ? "warn" : st.step_status === "halted" ? "" : "bad"}`}>
                                {st.step_status}
                              </span>
                            </div>
                            <div className="ll-row" style={{ gap: 4 }}>
                              {st.sig_verified && <span className="ll-pill ok"><CheckCircle2 size={10} />Sig</span>}
                              {st.sha256_verified && <span className="ll-pill ok"><CheckCircle2 size={10} />SHA256</span>}
                              {st.arch_verified && <span className="ll-pill ok"><CheckCircle2 size={10} />ELF</span>}
                              {st.rollback_done && <span className="ll-pill warn">Rolled back</span>}
                            </div>
                          </div>
                          {st.error_msg && <div className="ll-small" style={{ color: "var(--ll-red)", marginTop: 4 }}>{st.error_msg}</div>}
                          {st.log_text && <pre className="ll-code-log" style={{ marginTop: 6 }}>{st.log_text}</pre>}
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>

      <ConfirmModal
        open={pending !== null}
        title={pending?.simulateFail ? "Run rollback safety drill?" : `Confirm verified ${pending?.component} update?`}
        description={
          pending?.simulateFail
            ? "Simulates a post-update health-check failure on standby node #2 so you can verify automatic rollback and fail-fast halting."
            : pending?.nodeName
            ? `Updates single node ${pending.nodeName} to ${pending.component} ${pending.version} with Ed25519 + SHA256 + ELF verification and automatic rollback.`
            : `Executes Ed25519 signature check, SHA256 validation, ELF arch check, backup, atomic binary swap, and live health verification for ${pending?.component} ${pending?.version}.`
        }
        impact={
          pending?.scope === "fleet"
            ? ["Order: ALL standby VPS nodes sequentially FIRST, active exit LAST.", "If any node fails verification, it rolls back automatically and stops the rollout."]
            : [`Target: ${pending?.nodeName || pending?.scope} (${yamabikoInfo?.arch || "linux"})`, "Pre-update binary backup is preserved on disk."]
        }
        danger={pending?.simulateFail}
        onConfirm={() => void execute()}
        onClose={() => setPending(null)}
      />
    </div>
  );
}
