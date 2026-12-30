import { useEffect, useState } from "react";
import { Activity, AlertTriangle, ArrowUpRight, Cpu, Globe, RefreshCw, Router, Server, ShieldAlert, Wifi } from "lucide-react";
import { apiRequest } from "../api";
import type { OverviewPayload, ThroughputPoint } from "../types";
import { BidirectionalChart } from "../components/BidirectionalChart";
import { MetricCell } from "../components/MetricCell";
import { formatBps, formatBytes, formatRelativeTime, formatUptime } from "../format";

interface Props {
  data: OverviewPayload | null;
  onNavigate: (page: string) => void;
  t: (k: string) => string;
}

const RANGES = ["15m", "1h", "24h", "7d", "30d"] as const;

export function OverviewPage({ data, onNavigate, t }: Props) {
  const [range, setRange] = useState<(typeof RANGES)[number]>("15m");
  const [rangePoints, setRangePoints] = useState<ThroughputPoint[] | null>(null);

  useEffect(() => {
    if (range === "15m") {
      setRangePoints(null);
      return;
    }
    let cancelled = false;
    void apiRequest<{ points: ThroughputPoint[] }>(`/api/v1/throughput?range=${range}`)
      .then((res) => {
        if (!cancelled) setRangePoints(res.points || []);
      })
      .catch(() => {
        if (!cancelled) setRangePoints([]);
      });
    return () => {
      cancelled = true;
    };
  }, [range]);

  if (!data) {
    return <div className="ll-empty">{t("common.loading")}</div>;
  }
  const { gateway, traffic, throughput, nodes, top_devices, aps, recent_events } = data;
  const chartPoints = range === "15m" ? throughput : rangePoints ?? throughput;
  const healthTone = gateway.health.grade === "healthy" ? "ok" : gateway.health.grade === "degraded" ? "warn" : gateway.health.grade === "critical" ? "bad" : "";

  const memPct =
    gateway.memory_used_mb.value !== null && gateway.memory_total_mb.value
      ? Math.round((gateway.memory_used_mb.value / gateway.memory_total_mb.value) * 100)
      : null;

  const wifiClients = top_devices.filter((d) => typeof d.rssi_dbm === "number");
  const visibleIfs = gateway.interfaces.filter((i) => i.role !== "loopback").slice(0, 6);

  return (
    <div className="ll-page">
      <div className="ll-page-head">
        <div className="ll-row">
          <h1 className="ll-page-title">{t("nav.overview")}</h1>
          <span className={`ll-pill ${healthTone}`}>
            <span className={`ll-dot ${healthTone}`} />
            {gateway.health.validity === "missing" ? t("common.initializing") : `${gateway.health.score}/100 · ${gateway.health.grade}`}
          </span>
        </div>
        <div className="ll-row">
          {data.updates_available > 0 && (
            <button className="ll-btn" onClick={() => onNavigate("updates")}>
              <RefreshCw size={13} />
              {data.updates_available} {t("ov.checkUpdates")}
            </button>
          )}
          <button className="ll-btn" onClick={() => onNavigate("diagnostics")}>
            <Activity size={13} />
            {t("ov.quickSwitch")}
          </button>
        </div>
      </div>

      {data.unread_alerts > 0 && (
        <div className="ll-banner warn">
          <span className="ll-row">
            <AlertTriangle size={14} />
            <span>
              <strong>{data.unread_alerts}</strong> {t("ov.unackedAlerts")} —{" "}
              {recent_events.find((e) => !e.acked && (e.severity === "warn" || e.severity === "error" || e.severity === "critical"))?.title || t("ov.recentAlerts")}
            </span>
          </span>
          <button className="ll-btn" style={{ height: 26 }} onClick={() => onNavigate("history")}>
            {t("common.inspect")}
            <ArrowUpRight size={12} />
          </button>
        </div>
      )}

      <div className="ll-overview-grid">
        {/* LEFT COLUMN: Gateway Hardware, Dynamic Port Strip SVG, WAN/Egress, Exits */}
        <div className="ll-stack">
          <div className="ll-card">
            <div className="ll-card-head">
              <h2 className="ll-card-title">
                <Router size={15} />
                {gateway.hostname || t("ov.gateway")}
              </h2>
              <span className="ll-small ll-muted mono">
                <MetricCell metric={gateway.uptime_sec} format={formatUptime} />
              </span>
            </div>
            <div className="ll-small ll-muted" style={{ marginBottom: 12 }}>
              {gateway.board_model} · {gateway.os_distro} ({gateway.arch})
            </div>

            {/* Dynamic Architectural Port Strip adapting to detected NICs */}
            {visibleIfs.length > 0 && (
              <div className="ll-port-strip" style={{ marginBottom: 14 }}>
                {visibleIfs.map((ifc) => {
                  const isFast = (ifc.speed_mbps || 0) >= 2500;
                  const isUp = ifc.oper_state === "up" || ifc.carrier;
                  const accent = isFast && isUp ? "var(--ll-port-25g)" : isUp ? "var(--ll-port-1g)" : "var(--ll-ink-off)";
                  return (
                    <div key={ifc.name} className={`ll-port-cell ${isFast && isUp ? "fast" : isUp ? "up" : ""}`} title={ifc.name}>
                      <div className="ll-port-cell-top">
                        <span className="mono ll-port-name">{ifc.name}</span>
                        <svg width="15" height="13" viewBox="0 0 16 14" aria-hidden="true" style={{ flexShrink: 0 }}>
                          <rect x="1" y="2" width="14" height="10" rx="2" fill="none" stroke={accent} strokeWidth="1.4" />
                          <rect x="5" y="1" width="6" height="2" rx="0.5" fill={accent} />
                          <circle cx="5" cy="7" r="0.9" fill={accent} />
                          <circle cx="8" cy="7" r="0.9" fill={accent} />
                          <circle cx="11" cy="7" r="0.9" fill={accent} />
                        </svg>
                      </div>
                      <span className="ll-small ll-muted mono">
                        {ifc.speed_mbps ? `${ifc.speed_mbps >= 1000 ? ifc.speed_mbps / 1000 + "G" : ifc.speed_mbps + "M"}` : ifc.role}
                      </span>
                    </div>
                  );
                })}
              </div>
            )}

            <div className="ll-kv-list">
              <div className="ll-kv-row"><span className="ll-muted">WAN IPv4</span><span className="mono"><MetricCell metric={gateway.wan_ipv4} /></span></div>
              <div className="ll-kv-row"><span className="ll-muted">WAN IPv6</span><span className="mono"><MetricCell metric={gateway.wan_ipv6} /></span></div>
              <div className="ll-kv-row"><span className="ll-muted">{t("ov.activeEgressV4")}</span><span className="mono"><MetricCell metric={gateway.egress_ipv4} /></span></div>
              <div className="ll-kv-row"><span className="ll-muted">{t("ov.activeEgressV6")}</span><span className="mono"><MetricCell metric={gateway.egress_ipv6} /></span></div>
              <div className="ll-kv-row">
                <span className="ll-muted"><Cpu size={12} style={{ verticalAlign: -2, marginRight: 4 }} />CPU / Temp</span>
                <span className="mono">
                  <MetricCell metric={gateway.cpu_percent} format={(v) => `${v.toFixed(1)}%`} /> ·{" "}
                  <MetricCell metric={gateway.temp_c} format={(v) => `${v.toFixed(1)}°C`} />
                </span>
              </div>
              <div className="ll-kv-row">
                <span className="ll-muted">{t("ov.memory")}</span>
                <span className="mono">
                  <MetricCell metric={gateway.memory_used_mb} format={(v) => `${v}`} /> /{" "}
                  <MetricCell metric={gateway.memory_total_mb} format={(v) => `${v} MB`} />
                  {memPct !== null ? ` (${memPct}%)` : ""}
                </span>
              </div>
              <div className="ll-kv-row">
                <span className="ll-muted">{t("ov.disk")}</span>
                <span className="mono">
                  <MetricCell metric={gateway.disk_used_gb} format={(v) => `${v.toFixed(1)}`} /> /{" "}
                  <MetricCell metric={gateway.disk_total_gb} format={(v) => `${v.toFixed(1)} GB`} />
                </span>
              </div>
              <div className="ll-kv-row">
                <span className="ll-muted">{t("ov.connections")}</span>
                <span className="mono"><MetricCell metric={gateway.active_connections} format={(v) => v.toLocaleString()} /></span>
              </div>
            </div>
          </div>

          <div className="ll-card">
            <div className="ll-card-head">
              <h2 className="ll-card-title"><Globe size={15} />{t("ov.activeExit")}</h2>
              <button className="ll-btn ll-btn-ghost" style={{ height: 24, padding: "0 6px" }} onClick={() => onNavigate("nodes")}>
                {t("common.all")} ({nodes.length}) <ArrowUpRight size={12} />
              </button>
            </div>
            {nodes.length === 0 ? (
              <div className="ll-small ll-muted">{t("ov.noNodes")}</div>
            ) : (
              <div className="ll-kv-list">
                {nodes.slice(0, 6).map((nv) => (
                  <div
                    className="ll-kv-row"
                    key={nv.node.id}
                    style={{ cursor: "pointer" }}
                    onClick={() => onNavigate("nodes")}
                  >
                    <div className="ll-row" style={{ gap: 7 }}>
                      <span className={`ll-dot ${nv.node.role === "active" ? "blue" : nv.probe_stats.reachable.value ? "ok" : ""}`} />
                      <span className="mono" style={{ fontWeight: nv.node.role === "active" ? 650 : 500 }}>{nv.node.name}</span>
                      <span className="ll-small ll-muted">{nv.node.region}</span>
                      {nv.node.ipv6_primary && <span className="ll-pill">IPv6</span>}
                    </div>
                    <span className="mono ll-small">
                      <MetricCell metric={nv.probe_stats.rtt_ms} format={(v) => `${v.toFixed(0)}ms`} />
                    </span>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>

        {/* RIGHT COLUMN: Live Throughput + Range Selector, KPIs, AP + RSSI Strip, Events, Top Devices */}
        <div className="ll-stack">
          <div className="ll-card">
            <div className="ll-card-head" style={{ flexWrap: "wrap", gap: 10 }}>
              <div className="ll-row" style={{ gap: 12 }}>
                <h2 className="ll-card-title">{t("ov.throughput")}</h2>
                <span className="mono ll-small" style={{ color: "var(--ll-up)" }}>
                  ↑ <MetricCell metric={gateway.wan_tx_bps} format={formatBps} />
                </span>
                <span className="mono ll-small" style={{ color: "var(--ll-down)" }}>
                  ↓ <MetricCell metric={gateway.wan_rx_bps} format={formatBps} />
                </span>
              </div>
              <div className="ll-row" style={{ gap: 10 }}>
                <div className="ll-seg">
                  {RANGES.map((r) => (
                    <button key={r} className={`ll-seg-btn ${range === r ? "active" : ""}`} style={{ height: 22, padding: "0 7px", fontSize: 11 }} onClick={() => setRange(r)}>
                      {r}
                    </button>
                  ))}
                </div>
                <span className="ll-small ll-muted mono">
                  {t("ov.peak")} ↓ <MetricCell metric={traffic.peak_rx_bps} format={formatBps} />
                </span>
              </div>
            </div>
            <BidirectionalChart
              points={chartPoints}
              height={200}
              uploadLabel={t("ov.upload")}
              downloadLabel={t("ov.download")}
            />
          </div>

          <div className="ll-grid-4">
            <div className="ll-card ll-card-tight">
              <div className="ll-kpi-label">{t("ov.today")}</div>
              <div className="ll-kpi-value">
                <MetricCell metric={traffic.today_rx_bytes} format={(v) => formatBytes(v + (traffic.today_tx_bytes.value || 0))} />
              </div>
              <div className="ll-small ll-muted mono">
                ↓ <MetricCell metric={traffic.today_rx_bytes} format={formatBytes} /> · ↑ <MetricCell metric={traffic.today_tx_bytes} format={formatBytes} />
              </div>
            </div>
            <div className="ll-card ll-card-tight">
              <div className="ll-kpi-label">{t("ov.week")}</div>
              <div className="ll-kpi-value">
                <MetricCell metric={traffic.week_rx_bytes} format={(v) => formatBytes(v + (traffic.week_tx_bytes.value || 0))} />
              </div>
              <div className="ll-small ll-muted mono">
                ↓ <MetricCell metric={traffic.week_rx_bytes} format={formatBytes} />
              </div>
            </div>
            <div className="ll-card ll-card-tight">
              <div className="ll-kpi-label">{t("ov.month")}</div>
              <div className="ll-kpi-value">
                <MetricCell metric={traffic.month_rx_bytes} format={(v) => formatBytes(v + (traffic.month_tx_bytes.value || 0))} />
              </div>
              <div className="ll-small ll-muted mono">
                {data.online_devices}/{data.total_devices} {t("common.clientsOnline")}
              </div>
            </div>
            <div className="ll-card ll-card-tight">
              <div className="ll-kpi-label">{t("ov.standbys")}</div>
              <div className="ll-kpi-value">{data.healthy_standbys}</div>
              <div className="ll-small ll-muted">
                {t("common.active")}: <span className="mono">{data.active_exit_name || "—"}</span>
              </div>
            </div>
          </div>

          <div className="ll-grid-2">
            <div className="ll-card">
              <div className="ll-card-head">
                <h2 className="ll-card-title"><Wifi size={15} />{t("ov.wireless")}</h2>
                <button className="ll-btn ll-btn-ghost" style={{ height: 24, padding: "0 6px" }} onClick={() => onNavigate("devices")}>
                  {t("ov.clients")} <ArrowUpRight size={12} />
                </button>
              </div>
              {aps.length === 0 ? (
                <div className="ll-small ll-muted">{t("ov.noAPs")}</div>
              ) : (
                <div className="ll-kv-list">
                  {aps.map((ap) => (
                    <div key={ap.id} className="ll-kv-row" style={{ flexDirection: "column", alignItems: "flex-start", gap: 4 }}>
                      <div className="ll-row-between" style={{ width: "100%" }}>
                        <span style={{ fontWeight: 600 }}>{ap.name}</span>
                        <span className={`ll-pill ${ap.status === "online" ? "ok" : ap.status === "unsupported" ? "" : "warn"}`}>
                          {ap.status}
                        </span>
                      </div>
                      <div className="ll-small ll-muted">
                        {ap.reason
                          ? ap.reason
                          : (ap.radios || []).map((r) => `${r.band} CH${r.channel}/${r.width_mhz}MHz (${r.clients_count})`).join(" · ")}
                      </div>
                    </div>
                  ))}
                </div>
              )}

              {/* Wireless Signal Density Strip rendered ONLY when real/demo Wi-Fi RSSI exists */}
              {wifiClients.length > 0 && (
                <div style={{ marginTop: 14, paddingTop: 10, borderTop: "1px solid var(--ll-hairline)" }}>
                  <div className="ll-row-between" style={{ marginBottom: 8 }}>
                    <span className="ll-small" style={{ fontWeight: 600 }}>{t("ov.rssiDensity")}</span>
                    <span className="ll-small ll-muted mono">{wifiClients.length} Wi-Fi</span>
                  </div>
                  <div style={{ position: "relative", height: 18, display: "flex", alignItems: "center" }}>
                    <div style={{ width: "100%", height: 5, borderRadius: 99, background: "linear-gradient(90deg, var(--ll-red) 0%, var(--ll-amber) 35%, var(--ll-green) 70%)" }} />
                    {wifiClients.map((d) => {
                      const rssi = Math.max(-90, Math.min(-30, d.rssi_dbm ?? -60));
                      const pct = ((rssi + 90) / 60) * 100;
                      const dotColor = rssi >= -60 ? "var(--ll-green)" : rssi >= -72 ? "var(--ll-amber)" : "var(--ll-red)";
                      return (
                        <span
                          key={d.mac}
                          title={`${d.alias || d.hostname || d.mac}: ${rssi} dBm`}
                          style={{
                            position: "absolute",
                            left: `calc(${pct}% - 5px)`,
                            width: 10,
                            height: 10,
                            borderRadius: "50%",
                            background: "var(--ll-surface)",
                            border: `2px solid ${dotColor}`,
                          }}
                        />
                      );
                    })}
                  </div>
                  <div className="ll-row-between mono" style={{ fontSize: 10, color: "var(--ll-ink-3)", marginTop: 2 }}>
                    <span>-90</span><span>-75</span><span>-60</span><span>-45</span><span>-30 dBm</span>
                  </div>
                </div>
              )}
            </div>

            <div className="ll-card">
              <div className="ll-card-head">
                <h2 className="ll-card-title"><ShieldAlert size={15} />{t("ov.recentAlerts")}</h2>
                <button className="ll-btn ll-btn-ghost" style={{ height: 24, padding: "0 6px" }} onClick={() => onNavigate("history")}>
                  {t("ov.timeline")} <ArrowUpRight size={12} />
                </button>
              </div>
              {recent_events.length === 0 ? (
                <div className="ll-small ll-muted">{t("ov.noEvents")}</div>
              ) : (
                <div className="ll-kv-list">
                  {recent_events.slice(0, 5).map((ev) => (
                    <div key={ev.id} className="ll-kv-row" style={{ alignItems: "flex-start", cursor: "pointer" }} onClick={() => onNavigate("history")}>
                      <div style={{ minWidth: 0 }}>
                        <div className="ll-row" style={{ gap: 6 }}>
                          <span className={`ll-dot ${ev.severity === "error" || ev.severity === "critical" ? "bad" : ev.severity === "warn" ? "warn" : "blue"}`} />
                          <span style={{ fontWeight: 550 }}>{ev.title}</span>
                        </div>
                        <div className="ll-small ll-muted" style={{ marginLeft: 13 }}>{ev.summary.slice(0, 74)}{ev.summary.length > 74 ? "…" : ""}</div>
                      </div>
                      <span className="ll-small ll-muted mono" style={{ whiteSpace: "nowrap" }}>{formatRelativeTime(ev.ts)}</span>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>

          <div className="ll-card">
            <div className="ll-card-head">
              <h2 className="ll-card-title"><Server size={15} />{t("ov.topDevices")}</h2>
              <button className="ll-btn ll-btn-ghost" style={{ height: 24, padding: "0 6px" }} onClick={() => onNavigate("devices")}>
                {t("common.all")} {data.total_devices} <ArrowUpRight size={12} />
              </button>
            </div>
            {top_devices.length === 0 ? (
              <div className="ll-small ll-muted">{t("ov.noDevices")}</div>
            ) : (
              <div className="ll-table-wrap">
                <table className="ll-table">
                  <thead>
                    <tr>
                      <th>{t("ov.device")}</th>
                      <th>IP</th>
                      <th>{t("ov.connection")}</th>
                      <th>{t("ov.liveRate")}</th>
                      <th>{t("ov.today")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {top_devices.map((d) => (
                      <tr key={d.mac} style={{ cursor: "pointer" }} onClick={() => onNavigate("devices")}>
                        <td>
                          <div className="ll-row" style={{ gap: 6 }}>
                            <span className={`ll-dot ${d.online ? "ok" : ""}`} />
                            <span style={{ fontWeight: 550 }}>{d.alias || d.hostname || d.mac}</span>
                            {d.control.paused && <span className="ll-pill bad">{t("common.paused")}</span>}
                          </div>
                        </td>
                        <td className="mono">{d.ip || "—"}</td>
                        <td>
                          {d.conn_type}
                          {d.rssi_dbm !== undefined && <span className="ll-muted mono"> · {d.rssi_dbm} dBm</span>}
                        </td>
                        <td className="mono ll-small">
                          <span style={{ color: "var(--ll-up)" }}>↑ <MetricCell metric={d.live_tx_bps} format={formatBps} /></span>{" "}
                          <span style={{ color: "var(--ll-down)" }}>↓ <MetricCell metric={d.live_rx_bps} format={formatBps} /></span>
                        </td>
                        <td className="mono">
                          <MetricCell metric={d.today_rx_bytes} format={(v) => formatBytes(v + (d.today_tx_bytes.value || 0))} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
