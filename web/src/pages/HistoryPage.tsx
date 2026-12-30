import { useEffect, useState } from "react";
import { Check, Download, Search } from "lucide-react";
import { apiRequest } from "../api";
import type { TimelineEvent } from "../types";
import { formatRelativeTime } from "../format";

interface Props {
  isAdmin: boolean;
  t: (k: string) => string;
}

const CATEGORIES = ["", "device", "wireless", "wan", "failover", "update", "policy", "backup", "auth", "system"];

export function HistoryPage({ isAdmin, t }: Props) {
  const [events, setEvents] = useState<TimelineEvent[]>([]);
  const [cat, setCat] = useState("");
  const [sev, setSev] = useState("");
  const [q, setQ] = useState("");
  const [selected, setSelected] = useState<TimelineEvent | null>(null);

  const load = async () => {
    const params = new URLSearchParams();
    if (cat) params.set("category", cat);
    if (sev) params.set("severity", sev);
    if (q) params.set("q", q);
    const res = await apiRequest<{ events: TimelineEvent[] }>(`/api/v1/events?${params.toString()}`);
    setEvents(res.events || []);
  };

  useEffect(() => {
    void load();
  }, [cat, sev, q]);

  const ack = async (id: number) => {
    await apiRequest(`/api/v1/events/${id}/ack`, { method: "POST" });
    await load();
  };

  return (
    <div className="ll-page">
      <div className="ll-page-head">
        <h1 className="ll-page-title">{t("nav.history")}</h1>
        {isAdmin && (
          <div className="ll-row">
            <a className="ll-btn" href="/api/v1/events/export?format=json" download>
              <Download size={13} /> Export JSON
            </a>
            <a className="ll-btn" href="/api/v1/events/export?format=csv" download>
              <Download size={13} /> Export CSV
            </a>
          </div>
        )}
      </div>

      <div className="ll-card ll-card-tight">
        <div className="ll-row-between">
          <div className="ll-row">
            <div style={{ position: "relative" }}>
              <Search size={13} style={{ position: "absolute", left: 9, top: 10, color: "var(--ll-ink-3)" }} />
              <input className="ll-input" style={{ paddingLeft: 28, width: 220 }} placeholder="Filter events…" value={q} onChange={(e) => setQ(e.target.value)} />
            </div>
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
              <span className={`ll-pill ${selected.severity === "error" || selected.severity === "critical" ? "bad" : selected.severity === "warn" ? "warn" : "blue"}`}>{selected.severity}</span>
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
