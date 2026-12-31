import { useEffect, useState } from "react";
import { ArrowRightLeft, FileCode2, KeyRound, Pencil, Plus, Trash2 } from "lucide-react";
import { apiRequest } from "../api";
import type { NodeHistoryPoint, NodeView } from "../types";
import { MetricCell } from "../components/MetricCell";
import { QualityChart, type QualitySeries } from "../components/QualityChart";
import { ConfirmModal } from "../components/ConfirmModal";
import { formatBps, formatBytes, formatUptime } from "../format";

interface Props {
  isAdmin: boolean;
  t: (k: string) => string;
}

const SERIES_COLORS = ["var(--ll-blue)", "var(--ll-green)", "var(--ll-amber)", "var(--ll-red)", "var(--ll-ink-2)"];

type ImportFormat = "yamabiko" | "wireguard" | "mihomo" | "sing-box";

const IMPORT_PLACEHOLDERS: Record<ImportFormat, string> = {
  yamabiko: 'exits = ["chi=203.0.113.11:15300"]',
  wireguard: "# chi-wg\n[Peer]\nEndpoint = 203.0.113.11:51820\nAllowedIPs = 0.0.0.0/0",
  mihomo: "proxies:\n  - name: chi-m\n    type: vless\n    server: 203.0.113.11\n    port: 443",
  "sing-box": '{"outbounds":[{"type":"shadowsocks","tag":"chi-sb","server":"203.0.113.11","server_port":8388}]}',
};

