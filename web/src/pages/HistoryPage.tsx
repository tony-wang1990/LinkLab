import { useEffect, useState } from "react";
import { Check, Download, Search, X } from "lucide-react";
import { apiRequest } from "../api";
import type { DeviceRecord, NodeView, TimelineEvent } from "../types";
import { formatRelativeTime } from "../format";

interface Props {
  isAdmin: boolean;
  t: (k: string) => string;
}

const CATEGORIES = ["", "device", "wireless", "wan", "failover", "update", "policy", "backup", "auth", "system"];

export function HistoryPage({ isAdmin, t }: Props) {
  const [events, setEvents] = useState<TimelineEvent[]>([]);
  const [devices, setDevices] = useState<DeviceRecord[]>([]);
  const [nodes, setNodes] = useState<NodeView[]>([]);
  const [cat, setCat] = useState("");
  const [sev, setSev] = useState("");
  const [since, setSince] = useState("");
  const [device, setDevice] = useState("");
  const [node, setNode] = useState("");
  const [q, setQ] = useState("");
  const [selected, setSelected] = useState<TimelineEvent | null>(null);

  const buildQuery = () => {
    const params = new URLSearchParams();
    if (cat) params.set("category", cat);
    if (sev) params.set("severity", sev);
    if (since) params.set("since", since);
    if (device) params.set("device", device);
    if (node) params.set("node", node);
    if (q) params.set("q", q);
    return params.toString();
  };

  const load = async () => {
    const qs = buildQuery();
    const res = await apiRequest<{ events: TimelineEvent[] }>(`/api/v1/events${qs ? `?${qs}` : ""}`);
    setEvents(res.events || []);
  };

  useEffect(() => {
    void Promise.all([
      apiRequest<{ devices: DeviceRecord[] }>("/api/v1/devices").then((r) => setDevices(r.devices || [])).catch(() => {}),
      apiRequest<{ nodes: NodeView[] }>("/api/v1/nodes").then((r) => setNodes(r.nodes || [])).catch(() => {}),
    ]);
  }, []);

  useEffect(() => {
    void load();
  }, [cat, sev, since, device, node, q]);

  const ack = async (id: number) => {
    await apiRequest(`/api/v1/events/${id}/ack`, { method: "POST" });
    await load();
  };

  const exportQS = buildQuery();

  return (
    <div className="ll-page">
      <div className="ll-page-head">
        <h1 className="ll-page-title">{t("nav.history")}</h1>
        {isAdmin && (
          <div className="ll-row">
            <a className="ll-btn" href={`/api/v1/events/export?format=json${exportQS ? `&${exportQS}` : ""}`} download>
              <Download size={13} /> Export JSON
            </a>
            <a className="ll-btn" href={`/api/v1/events/export?format=csv${exportQS ? `&${exportQS}` : ""}`} download>
              <Download size={13} /> Export CSV
            </a>
          </div>
        )}
      </div>

      <div className="ll-card ll-card-tight">
        <div className="ll-row-between" style={{ flexWrap: "wrap", gap: 8 }}>
          <div className="ll-row" style={{ flexWrap: "wrap", gap: 8 }}>
            <div style={{ position: "relative" }}>
              <Search size={13} style={{ position: "absolute", left: 9, top: 10, color: "var(--ll-ink-3)" }} />
              <input className="ll-input" style={{ paddingLeft: 28, width: 190 }} placeholder="Filter events…" value={q} onChange={(e) => setQ(e.target.value)} />
            </div>
            <select className="ll-select" value={since} onChange={(e) => setSince(e.target.value)}>
              <option value="">All Time</option>
              <option value="24h">Last 24h</option>
              <option value="7d">Last 7d</option>
              <option value="30d">Last 30d</option>
            </select>
            <select className="ll-select" value={cat} onChange={(e) => setCat(e.target.value)}>
              {CATEGORIES.map((c) => <option key={c || "all"} value={c}>{c ? c.toUpperCase() : "All Categories"}</option>)}
            </select>
            <select className="ll-select" value={sev} onChange={(e) => setSev(e.target.value)}>
              <option value="">All Severities</option>
              <option value="info">Info</option>
              <option value="warn">Warn</option>
              <option value="error">Error</option>
              <option value="critical">Critical</option>
            </select>
            {nodes.length > 0 && (
              <select className="ll-select" value={node} onChange={(e) => setNode(e.target.value)}>
                <option value="">All Nodes</option>
                {nodes.map((n) => <option key={n.node.id} value={n.node.id}>{n.node.name}</option>)}
              </select>
            )}
            {devices.length > 0 && (
              <select className="ll-select" value={device} onChange={(e) => setDevice(e.target.value)}>
                <option value="">All Devices</option>
                {devices.map((d) => <option key={d.mac} value={d.mac}>{d.alias || d.hostname || d.mac}</option>)}
              </select>
            )}
          </div>
          <span className="ll-small ll-muted mono">{events.length} event(s)</span>
        </div>
      </div>

      <div style={{ display: "grid", gridTemplateColumns: selected ? "minmax(0,1fr) 340px" : "1fr", gap: 16 }}>
        <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
          <div className="ll-table-wrap">
            <table className="ll-table">
              <thead>
                <tr><th>Time</th><th>Category</th><th>Event</th><th>Actor</th><th>Source</th><th></th></tr>
              </thead>
              <tbody>
                {events.length === 0 && <tr><td colSpan={6} className="ll-empty">No events match your filters.</td></tr>}
                {events.map((ev) => (
                  <tr key={ev.id} className={selected?.id === ev.id ? "selected" : ""} onClick={() => setSelected(ev)} style={{ cursor: "pointer" }}>
                    <td className="mono ll-small" style={{ whiteSpace: "nowrap" }}>{formatRelativeTime(ev.ts)}</td>
                    <td><span className="ll-pill mono">{ev.category}</span></td>
                    <td>
                      <div className="ll-row" style={{ gap: 6 }}>
                        <span className={`ll-dot ${ev.severity === "error" || ev.severity === "critical" ? "bad" : ev.severity === "warn" ? "warn" : "blue"}`} />
                        <span style={{ fontWeight: 600 }}>{ev.title}</span>
                      </div>
                      <div className="ll-small ll-muted">{ev.summary}</div>
                    </td>
                    <td className="mono ll-small">{ev.actor}</td>
                    <td className="mono ll-small ll-muted">{ev.source}</td>
                    <td onClick={(e) => e.stopPropagation()}>
                      {!ev.acked && isAdmin && (ev.severity === "warn" || ev.severity === "error" || ev.severity === "critical") && (
                        <button className="ll-btn" style={{ height: 24, padding: "0 8px" }} onClick={() => void ack(ev.id)}>
                          <Check size={11} /> Ack
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>

        {selected && (
          <div className="ll-card">
            <div className="ll-card-head">
              <h2 className="ll-card-title">Event Details #{selected.id}</h2>
              <div className="ll-row">
                <span className={`ll-pill ${selected.severity === "error" || selected.severity === "critical" ? "bad" : selected.severity === "warn" ? "warn" : "blue"}`}>{selected.severity}</span>
                <button className="ll-icon-btn" title="Close" onClick={() => setSelected(null)}><X size={15} /></button>
              </div>
            </div>
            <div className="ll-kv-list">
              <div className="ll-kv-row"><span className="ll-muted">Timestamp</span><span className="mono ll-small">{selected.ts}</span></div>
              <div className="ll-kv-row"><span className="ll-muted">Category</span><span className="mono">{selected.category}</span></div>
              <div className="ll-kv-row"><span className="ll-muted">Actor</span><span className="mono">{selected.actor}</span></div>
              <div className="ll-kv-row"><span className="ll-muted">Source</span><span className="mono">{selected.source}</span></div>
              {selected.device_mac && <div className="ll-kv-row"><span className="ll-muted">Device MAC</span><span className="mono">{selected.device_mac}</span></div>}
              {selected.node_id && <div className="ll-kv-row"><span className="ll-muted">Node ID</span><span className="mono">{selected.node_id}</span></div>}
            </div>
            <div className="ll-small" style={{ marginTop: 10 }}>{selected.summary}</div>
            {selected.details_json && <pre className="ll-code-log" style={{ marginTop: 10 }}>{selected.details_json}</pre>}
          </div>
        )}
      </div>
    </div>
  );
}
