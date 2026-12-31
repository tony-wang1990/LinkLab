import { useEffect, useState } from "react";
import { Activity, ArrowUpRight, RefreshCw } from "lucide-react";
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

  const cpuPct = gateway.cpu_percent.value;
  const memPct =
    gateway.memory_used_mb.value !== null && gateway.memory_total_mb.value
      ? Math.round((gateway.memory_used_mb.value / gateway.memory_total_mb.value) * 100)
      : null;
  const diskPct =
    gateway.disk_used_gb.value !== null && gateway.disk_total_gb.value
      ? Math.round((gateway.disk_used_gb.value / gateway.disk_total_gb.value) * 100)
      : null;
  const tempC = gateway.temp_c.value;
  const tempPct = tempC !== null ? Math.max(0, Math.min(100, Math.round((tempC / 85) * 100))) : null;

  const meterTone = (pct: number | null, warnAt = 75, badAt = 90) =>
    pct === null ? "" : pct >= badAt ? "bad" : pct >= warnAt ? "warn" : "";

  const wifiClients = top_devices.filter((d) => typeof d.rssi_dbm === "number");
  const visibleIfs = gateway.interfaces.filter((i) => i.role !== "loopback").slice(0, 6);
  const topAlert = recent_events.find((e) => !e.acked && (e.severity === "warn" || e.severity === "error" || e.severity === "critical"));

  return (
    <div className="ll-page">
      <div className="ll-page-head">
        <h1 className="ll-page-title">{t("nav.overview")}</h1>
        <div className="ll-row" style={{ gap: 10 }}>
          <span className="ll-health-inline mono">
            <span className={`ll-dot ${healthTone}`} />
            {gateway.health.validity === "missing" ? t("common.initializing") : `${gateway.health.score}/100 · ${gateway.health.grade}`}
          </span>
          {data.updates_available > 0 && (
            <button className="ll-btn" onClick={() => onNavigate("updates")}>
              <RefreshCw size={12} />
              {data.updates_available} {t("ov.checkUpdates")}
            </button>
          )}
          <button className="ll-btn ll-btn-primary" onClick={() => onNavigate("diagnostics")}>
            <Activity size={12} />
            {t("ov.quickSwitch")}
          </button>
        </div>
      </div>

      {data.unread_alerts > 0 && (
        <div className="ll-banner warn">
          <span className="ll-row" style={{ gap: 8, flexWrap: "nowrap", alignItems: "flex-start", minWidth: 0 }}>
            <span className="ll-dot warn" style={{ flexShrink: 0, marginTop: 5 }} />
            <span style={{ minWidth: 0 }}>
              <strong>{data.unread_alerts}</strong> {t("ov.unackedAlerts")} —{" "}
              <span className="ll-muted">{topAlert?.title || t("ov.recentAlerts")}</span>
            </span>
          </span>
          <button className="ll-btn" style={{ height: 24, padding: "0 8px", fontSize: 11, flexShrink: 0 }} onClick={() => onNavigate("history")}>
            {t("common.inspect")}
            <ArrowUpRight size={11} />
          </button>
        </div>
      )}

      <div className="ll-overview-grid">
        {/* LEFT COLUMN: Anodized Gateway Chassis Card + Exit Fleet */}
        <div className="ll-stack">
          <div className="ll-card">
            <div className="ll-card-head" style={{ marginBottom: 4 }}>
              <h2 className="ll-card-title mono">{gateway.hostname || t("ov.gateway")}</h2>
              <span className="ll-small ll-muted mono">
                <MetricCell metric={gateway.uptime_sec} format={formatUptime} />
              </span>
            </div>
            <div className="ll-small ll-muted" style={{ marginBottom: 12 }}>
              {gateway.board_model} · {gateway.os_distro} ({gateway.arch})
            </div>

            {/* Anodized Dark Hardware Faceplate */}
            {visibleIfs.length > 0 && (
              <div className="ll-chassis">
                <div className="ll-chassis-top">
                  <span>LINKLAB I/O</span>
                  <span>{visibleIfs.length} {visibleIfs.length === 1 ? "IF" : "IFS"}</span>
                </div>
                <div className="ll-chassis-ports">
                  {visibleIfs.map((ifc) => {
                    const isFast = (ifc.speed_mbps || 0) >= 2500;
                    const isUp = ifc.oper_state === "up" || ifc.carrier;
                    const ledClass = isFast && isUp ? "fast" : isUp ? "up" : "";
                    const strokeCol = isFast && isUp ? "var(--ll-port-25g)" : isUp ? "var(--ll-port-1g)" : "rgba(255,255,255,0.22)";
                    return (
                      <div key={ifc.name} className="ll-rj45" title={`${ifc.name} (${ifc.oper_state})`}>
                        <div className="ll-rj45-leds">
                          <span className={`ll-led ${ledClass}`} />
                          <span className="ll-rj45-speed">
                            {ifc.speed_mbps ? `${ifc.speed_mbps >= 1000 ? ifc.speed_mbps / 1000 + "G" : ifc.speed_mbps + "M"}` : ifc.role.slice(0, 3)}
                          </span>
                        </div>
                        <svg width="20" height="16" viewBox="0 0 20 16" aria-hidden="true">
                          <rect x="2" y="3" width="16" height="11" rx="1.5" fill="rgba(0,0,0,0.35)" stroke={strokeCol} strokeWidth="1.2" />
                          <rect x="6" y="1.2" width="8" height="2" rx="0.5" fill={strokeCol} />
                          <line x1="6" y1="11.5" x2="6" y2="8.5" stroke={strokeCol} strokeWidth="1" />
                          <line x1="8.7" y1="11.5" x2="8.7" y2="8.5" stroke={strokeCol} strokeWidth="1" />
                          <line x1="11.3" y1="11.5" x2="11.3" y2="8.5" stroke={strokeCol} strokeWidth="1" />
                          <line x1="14" y1="11.5" x2="14" y2="8.5" stroke={strokeCol} strokeWidth="1" />
                        </svg>
                        <span className="ll-rj45-name">{ifc.name}</span>
                      </div>
                    );
                  })}
                </div>
              </div>
            )}

            {/* 2px Hardware Utilization Meters */}
            <div className="ll-meter-grid">
              <div className="ll-meter-item">
                <div className="ll-meter-head">
                  <span className="ll-muted">CPU</span>
                  <span className="mono"><MetricCell metric={gateway.cpu_percent} format={(v) => `${v.toFixed(1)}%`} /></span>
                </div>
                <div className="ll-meter-track">
                  <div className={`ll-meter-fill ${meterTone(cpuPct)}`} style={{ width: `${cpuPct !== null ? Math.min(100, cpuPct) : 0}%` }} />
                </div>
              </div>
              <div className="ll-meter-item">
                <div className="ll-meter-head">
                  <span className="ll-muted">{t("ov.memory")}</span>
                  <span className="mono">{memPct !== null ? `${memPct}%` : "—"}</span>
                </div>
                <div className="ll-meter-track">
                  <div className={`ll-meter-fill ${meterTone(memPct)}`} style={{ width: `${memPct ?? 0}%` }} />
                </div>
              </div>
              <div className="ll-meter-item">
                <div className="ll-meter-head">
                  <span className="ll-muted">{t("ov.disk")}</span>
                  <span className="mono">{diskPct !== null ? `${diskPct}%` : "—"}</span>
                </div>
                <div className="ll-meter-track">
                  <div className={`ll-meter-fill ${meterTone(diskPct, 80, 92)}`} style={{ width: `${diskPct ?? 0}%` }} />
                </div>
              </div>
              <div className="ll-meter-item">
                <div className="ll-meter-head">
                  <span className="ll-muted">{t("ov.temp")}</span>
                  <span className="mono"><MetricCell metric={gateway.temp_c} format={(v) => `${v.toFixed(1)}°C`} /></span>
                </div>
                <div className="ll-meter-track">
                  <div className={`ll-meter-fill ${meterTone(tempPct, 72, 86)}`} style={{ width: `${tempPct ?? 0}%` }} />
                </div>
              </div>
            </div>

            <div className="ll-kv-list" style={{ marginTop: 6 }}>
              <div className="ll-kv-row"><span className="ll-muted">WAN IPv4</span><span className="mono"><MetricCell metric={gateway.wan_ipv4} /></span></div>
              <div className="ll-kv-row"><span className="ll-muted">WAN IPv6</span><span className="mono"><MetricCell metric={gateway.wan_ipv6} /></span></div>
              <div className="ll-kv-row"><span className="ll-muted">{t("ov.activeEgressV4")}</span><span className="mono"><MetricCell metric={gateway.egress_ipv4} /></span></div>
              <div className="ll-kv-row"><span className="ll-muted">{t("ov.activeEgressV6")}</span><span className="mono"><MetricCell metric={gateway.egress_ipv6} /></span></div>
              <div className="ll-kv-row">
                <span className="ll-muted">{t("ov.memory")} / {t("ov.disk")}</span>
                <span className="mono ll-small">
                  <MetricCell metric={gateway.memory_used_mb} format={(v) => `${v}`} />/<MetricCell metric={gateway.memory_total_mb} format={(v) => `${v}M`} /> ·{" "}
                  <MetricCell metric={gateway.disk_used_gb} format={(v) => `${v.toFixed(1)}`} />/<MetricCell metric={gateway.disk_total_gb} format={(v) => `${v.toFixed(0)}G`} />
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
              <h2 className="ll-card-title">{t("ov.activeExit")}</h2>
              <button className="ll-btn ll-btn-ghost" style={{ height: 22, padding: "0 6px", fontSize: 11 }} onClick={() => onNavigate("nodes")}>
                {t("common.all")} ({nodes.length}) <ArrowUpRight size={11} />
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
                    <div className="ll-row" style={{ gap: 8, minWidth: 0 }}>
                      <span className={`ll-dot ${nv.node.role === "active" ? "blue" : nv.probe_stats.reachable.value ? "ok" : ""}`} />
                      <span className="mono" style={{ fontWeight: nv.node.role === "active" ? 650 : 500 }}>{nv.node.name}</span>
                      <span className="ll-small ll-muted">{nv.node.region}</span>
                      {nv.node.ipv6_primary && <span className="ll-pill">IPv6</span>}
                    </div>
                    <span className="mono ll-small" style={{ color: nv.node.role === "active" ? "var(--ll-ink)" : "var(--ll-ink-2)" }}>
                      <MetricCell metric={nv.probe_stats.rtt_ms} format={(v) => `${v.toFixed(0)} ms`} />
                    </span>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>

        {/* RIGHT COLUMN: Smooth Dual-Area Chart, Unified Metric Rail, Wireless & Events, Top Devices */}
        <div className="ll-stack">
          <div className="ll-card">
            <div className="ll-card-head" style={{ flexWrap: "wrap", gap: 10 }}>
              <div className="ll-row" style={{ gap: 16 }}>
                <h2 className="ll-card-title">{t("ov.throughput")}</h2>
                <span className="mono" style={{ fontSize: 12, fontWeight: 600, color: "var(--ll-down)" }}>
                  ↓ <MetricCell metric={gateway.wan_rx_bps} format={formatBps} />
                </span>
                <span className="mono" style={{ fontSize: 12, fontWeight: 600, color: "var(--ll-up)" }}>
                  ↑ <MetricCell metric={gateway.wan_tx_bps} format={formatBps} />
                </span>
              </div>
              <div className="ll-row" style={{ gap: 10 }}>
                <span className="ll-small ll-muted mono">
                  {t("ov.peak")} ↓ <MetricCell metric={traffic.peak_rx_bps} format={formatBps} />
                </span>
                <div className="ll-seg">
                  {RANGES.map((r) => (
                    <button key={r} className={`ll-seg-btn ${range === r ? "active" : ""}`} style={{ height: 22, padding: "0 7px", fontSize: 11 }} onClick={() => setRange(r)}>
                      {r}
                    </button>
                  ))}
                </div>
              </div>
            </div>
            <BidirectionalChart
              points={chartPoints}
              height={212}
              uploadLabel={t("ov.upload")}
              downloadLabel={t("ov.download")}
            />
          </div>

          {/* Unified Architectural 4-Column Metric Rail */}
          <div className="ll-metric-rail">
            <div className="ll-metric-cell">
              <div className="ll-kpi-label">{t("ov.today")}</div>
              <div className="ll-kpi-value">
                <MetricCell metric={traffic.today_rx_bytes} format={(v) => formatBytes(v + (traffic.today_tx_bytes.value || 0))} />
              </div>
              <div className="ll-kpi-sub">
                ↓ <MetricCell metric={traffic.today_rx_bytes} format={formatBytes} /> · ↑ <MetricCell metric={traffic.today_tx_bytes} format={formatBytes} />
              </div>
            </div>
            <div className="ll-metric-cell">
              <div className="ll-kpi-label">{t("ov.week")}</div>
              <div className="ll-kpi-value">
                <MetricCell metric={traffic.week_rx_bytes} format={(v) => formatBytes(v + (traffic.week_tx_bytes.value || 0))} />
              </div>
              <div className="ll-kpi-sub">
                ↓ <MetricCell metric={traffic.week_rx_bytes} format={formatBytes} />
              </div>
            </div>
            <div className="ll-metric-cell">
              <div className="ll-kpi-label">{t("ov.month")}</div>
              <div className="ll-kpi-value">
                <MetricCell metric={traffic.month_rx_bytes} format={(v) => formatBytes(v + (traffic.month_tx_bytes.value || 0))} />
              </div>
              <div className="ll-kpi-sub">
                {data.online_devices}/{data.total_devices} {t("common.clientsOnline")}
              </div>
            </div>
            <div className="ll-metric-cell">
              <div className="ll-kpi-label">{t("ov.standbys")}</div>
              <div className="ll-kpi-value">{data.healthy_standbys}</div>
              <div className="ll-kpi-sub">
                {t("common.active")}: {data.active_exit_name || "—"}
              </div>
            </div>
          </div>

          <div className="ll-grid-2">
            <div className="ll-card">
              <div className="ll-card-head">
                <h2 className="ll-card-title">{t("ov.wireless")}</h2>
                <button className="ll-btn ll-btn-ghost" style={{ height: 22, padding: "0 6px", fontSize: 11 }} onClick={() => onNavigate("devices")}>
                  {t("ov.clients")} <ArrowUpRight size={11} />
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
                      <div className="ll-small ll-muted mono">
                        {ap.reason
                          ? ap.reason
                          : (ap.radios || []).map((r) => `${r.band} CH${r.channel}/${r.width_mhz}MHz (${r.clients_count})`).join(" · ")}
                      </div>
                    </div>
                  ))}
                </div>
              )}

              {wifiClients.length > 0 && (
                <div style={{ marginTop: 14, paddingTop: 10, borderTop: "1px solid var(--ll-hairline)" }}>
                  <div className="ll-row-between" style={{ marginBottom: 8 }}>
                    <span className="ll-small" style={{ fontWeight: 600 }}>{t("ov.rssiDensity")}</span>
                    <span className="ll-small ll-muted mono">{wifiClients.length} Wi-Fi</span>
                  </div>
                  <div style={{ position: "relative", height: 16, display: "flex", alignItems: "center" }}>
                    <div style={{ width: "100%", height: 3, borderRadius: 2, background: "linear-gradient(90deg, var(--ll-red) 0%, var(--ll-amber) 38%, var(--ll-green) 76%)" }} />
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
                            left: `calc(${pct}% - 4px)`,
                            width: 8,
                            height: 8,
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
                <h2 className="ll-card-title">{t("ov.recentAlerts")}</h2>
                <button className="ll-btn ll-btn-ghost" style={{ height: 22, padding: "0 6px", fontSize: 11 }} onClick={() => onNavigate("history")}>
                  {t("ov.timeline")} <ArrowUpRight size={11} />
                </button>
              </div>
              {recent_events.length === 0 ? (
                <div className="ll-small ll-muted">{t("ov.noEvents")}</div>
              ) : (
                <div className="ll-kv-list">
                  {recent_events.slice(0, 5).map((ev) => (
                    <div key={ev.id} className="ll-kv-row" style={{ alignItems: "flex-start", cursor: "pointer" }} onClick={() => onNavigate("history")}>
                      <div style={{ minWidth: 0 }}>
                        <div className="ll-row" style={{ gap: 7 }}>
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

          <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
            <div className="ll-card-head" style={{ padding: "12px 16px", marginBottom: 0, borderBottom: "1px solid var(--ll-hairline)" }}>
              <h2 className="ll-card-title">{t("ov.topDevices")}</h2>
              <button className="ll-btn ll-btn-ghost" style={{ height: 22, padding: "0 6px", fontSize: 11 }} onClick={() => onNavigate("devices")}>
                {t("common.all")} {data.total_devices} <ArrowUpRight size={11} />
              </button>
            </div>
            {top_devices.length === 0 ? (
              <div className="ll-empty">{t("ov.noDevices")}</div>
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
                          <div className="ll-row" style={{ gap: 7 }}>
                            <span className={`ll-dot ${d.online ? "ok" : ""}`} />
                            <span style={{ fontWeight: 550 }}>{d.alias || d.hostname || d.mac}</span>
                            {d.control.paused && <span className="ll-pill bad">{t("common.paused")}</span>}
                          </div>
                        </td>
                        <td className="mono">{d.ip || "—"}</td>
                        <td className="ll-muted">
                          {d.conn_type}
                          {d.rssi_dbm !== undefined && <span className="mono"> · {d.rssi_dbm} dBm</span>}
                        </td>
                        <td className="mono ll-small">
                          <span style={{ color: "var(--ll-down)" }}>↓ <MetricCell metric={d.live_rx_bps} format={formatBps} /></span>{" "}
                          <span style={{ color: "var(--ll-up)" }}>↑ <MetricCell metric={d.live_tx_bps} format={formatBps} /></span>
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