export function NodesPage({ isAdmin, t }: Props) {
  const [nodes, setNodes] = useState<NodeView[]>([]);
  const [selectedId, setSelectedId] = useState<string>("");
  const [compareIds, setCompareIds] = useState<string[]>([]);
  const [range, setRange] = useState<"24h" | "7d" | "30d">("24h");
  const [historyMap, setHistoryMap] = useState<Record<string, NodeHistoryPoint[]>>({});
  const [modalOpen, setModalOpen] = useState(false);
  const [editingNodeId, setEditingNodeId] = useState<string | null>(null);
  const [importOpen, setImportOpen] = useState(false);
  const [importFormat, setImportFormat] = useState<ImportFormat>("yamabiko");
  const [pairOpen, setPairOpen] = useState(false);
  const [pairTok, setPairTok] = useState<{ token: string; expires_at: string; note: string } | null>(null);
  const [switchTarget, setSwitchTarget] = useState<NodeView | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<NodeView | null>(null);
  const [msg, setMsg] = useState<{ kind: "ok" | "bad"; text: string } | null>(null);

  const [nName, setNName] = useState("");
  const [nRegion, setNRegion] = useState("");
  const [nHost, setNHost] = useState("");
  const [nPort, setNPort] = useState(15300);
  const [nProto, setNProto] = useState("yamabiko-tsubasa");
  const [nV6Primary, setNV6Primary] = useState(false);
  const [nSharedV4, setNSharedV4] = useState(false);
  const [nPinned, setNPinned] = useState(false);
  const [nAgentEP, setNAgentEP] = useState("");
  const [nAgentTok, setNAgentTok] = useState("");
  const [nNotes, setNNotes] = useState("");
  const [tomlText, setTomlText] = useState("");

  const load = async () => {
    const res = await apiRequest<{ nodes: NodeView[] }>("/api/v1/nodes");
    const list = res.nodes || [];
    setNodes(list);
    if (!selectedId && list.length > 0) {
      setSelectedId(list[0].node.id);
      setCompareIds(list.slice(0, Math.min(3, list.length)).map((n) => n.node.id));
    }
  };

  useEffect(() => {
    void load();
  }, []);

  useEffect(() => {
    const ids = Array.from(new Set([selectedId, ...compareIds].filter(Boolean)));
    if (ids.length === 0) return;
    let cancelled = false;
    void Promise.all(
      ids.map((id) =>
        apiRequest<{ points: NodeHistoryPoint[] }>(`/api/v1/nodes/${encodeURIComponent(id)}/history?range=${range}`)
          .then((r) => [id, r.points || []] as const)
          .catch(() => [id, [] as NodeHistoryPoint[]] as const)
      )
    ).then((entries) => {
      if (cancelled) return;
      const next: Record<string, NodeHistoryPoint[]> = {};
      for (const [id, pts] of entries) next[id] = pts;
      setHistoryMap(next);
    });
    return () => {
      cancelled = true;
    };
  }, [selectedId, compareIds, range]);

  const toggleCompare = (id: string) => {
    setCompareIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : prev.length < 5 ? [...prev, id] : prev));
  };

  const selected = nodes.find((n) => n.node.id === selectedId) || nodes[0] || null;
  const chartSeries: QualitySeries[] = compareIds
    .map((id, idx) => {
      const nv = nodes.find((n) => n.node.id === id);
      if (!nv) return null;
      return {
        label: nv.node.name,
        color: SERIES_COLORS[idx % SERIES_COLORS.length],
        points: historyMap[id] || [],
      };
    })
    .filter((s): s is QualitySeries => s !== null);

  const openAddModal = () => {
    setEditingNodeId(null);
    setNName(""); setNRegion(""); setNHost(""); setNPort(15300);
    setNProto("yamabiko-tsubasa"); setNV6Primary(false); setNSharedV4(false);
    setNPinned(false); setNAgentEP(""); setNAgentTok(""); setNNotes("");
    setModalOpen(true);
  };

  const openEditModal = (nv: NodeView) => {
    const r = nv.node;
    setEditingNodeId(r.id);
    setNName(r.name); setNRegion(r.region || ""); setNHost(r.host); setNPort(r.port || 15300);
    setNProto(r.protocol || "yamabiko-tsubasa");
    setNV6Primary(Boolean(r.ipv6_primary)); setNSharedV4(Boolean(r.shared_ipv4));
    setNPinned(Boolean(r.pinned)); setNAgentEP(r.agent_endpoint || ""); setNAgentTok("");
    setNNotes(r.notes || "");
    setModalOpen(true);
  };

  const saveNode = async () => {
    if (!isAdmin) return;
    try {
      const body: Record<string, unknown> = {
        name: nName, region: nRegion, host: nHost, port: nPort, protocol: nProto,
        ipv6_primary: nV6Primary, shared_ipv4: nSharedV4, pinned: nPinned,
        agent_endpoint: nAgentEP, notes: nNotes,
      };
      if (nAgentTok) body.agent_token = nAgentTok;
      if (editingNodeId) {
        await apiRequest(`/api/v1/nodes/${encodeURIComponent(editingNodeId)}`, {
          method: "PATCH",
          body: JSON.stringify(body),
        });
        setMsg({ kind: "ok", text: `Updated node ${nName}.` });
      } else {
        await apiRequest("/api/v1/nodes", {
          method: "POST",
          body: JSON.stringify(body),
        });
        setMsg({ kind: "ok", text: "Node added dynamically." });
      }
      setModalOpen(false);
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Save failed" });
    }
  };

  const importConfig = async () => {
    try {
      const res = await apiRequest<{ imported_count: number; format: string }>("/api/v1/nodes/import-yamabiko", {
        method: "POST",
        body: JSON.stringify({ format: importFormat, content: tomlText, toml_content: tomlText }),
      });
      setImportOpen(false);
      setTomlText("");
      setMsg({ kind: "ok", text: `Imported ${res.imported_count} node(s) from ${res.format || importFormat} (credentials stripped).` });
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Import failed" });
    }
  };

  const genPairingToken = async () => {
    const res = await apiRequest<{ token: string; expires_at: string; note: string }>("/api/v1/nodes/pairing-token", {
      method: "POST",
      body: JSON.stringify({ label: "VPS Pairing" }),
    });
    setPairTok(res);
    setPairOpen(true);
  };

  const confirmSwitch = async () => {
    if (!switchTarget) return;
    const tgt = switchTarget;
    setSwitchTarget(null);
    try {
      const res = await apiRequest<{ decision: { new_conn_verified: boolean; old_conn_note: string } }>(
        `/api/v1/nodes/${encodeURIComponent(tgt.node.id)}/activate`,
        { method: "POST", body: JSON.stringify({ confirm: true }) }
      );
      setMsg({
        kind: "ok",
        text: `Switched to ${tgt.node.name} (new_conn_verified=${String(res.decision.new_conn_verified)}). ${res.decision.old_conn_note}`,
      });
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Switch failed" });
    }
  };

  const confirmDelete = async () => {
    if (!isAdmin || !deleteTarget) return;
    const id = deleteTarget.node.id;
    const name = deleteTarget.node.name;
    setDeleteTarget(null);
    try {
      await apiRequest(`/api/v1/nodes/${encodeURIComponent(id)}`, { method: "DELETE" });
      if (selectedId === id) setSelectedId("");
      setCompareIds((prev) => prev.filter((x) => x !== id));
      setMsg({ kind: "ok", text: `Removed node ${name}.` });
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Delete failed" });
    }
  };

  return (
    <div className="ll-page">
      <div className="ll-page-head">
        <div className="ll-row">
          <h1 className="ll-page-title">{t("nav.nodes")}</h1>
          <span className="ll-pill">{nodes.length} {t("nodes.registered")}</span>
        </div>
        {isAdmin && (
          <div className="ll-row">
            <button className="ll-btn" onClick={() => void genPairingToken()}><KeyRound size={13} /> {t("nodes.pairing")}</button>
            <button className="ll-btn" onClick={() => setImportOpen(true)}><FileCode2 size={13} /> {t("nodes.import")}</button>
            <button className="ll-btn ll-btn-primary" onClick={openAddModal}><Plus size={13} /> {t("nodes.add")}</button>
          </div>
        )}
      </div>

      {msg && <div className={`ll-banner ${msg.kind}`}>{msg.text}</div>}

      <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
        <div className="ll-table-wrap">
          <table className="ll-table">
            <thead>
              <tr>
                <th>Node</th>
                <th>Region / Stack</th>
                <th>Version</th>
                <th>Probe RTT / Loss</th>
                <th>7d Avail</th>
                <th>VPS CPU / Mem</th>
                <th>Score</th>
                <th>{t("common.actions")}</th>
              </tr>
            </thead>
            <tbody>
              {nodes.length === 0 && (
                <tr><td colSpan={8} className="ll-empty">{t("ov.noNodes")}</td></tr>
              )}
              {nodes.map((nv) => (
                <tr
                  key={nv.node.id}
                  className={selected?.node.id === nv.node.id ? "selected" : ""}
                  onClick={() => setSelectedId(nv.node.id)}
                  style={{ cursor: "pointer" }}
                >
                  <td>
                    <div className="ll-row" style={{ gap: 7 }}>
                      <span className={`ll-dot ${nv.node.role === "active" ? "blue" : nv.probe_stats.reachable.value ? "ok" : ""}`} />
                      <span className="mono" style={{ fontWeight: 650 }}>{nv.node.name}</span>
                      <span className={`ll-pill ${nv.node.role === "active" ? "blue" : ""}`}>{nv.node.role}</span>
                      {nv.node.pinned && <span className="ll-pill">pinned</span>}
                    </div>
                  </td>
                  <td>
                    <div>{nv.node.region || "—"}</div>
                    <div className="ll-row" style={{ gap: 4, marginTop: 2 }}>
                      {nv.node.ipv6_primary && <span className="ll-pill warn">IPv6-Primary</span>}
                      {nv.node.shared_ipv4 && <span className="ll-pill">Shared IPv4</span>}
                    </div>
                  </td>
                  <td className="mono">
                    {nv.node.version || "—"}
                    {nv.node.streams_mode && <span className="ll-pill ok" style={{ marginLeft: 5 }}>streams</span>}
                  </td>
                  <td className="mono">
                    <MetricCell metric={nv.probe_stats.rtt_ms} format={(v) => `${v.toFixed(1)} ms`} /> ·{" "}
                    <MetricCell metric={nv.probe_stats.loss_pct} format={(v) => `${v.toFixed(1)}%`} />
                  </td>
                  <td className="mono"><MetricCell metric={nv.probe_stats.availability_7d} format={(v) => `${v.toFixed(2)}%`} /></td>
                  <td className="mono">
                    <MetricCell metric={nv.server_stats.cpu_percent} format={(v) => `${v.toFixed(1)}%`} /> /{" "}
                    <MetricCell metric={nv.server_stats.memory_pct} format={(v) => `${v.toFixed(0)}%`} />
                  </td>
                  <td className="mono" style={{ fontWeight: 650 }}>{nv.probe_stats.health_score ?? "—"}</td>
                  <td onClick={(e) => e.stopPropagation()}>
                    <div className="ll-row">
                      {nv.node.role !== "active" && isAdmin && (
                        <button className="ll-btn" style={{ height: 26, padding: "0 8px" }} onClick={() => setSwitchTarget(nv)}>
                          <ArrowRightLeft size={12} /> Use
                        </button>
                      )}
                      {isAdmin && (
                        <button className="ll-icon-btn" title="Edit node" onClick={() => openEditModal(nv)}>
                          <Pencil size={13} />
                        </button>
                      )}
                      {isAdmin && nv.node.role !== "active" && (
                        <button className="ll-icon-btn" title="Delete node" onClick={() => setDeleteTarget(nv)}>
                          <Trash2 size={13} />
                        </button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {selected && (
        <div className="ll-stack">
          <div className="ll-bench-3">
            <div className="ll-bench-pane">
              <div className="ll-card-head">
                <h3 className="ll-card-title">{t("nodes.gwStats")}</h3>
                <span className="ll-small ll-muted mono">{selected.gateway_stats.source}</span>
              </div>
              <div className="ll-kv-list">
                <div className="ll-kv-row"><span className="ll-muted">RTT / Min RTT</span><span className="mono"><MetricCell metric={selected.gateway_stats.rtt_ms} format={(v) => `${v.toFixed(1)} ms`} /> / <MetricCell metric={selected.gateway_stats.min_rtt_ms} format={(v) => `${v.toFixed(1)} ms`} /></span></div>
                <div className="ll-kv-row"><span className="ll-muted">Packet Loss</span><span className="mono"><MetricCell metric={selected.gateway_stats.loss_pct} format={(v) => `${v.toFixed(2)}%`} /></span></div>
                <div className="ll-kv-row"><span className="ll-muted">Bottleneck BW</span><span className="mono"><MetricCell metric={selected.gateway_stats.btlbw_mbps} format={(v) => `${v.toFixed(1)} Mbps`} /></span></div>
                <div className="ll-kv-row"><span className="ll-muted">FEC Recovered</span><span className="mono"><MetricCell metric={selected.gateway_stats.recovered} format={(v) => v.toLocaleString()} /></span></div>
                <div className="ll-kv-row"><span className="ll-muted">Active Flows</span><span className="mono"><MetricCell metric={selected.gateway_stats.active_flows} /></span></div>
              </div>
            </div>

            <div className="ll-bench-pane">
              <div className="ll-card-head">
                <h3 className="ll-card-title">{t("nodes.vpsStats")}</h3>
                <span className="ll-small ll-muted mono">{selected.server_stats.source}</span>
              </div>
              <div className="ll-kv-list">
                <div className="ll-kv-row"><span className="ll-muted">Service</span><span className={`ll-pill ${selected.server_stats.service_state === "active" ? "ok" : ""}`}>{selected.server_stats.service_name || "tsubasa-tun"} · {selected.server_stats.service_state || "unknown"}</span></div>
                <div className="ll-kv-row"><span className="ll-muted">CPU / Load1</span><span className="mono"><MetricCell metric={selected.server_stats.cpu_percent} format={(v) => `${v.toFixed(1)}%`} /> / <MetricCell metric={selected.server_stats.load1} format={(v) => v.toFixed(2)} /></span></div>
                <div className="ll-kv-row"><span className="ll-muted">Memory / Disk</span><span className="mono"><MetricCell metric={selected.server_stats.memory_pct} format={(v) => `${v.toFixed(0)}%`} /> / <MetricCell metric={selected.server_stats.disk_pct} format={(v) => `${v.toFixed(0)}%`} /></span></div>
                <div className="ll-kv-row"><span className="ll-muted">NIC Rate</span><span className="mono"><MetricCell metric={selected.server_stats.nic_rx_bps} format={formatBps} /> / <MetricCell metric={selected.server_stats.nic_tx_bps} format={formatBps} /></span></div>
                <div className="ll-kv-row"><span className="ll-muted">Uptime</span><span className="mono"><MetricCell metric={selected.server_stats.uptime_sec} format={formatUptime} /></span></div>
              </div>
            </div>

            <div className="ll-bench-pane">
              <div className="ll-card-head">
                <h3 className="ll-card-title">{t("nodes.probeStats")}</h3>
                <span className="ll-small ll-muted mono">{selected.probe_stats.source}</span>
              </div>
              <div className="ll-kv-list">
                <div className="ll-kv-row"><span className="ll-muted">Reachable</span><span className={`ll-pill ${selected.probe_stats.reachable.value ? "ok" : ""}`}>{selected.probe_stats.reachable.value === null ? "—" : selected.probe_stats.reachable.value ? "Yes" : "No"}</span></div>
                <div className="ll-kv-row"><span className="ll-muted">Jitter</span><span className="mono"><MetricCell metric={selected.probe_stats.jitter_ms} format={(v) => `${v.toFixed(1)} ms`} /></span></div>
                <div className="ll-kv-row"><span className="ll-muted">24h / 7d Avail</span><span className="mono"><MetricCell metric={selected.probe_stats.availability_24h} format={(v) => `${v.toFixed(2)}%`} /> / <MetricCell metric={selected.probe_stats.availability_7d} format={(v) => `${v.toFixed(2)}%`} /></span></div>
                <div className="ll-kv-row"><span className="ll-muted">Egress IPv4</span><span className="mono ll-small"><MetricCell metric={selected.probe_stats.egress_ipv4} /></span></div>
                <div className="ll-kv-row"><span className="ll-muted">Egress IPv6</span><span className="mono ll-small"><MetricCell metric={selected.probe_stats.egress_ipv6} /></span></div>
              </div>
            </div>
          </div>

          <div className="ll-grid-2">
            <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
              <div className="ll-card-head" style={{ padding: "12px 16px", marginBottom: 0, borderBottom: "1px solid var(--ll-hairline)" }}>
                <h3 className="ll-card-title">{t("nodes.ledger")} — {selected.node.name}</h3>
                <span className="ll-small ll-muted">By basis</span>
              </div>
              {selected.ledger.length === 0 ? (
                <div className="ll-empty">No traffic ledger counters recorded yet for this node.</div>
              ) : (
                <table className="ll-table">
                  <thead>
                    <tr><th>Period</th><th>Basis</th><th>Upload</th><th>Download</th></tr>
                  </thead>
                  <tbody>
                    {selected.ledger.map((l, idx) => (
                      <tr key={idx}>
                        <td className="mono">{l.period}</td>
                        <td><span className="ll-pill mono">{l.measurement_basis}</span></td>
                        <td className="mono" style={{ color: "var(--ll-up)" }}><MetricCell metric={l.upload_bytes} format={formatBytes} /></td>
                        <td className="mono" style={{ color: "var(--ll-down)" }}><MetricCell metric={l.download_bytes} format={formatBytes} /></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>

            <div className="ll-card">
              <div className="ll-card-head" style={{ flexWrap: "wrap" }}>
                <h3 className="ll-card-title">{t("nodes.stabilityCompare")}</h3>
                <div className="ll-seg">
                  {(["24h", "7d", "30d"] as const).map((r) => (
                    <button key={r} className={`ll-seg-btn ${range === r ? "active" : ""}`} onClick={() => setRange(r)}>{r}</button>
                  ))}
                </div>
              </div>
              <div className="ll-row" style={{ gap: 6, marginBottom: 8, flexWrap: "wrap" }}>
                {nodes.map((nv) => {
                  const active = compareIds.includes(nv.node.id);
                  return (
                    <button
                      key={nv.node.id}
                      className={`ll-btn ${active ? "ll-btn-primary" : ""}`}
                      style={{ height: 23, padding: "0 8px", fontSize: 11, fontFamily: "var(--ll-font-mono)" }}
                      onClick={() => toggleCompare(nv.node.id)}
                    >
                      {active && <span style={{ width: 6, height: 6, borderRadius: "50%", background: SERIES_COLORS[compareIds.indexOf(nv.node.id) % SERIES_COLORS.length], display: "inline-block" }} />}
                      {nv.node.name}
                    </button>
                  );
                })}
              </div>
              <QualityChart
                series={chartSeries.length > 0 ? chartSeries : undefined}
                points={historyMap[selected.node.id] || []}
                field="rtt_ms"
                unit="ms"
                color="var(--ll-blue)"
                height={175}
              />
            </div>
          </div>
        </div>
      )}

      {modalOpen && (
        <div className="ll-modal-backdrop" onClick={() => setModalOpen(false)}>
          <div className="ll-modal" onClick={(e) => e.stopPropagation()}>
            <div className="ll-modal-head">{editingNodeId ? `Edit Node: ${nName}` : "Register VPS / Exit Node"}</div>
            <div className="ll-modal-body">
              <div className="ll-grid-2">
                <div className="ll-field"><label>Name</label><input className="ll-input" value={nName} onChange={(e) => setNName(e.target.value)} placeholder="e.g. fra-02" /></div>
                <div className="ll-field"><label>Region</label><input className="ll-input" value={nRegion} onChange={(e) => setNRegion(e.target.value)} placeholder="e.g. Frankfurt, DE" /></div>
              </div>
              <div className="ll-grid-2">
                <div className="ll-field"><label>Host / IP</label><input className="ll-input mono" value={nHost} onChange={(e) => setNHost(e.target.value)} placeholder="203.0.113.20 or IPv6" /></div>
                <div className="ll-field"><label>Port</label><input className="ll-input mono" type="number" value={nPort} onChange={(e) => setNPort(Number(e.target.value))} /></div>
              </div>
              <div className="ll-field">
                <label>Protocol Adapter</label>
                <select className="ll-select" value={nProto} onChange={(e) => setNProto(e.target.value)}>
                  <option value="yamabiko-tsubasa">yamabiko-tsubasa</option>
                  <option value="wireguard">wireguard</option>
                  <option value="mihomo">mihomo</option>
                  <option value="sing-box">sing-box</option>
                </select>
              </div>
              <div className="ll-grid-2">
                <div className="ll-field"><label>linklab-agent Endpoint (optional)</label><input className="ll-input mono" value={nAgentEP} onChange={(e) => setNAgentEP(e.target.value)} placeholder="https://203.0.113.20:8421" /></div>
                <div className="ll-field"><label>Agent Token (optional)</label><input className="ll-input mono" type="password" value={nAgentTok} onChange={(e) => setNAgentTok(e.target.value)} placeholder={editingNodeId ? "Leave blank to keep" : "Bearer token"} /></div>
              </div>
              <div className="ll-field"><label>Notes</label><input className="ll-input" value={nNotes} onChange={(e) => setNNotes(e.target.value)} placeholder="Optional operator note" /></div>
              <label className="ll-row ll-small"><input type="checkbox" checked={nV6Primary} onChange={(e) => setNV6Primary(e.target.checked)} /> IPv6-Primary node</label>
              <label className="ll-row ll-small"><input type="checkbox" checked={nSharedV4} onChange={(e) => setNSharedV4(e.target.checked)} /> Shared NAT IPv4 egress</label>
              <label className="ll-row ll-small"><input type="checkbox" checked={nPinned} onChange={(e) => setNPinned(e.target.checked)} /> Pin as primary (protect from marginal failover)</label>
            </div>
            <div className="ll-modal-foot">
              <button className="ll-btn" onClick={() => setModalOpen(false)}>{t("common.cancel")}</button>
              <button className="ll-btn ll-btn-primary" onClick={() => void saveNode()} disabled={!nName || !nHost}>{editingNodeId ? t("common.save") : t("nodes.add")}</button>
            </div>
          </div>
        </div>
      )}

      {importOpen && (
        <div className="ll-modal-backdrop" onClick={() => setImportOpen(false)}>
          <div className="ll-modal" onClick={(e) => e.stopPropagation()}>
            <div className="ll-modal-head">Import Protocol Configuration</div>
            <div className="ll-modal-body">
              <div className="ll-field">
                <label>Config Format</label>
                <div className="ll-seg">
                  {(["yamabiko", "wireguard", "mihomo", "sing-box"] as ImportFormat[]).map((f) => (
                    <button key={f} className={`ll-seg-btn ${importFormat === f ? "active" : ""}`} onClick={() => setImportFormat(f)}>{f}</button>
                  ))}
                </div>
              </div>
              <div className="ll-small ll-muted">Private keys, passwords, UUIDs, and via= credentials are stripped before saving.</div>
              <textarea className="ll-textarea" rows={7} value={tomlText} onChange={(e) => setTomlText(e.target.value)} placeholder={IMPORT_PLACEHOLDERS[importFormat]} />
            </div>
            <div className="ll-modal-foot">
              <button className="ll-btn" onClick={() => setImportOpen(false)}>{t("common.cancel")}</button>
              <button className="ll-btn ll-btn-primary" disabled={!tomlText.trim()} onClick={() => void importConfig()}>Import</button>
            </div>
          </div>
        </div>
      )}

      {pairOpen && pairTok && (
        <div className="ll-modal-backdrop" onClick={() => setPairOpen(false)}>
          <div className="ll-modal" onClick={(e) => e.stopPropagation()}>
            <div className="ll-modal-head">One-Time VPS Pairing Token</div>
            <div className="ll-modal-body">
              <div className="ll-small ll-muted">{pairTok.note}</div>
              <pre className="ll-code-log">{pairTok.token}</pre>
              <div className="ll-small ll-muted">Expires: {pairTok.expires_at}</div>
            </div>
            <div className="ll-modal-foot">
              <button className="ll-btn ll-btn-primary" onClick={() => setPairOpen(false)}>Done</button>
            </div>
          </div>
        </div>
      )}

      <ConfirmModal
        open={switchTarget !== null}
        title={`Switch active exit to ${switchTarget?.node.name}?`}
        description="LinkLab will execute a live switch via the protocol adapter and verify the active exit afterwards."
        impact={[
          `New connections will route through ${switchTarget?.node.name} (${switchTarget?.node.region}).`,
          "Existing TCP flows follow the protocol's drain behavior (no unverified zero-drop promises).",
        ]}
        onConfirm={() => void confirmSwitch()}
        onClose={() => setSwitchTarget(null)}
      />

      <ConfirmModal
        open={deleteTarget !== null}
        title={`Remove node ${deleteTarget?.node.name}?`}
        description="Removes this node from the LinkLab registry. Existing history/events remain preserved."
        danger
        onConfirm={() => void confirmDelete()}
        onClose={() => setDeleteTarget(null)}
      />
    </div>
  );
}
