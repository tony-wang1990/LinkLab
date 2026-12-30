import { useEffect, useState } from "react";
import { Activity, Gauge, Play, ShieldCheck } from "lucide-react";
import { apiRequest } from "../api";
import type { DiagnosticReport, FailoverConfig, FailoverDecision, FailoverEvaluation, SpeedtestResult } from "../types";
import { formatRelativeTime } from "../format";

interface Props {
  isAdmin: boolean;
  t: (k: string) => string;
}

export function DiagnosticsPage({ isAdmin, t }: Props) {
  const [tab, setTab] = useState<"failover" | "diag">("failover");
  const [cfg, setCfg] = useState<FailoverConfig | null>(null);
  const [ev, setEv] = useState<FailoverEvaluation | null>(null);
  const [decisions, setDecisions] = useState<FailoverDecision[]>([]);
  const [report, setReport] = useState<DiagnosticReport | null>(null);
  const [tests, setTests] = useState<SpeedtestResult[]>([]);
  const [spdMode, setSpdMode] = useState<"lan" | "wan" | "exit">("lan");
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState("");

  const load = async () => {
    const f = await apiRequest<{ config: FailoverConfig; evaluation: FailoverEvaluation; decisions: FailoverDecision[] }>("/api/v1/failover");
    setCfg(f.config);
    setEv(f.evaluation);
    setDecisions(f.decisions || []);
    const s = await apiRequest<{ results: SpeedtestResult[] }>("/api/v1/diagnostics/speedtest");
    setTests(s.results || []);
  };

  useEffect(() => {
    void load();
  }, []);

  const saveCfg = async () => {
    if (!cfg || !isAdmin) return;
    await apiRequest("/api/v1/failover/config", { method: "PUT", body: JSON.stringify(cfg) });
    setMsg("Failover policy saved.");
    await load();
  };

  const evaluateDryRun = async () => {
    const next = await apiRequest<FailoverEvaluation>("/api/v1/failover/evaluate", { method: "POST" });
    setEv(next);
    setMsg("Dry-run evaluation refreshed.");
  };

  const runDiag = async () => {
    setBusy(true);
    try {
      const r = await apiRequest<DiagnosticReport>("/api/v1/diagnostics/run", { method: "POST" });
      setReport(r);
    } finally {
      setBusy(false);
    }
  };

  const runSpeed = async () => {
    setBusy(true);
    try {
      await apiRequest("/api/v1/diagnostics/speedtest", { method: "POST", body: JSON.stringify({ mode: spdMode }) });
      await load();
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="ll-page">
      <div className="ll-page-head">
        <div className="ll-row">
          <h1 className="ll-page-title">{t("nav.diagnostics")}</h1>
          <div className="ll-seg">
            <button className={`ll-seg-btn ${tab === "failover" ? "active" : ""}`} onClick={() => setTab("failover")}>Failover & Scoring</button>
            <button className={`ll-seg-btn ${tab === "diag" ? "active" : ""}`} onClick={() => setTab("diag")}>Diagnostics & Speedtest</button>
          </div>
        </div>
      </div>

      {msg && <div className="ll-banner ok">{msg}</div>}

      {tab === "failover" && ev && cfg && (
        <div className="ll-stack">
          <div className={`ll-banner ${ev.should_switch ? "warn" : "ok"}`}>
            <span className="ll-row">
              <ShieldCheck size={15} />
              <span><strong>Decision:</strong> {ev.reason}</span>
            </span>
            <button className="ll-btn" style={{ height: 26 }} onClick={() => void evaluateDryRun()}>Dry-Run Evaluate</button>
          </div>

          {/* Transparent Score Breakdown */}
          <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
            <div style={{ padding: "12px 16px", borderBottom: "1px solid var(--ll-hairline)" }} className="ll-row-between">
              <h2 className="ll-card-title">Explainable Candidate Scores (0–100)</h2>
              <span className="ll-small ll-muted mono">RTT (40) + Loss (35) + Jitter (15) + 24h Stability (10) · Healthy Standbys: {ev.healthy_standbys}</span>
            </div>
            <div className="ll-table-wrap">
              <table className="ll-table">
                <thead>
                  <tr>
                    <th>Node</th>
                    <th>Role</th>
                    <th>RTT</th>
                    <th>Loss</th>
                    <th>Jitter</th>
                    <th>Breakdown (L/P/J/S)</th>
                    <th>Total</th>
                    <th>Status</th>
                  </tr>
                </thead>
                <tbody>
                  {ev.candidates.length === 0 && <tr><td colSpan={8} className="ll-empty">No nodes to score yet.</td></tr>}
                  {ev.candidates.map((c) => (
                    <tr key={c.node_id} className={c.node_id === ev.active_node_id ? "selected" : ""}>
                      <td className="mono" style={{ fontWeight: 650 }}>{c.node_name} {c.pinned && <span className="ll-pill">pinned</span>}</td>
                      <td><span className={`ll-pill ${c.role === "active" ? "blue" : ""}`}>{c.role}</span></td>
                      <td className="mono">{c.reachable ? `${c.rtt_ms.toFixed(1)} ms` : "—"}</td>
                      <td className="mono">{c.reachable ? `${c.loss_pct.toFixed(1)}%` : "—"}</td>
                      <td className="mono">{c.reachable ? `${c.jitter_ms.toFixed(1)} ms` : "—"}</td>
                      <td className="mono ll-small ll-muted">{c.latency_score} / {c.loss_score} / {c.jitter_score} / {c.stability_score}</td>
                      <td className="mono" style={{ fontWeight: 700 }}>{c.total_score.toFixed(1)}</td>
                      <td>{c.eligible ? <span className="ll-pill ok">Eligible</span> : <span className="ll-pill warn">{c.disqualify_reason}</span>}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>

          <div className="ll-grid-2">
            {/* Anti-Flapping Parameters */}
            <div className="ll-card">
              <div className="ll-card-head">
                <h2 className="ll-card-title">Anti-Flapping & Safety Policy</h2>
                <span className="ll-pill">{cfg.mode}</span>
              </div>
              <div className="ll-grid-2" style={{ gap: 10 }}>
                <div className="ll-field">
                  <label>Mode</label>
                  <select className="ll-select" value={cfg.mode} disabled={!isAdmin} onChange={(e) => setCfg({ ...cfg, mode: e.target.value as "manual" | "auto" })}>
                    <option value="manual">Manual (recommend only)</option>
                    <option value="auto">Automatic Failover</option>
                  </select>
                </div>
                <div className="ll-field">
                  <label>Hysteresis Margin (pts)</label>
                  <input className="ll-input mono" type="number" value={cfg.hysteresis_margin} disabled={!isAdmin} onChange={(e) => setCfg({ ...cfg, hysteresis_margin: Number(e.target.value) })} />
                </div>
                <div className="ll-field">
                  <label>Cooldown Window (sec)</label>
                  <input className="ll-input mono" type="number" value={cfg.cooldown_seconds} disabled={!isAdmin} onChange={(e) => setCfg({ ...cfg, cooldown_seconds: Number(e.target.value) })} />
                </div>
                <div className="ll-field">
                  <label>Consecutive Fail Threshold</label>
                  <input className="ll-input mono" type="number" value={cfg.consecutive_failures_threshold} disabled={!isAdmin} onChange={(e) => setCfg({ ...cfg, consecutive_failures_threshold: Number(e.target.value) })} />
                </div>
                <div className="ll-field">
                  <label>Degraded Score Cutoff</label>
                  <input className="ll-input mono" type="number" value={cfg.degraded_score_threshold} disabled={!isAdmin} onChange={(e) => setCfg({ ...cfg, degraded_score_threshold: Number(e.target.value) })} />
                </div>
                <div className="ll-field">
                  <label>Management CIDR Guard</label>
                  <input className="ll-input mono" value={cfg.management_cidr_guard} disabled={!isAdmin} onChange={(e) => setCfg({ ...cfg, management_cidr_guard: e.target.value })} />
                </div>
              </div>
              <div className="ll-row-between" style={{ marginTop: 12 }}>
                <label className="ll-row ll-small">
                  <input type="checkbox" checked={cfg.protect_pinned_primary} disabled={!isAdmin} onChange={(e) => setCfg({ ...cfg, protect_pinned_primary: e.target.checked })} />
                  Protect pinned primary from marginal switching
                </label>
                {isAdmin && <button className="ll-btn ll-btn-primary" onClick={() => void saveCfg()}>Save Policy</button>}
              </div>
            </div>

            {/* Switch History */}
            <div className="ll-card">
              <div className="ll-card-head"><h2 className="ll-card-title">Switch & Verification History</h2></div>
              {decisions.length === 0 ? (
                <div className="ll-empty">No exit switch decisions recorded yet.</div>
              ) : (
                <div className="ll-kv-list">
                  {decisions.map((d) => (
                    <div key={d.id} className="ll-kv-row" style={{ flexDirection: "column", alignItems: "flex-start", gap: 4 }}>
                      <div className="ll-row-between" style={{ width: "100%" }}>
                        <span className="mono" style={{ fontWeight: 600 }}>{d.from_node_name || d.from_node_id} → {d.to_node_name || d.to_node_id}</span>
                        <span className={`ll-pill ${d.new_conn_verified ? "ok" : "warn"}`}>
                          {d.outcome} · {d.new_conn_verified ? "verified" : "unverified"}
                        </span>
                      </div>
                      <div className="ll-small">{d.old_conn_note}</div>
                      <div className="ll-small ll-muted mono">{formatRelativeTime(d.created_at)} · Egress: {d.egress_before || "—"} → {d.egress_after || "—"}</div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {tab === "diag" && (
        <div className="ll-grid-2">
          <div className="ll-card">
            <div className="ll-card-head">
              <h2 className="ll-card-title"><Activity size={15} />Network Diagnostic Suite</h2>
              <button className="ll-btn ll-btn-primary" disabled={busy} onClick={() => void runDiag()}>
                <Play size={12} /> Run Diagnostics
              </button>
            </div>
            {!report ? (
              <div className="ll-empty">Runs DNS, IPv4/IPv6 stack, egress authenticity, and tunnel control consistency checks.</div>
            ) : (
              <div className="ll-kv-list">
                {report.checks.map((ck) => (
                  <div key={ck.key} className="ll-kv-row" style={{ flexDirection: "column", alignItems: "flex-start", gap: 3 }}>
                    <div className="ll-row-between" style={{ width: "100%" }}>
                      <span style={{ fontWeight: 600 }}>{ck.label}</span>
                      <span className={`ll-pill ${ck.status === "pass" ? "ok" : ck.status === "warn" ? "warn" : "bad"}`}>{ck.status}</span>
                    </div>
                    <div className="ll-small">{ck.summary}</div>
                    {ck.suggestion && <div className="ll-small ll-muted">Suggestion: {ck.suggestion}</div>}
                  </div>
                ))}
              </div>
            )}
          </div>

          <div className="ll-card">
            <div className="ll-card-head">
              <h2 className="ll-card-title"><Gauge size={15} />Controlled On-Demand Speedtest</h2>
              <div className="ll-row">
                <div className="ll-seg">
                  {(["lan", "wan", "exit"] as const).map((m) => (
                    <button key={m} className={`ll-seg-btn ${spdMode === m ? "active" : ""}`} onClick={() => setSpdMode(m)}>
                      {m.toUpperCase()}
                    </button>
                  ))}
                </div>
                <button className="ll-btn ll-btn-primary" disabled={busy || !isAdmin} onClick={() => void runSpeed()}>Run</button>
              </div>
            </div>
            <div className="ll-small ll-muted" style={{ marginBottom: 10 }}>
              Separated from low-traffic continuous monitoring. In production without an external endpoint configured, only local LAN loopback runs.
            </div>
            <table className="ll-table">
              <thead>
                <tr><th>Mode</th><th>Target</th><th>↓ / ↑ Mbps</th><th>RTT</th><th>Status</th></tr>
              </thead>
              <tbody>
                {tests.length === 0 && <tr><td colSpan={5} className="ll-empty">No speedtests recorded.</td></tr>}
                {tests.map((s) => (
                  <tr key={s.id}>
                    <td className="mono">{s.mode.toUpperCase()}</td>
                    <td>{s.target_label}</td>
                    <td className="mono">
                      {s.download_mbps !== undefined ? `↓${s.download_mbps.toFixed(1)} ↑${(s.upload_mbps || 0).toFixed(1)}` : "—"}
                    </td>
                    <td className="mono">{s.latency_ms !== undefined ? `${s.latency_ms.toFixed(1)} ms` : "—"}</td>
                    <td><span className={`ll-pill ${s.status === "completed" ? "ok" : "warn"}`} title={s.error_msg}>{s.status}</span></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
}
