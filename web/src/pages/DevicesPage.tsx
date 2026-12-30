import { useEffect, useMemo, useState } from "react";
import { Pause, Play, Search, SlidersHorizontal, X } from "lucide-react";
import { apiRequest } from "../api";
import type { CapabilityMatrix, DeviceRecord } from "../types";
import { MetricCell } from "../components/MetricCell";
import { ConfirmModal } from "../components/ConfirmModal";
import { formatBps, formatBytes, formatRelativeTime } from "../format";

interface Props {
  caps: CapabilityMatrix | null;
  isAdmin: boolean;
  t: (k: string) => string;
}

export function DevicesPage({ caps, isAdmin, t }: Props) {
  const [devices, setDevices] = useState<DeviceRecord[]>([]);
  const [filter, setFilter] = useState("all");
  const [search, setSearch] = useState("");
  const [editing, setEditing] = useState<DeviceRecord | null>(null);
  const [alias, setAlias] = useState("");
  const [group, setGroup] = useState("default");
  const [notes, setNotes] = useState("");
  const [paused, setPaused] = useState(false);
  const [downMbps, setDownMbps] = useState(0);
  const [upMbps, setUpMbps] = useState(0);
  const [quotaMB, setQuotaMB] = useState(0);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [msg, setMsg] = useState<{ kind: "ok" | "bad"; text: string } | null>(null);

  const load = async () => {
    const res = await apiRequest<{ devices: DeviceRecord[] }>("/api/v1/devices");
    setDevices(res.devices || []);
  };

  useEffect(() => {
    void load();
  }, []);

  const counts = useMemo(() => {
    let online = 0, wifi5 = 0, wifi24 = 0, wired = 0, ctrl = 0;
    for (const d of devices) {
      if (d.online) online++;
      if (d.conn_type === "wifi_5g") wifi5++;
      if (d.conn_type === "wifi_24g") wifi24++;
      if (d.conn_type === "wired") wired++;
      if (d.control.paused || d.control.down_limit_mbps > 0 || d.control.up_limit_mbps > 0) ctrl++;
    }
    return { all: devices.length, online, wifi5, wifi24, wired, ctrl };
  }, [devices]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return devices.filter((d) => {
      if (filter === "online" && !d.online) return false;
      if (filter === "wifi_5g" && d.conn_type !== "wifi_5g") return false;
      if (filter === "wifi_24g" && d.conn_type !== "wifi_24g") return false;
      if (filter === "wired" && d.conn_type !== "wired") return false;
      if (filter === "controlled" && !(d.control.paused || d.control.down_limit_mbps > 0 || d.control.up_limit_mbps > 0)) return false;
      if (q && !(d.alias + " " + d.hostname + " " + d.ip + " " + d.mac).toLowerCase().includes(q)) return false;
      return true;
    });
  }, [devices, filter, search]);

  const openEditor = (d: DeviceRecord) => {
    setEditing(d);
    setAlias(d.alias || "");
    setGroup(d.group_name || "default");
    setNotes(d.notes || "");
    setPaused(d.control.paused);
    setDownMbps(d.control.down_limit_mbps || 0);
    setUpMbps(d.control.up_limit_mbps || 0);
    setQuotaMB(d.control.daily_quota_mb || 0);
    setMsg(null);
  };

  const saveProfile = async () => {
    if (!editing || !isAdmin) return;
    await apiRequest(`/api/v1/devices/${encodeURIComponent(editing.mac)}`, {
      method: "PATCH",
      body: JSON.stringify({ alias, group_name: group, notes }),
    });
    setMsg({ kind: "ok", text: "Device profile saved." });
    await load();
  };

  const applyControl = async () => {
    if (!editing || !isAdmin) return;
    setConfirmOpen(false);
    try {
      const res = await apiRequest<{ control: { enforced_state: string; enforced_reason?: string } }>(
        `/api/v1/devices/${encodeURIComponent(editing.mac)}/control`,
        {
          method: "PUT",
          body: JSON.stringify({
            paused,
            down_limit_mbps: downMbps,
            up_limit_mbps: upMbps,
            daily_quota_mb: quotaMB,
            confirm: true,
          }),
        }
      );
      setMsg({ kind: "ok", text: `Verified (${res.control.enforced_state}): ${res.control.enforced_reason || "applied"}` });
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Failed to apply control" });
    }
  };

  const pauseCap = caps?.capabilities?.device_pause;

  return (
    <div className="ll-page">
      <div className="ll-page-head">
        <h1 className="ll-page-title">{t("nav.devices")}</h1>
        <div className="ll-row">
          <div style={{ position: "relative" }}>
            <Search size={13} style={{ position: "absolute", left: 9, top: 10, color: "var(--ll-ink-3)" }} />
            <input className="ll-input" style={{ paddingLeft: 28, width: 220 }} placeholder="Search name / IP / MAC…" value={search} onChange={(e) => setSearch(e.target.value)} />
          </div>
        </div>
      </div>

      <div className="ll-card ll-card-tight">
        <div className="ll-row-between">
          <div className="ll-seg" style={{ flexWrap: "wrap" }}>
            {[
              ["all", `All ${counts.all}`],
              ["online", `Online ${counts.online}`],
              ["wifi_5g", `5G ${counts.wifi5}`],
              ["wifi_24g", `2.4G ${counts.wifi24}`],
              ["wired", `Wired ${counts.wired}`],
              ["controlled", `Controlled ${counts.ctrl}`],
            ].map(([k, lbl]) => (
              <button key={k} className={`ll-seg-btn ${filter === k ? "active" : ""}`} onClick={() => setFilter(k)}>
                {lbl}
              </button>
            ))}
          </div>
          {pauseCap && !pauseCap.supported && (
            <span className="ll-pill warn" title={pauseCap.reason}>Controls read-only: {pauseCap.reason}</span>
          )}
        </div>
      </div>

      <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
        <div className="ll-table-wrap">
          <table className="ll-table">
            <thead>
              <tr>
                <th>Client</th>
                <th>IP / MAC</th>
                <th>Uplink</th>
                <th>Signal</th>
                <th>Live Activity</th>
                <th>Today</th>
                <th>Control</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {filtered.length === 0 && (
                <tr><td colSpan={8} className="ll-empty">No devices match this filter.</td></tr>
              )}
              {filtered.map((d) => {
                const spMax = Math.max(1, ...(d.sparkline || [1]));
                return (
                  <tr key={d.mac}>
                    <td>
                      <div className="ll-row" style={{ gap: 7 }}>
                        <span className={`ll-dot ${d.online ? "ok" : ""}`} />
                        <div>
                          <div style={{ fontWeight: 600 }}>{d.alias || d.hostname || d.mac}</div>
                          <div className="ll-small ll-muted">{d.group_name} · {d.vendor || d.device_type}</div>
                        </div>
                      </div>
                    </td>
                    <td>
                      <div className="mono">{d.ip || "—"}</div>
                      <div className="mono ll-small ll-muted">{d.mac}</div>
                    </td>
                    <td>
                      <div>{d.ap_name || (d.conn_type === "wired" ? "Gateway Wired" : "—")}</div>
                      <div className="ll-small ll-muted">{d.ssid || d.conn_type}</div>
                    </td>
                    <td className="mono">
                      {d.rssi_dbm !== undefined ? `${d.rssi_dbm} dBm` : d.conn_type === "wired" ? "Wired" : "—"}
                    </td>
                    <td>
                      <div className="ll-row" style={{ gap: 8 }}>
                        {d.sparkline && (
                          <svg width={56} height={18} style={{ flexShrink: 0 }}>
                            {d.sparkline.slice(-14).map((v, i) => {
                              const h = Math.max(2, (v / spMax) * 16);
                              return <rect key={i} x={i * 4} y={18 - h} width={2.6} height={h} rx={1} fill="var(--ll-down)" opacity={0.85} />;
                            })}
                          </svg>
                        )}
                        <div className="mono ll-small">
                          <div style={{ color: "var(--ll-up)" }}>↑ <MetricCell metric={d.live_tx_bps} format={formatBps} /></div>
                          <div style={{ color: "var(--ll-down)" }}>↓ <MetricCell metric={d.live_rx_bps} format={formatBps} /></div>
                        </div>
                      </div>
                    </td>
                    <td className="mono">
                      <MetricCell metric={d.today_rx_bytes} format={(v) => formatBytes(v + (d.today_tx_bytes.value || 0))} />
                    </td>
                    <td>
                      {d.control.paused ? (
                        <span className="ll-pill bad"><Pause size={10} />Paused</span>
                      ) : d.control.down_limit_mbps > 0 ? (
                        <span className="ll-pill warn">Cap {d.control.down_limit_mbps}M</span>
                      ) : (
                        <span className="ll-muted ll-small">Unrestricted</span>
                      )}
                    </td>
                    <td>
                      <button className="ll-btn" style={{ height: 26, padding: "0 8px" }} onClick={() => openEditor(d)}>
                        <SlidersHorizontal size={12} />
                        Manage
                      </button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </div>

      {editing && (
        <div className="ll-drawer-backdrop" onClick={() => setEditing(null)}>
          <div className="ll-drawer" onClick={(e) => e.stopPropagation()}>
            <div className="ll-drawer-head">
              <div>
                <div style={{ fontWeight: 650 }}>{editing.alias || editing.hostname || editing.mac}</div>
                <div className="ll-small ll-muted mono">{editing.ip} · {editing.mac} · Last seen {formatRelativeTime(editing.last_seen)}</div>
              </div>
              <button className="ll-icon-btn" onClick={() => setEditing(null)}><X size={16} /></button>
            </div>
            <div className="ll-drawer-body">
              {msg && <div className={`ll-banner ${msg.kind}`}>{msg.text}</div>}

              <div className="ll-field">
                <label>Display Name (Alias)</label>
                <input className="ll-input" value={alias} onChange={(e) => setAlias(e.target.value)} disabled={!isAdmin} />
              </div>
              <div className="ll-field">
                <label>Group</label>
                <select className="ll-select" value={group} onChange={(e) => setGroup(e.target.value)} disabled={!isAdmin}>
                  <option value="default">Default</option>
                  <option value="work">Workstations</option>
                  <option value="infra">Infrastructure</option>
                  <option value="personal">Personal</option>
                  <option value="media">Media</option>
                  <option value="iot">IoT</option>
                  <option value="guest">Guest</option>
                </select>
              </div>
              <div className="ll-field">
                <label>Notes</label>
                <input className="ll-input" value={notes} onChange={(e) => setNotes(e.target.value)} disabled={!isAdmin} />
              </div>
              {isAdmin && (
                <button className="ll-btn" onClick={() => void saveProfile()}>Save Profile</button>
              )}

              <hr style={{ border: "none", borderTop: "1px solid var(--ll-hairline)", margin: "4px 0" }} />

              <div className="ll-card ll-card-tight">
                <div className="ll-row-between">
                  <span style={{ fontWeight: 600 }}>Internet Access Control</span>
                  <button
                    className={`ll-btn ${paused ? "ll-btn-danger" : ""}`}
                    style={{ height: 28 }}
                    disabled={!isAdmin || (pauseCap ? !pauseCap.supported : false)}
                    onClick={() => setPaused((p) => !p)}
                  >
                    {paused ? <Pause size={12} /> : <Play size={12} />}
                    {paused ? "Paused" : "Allowed"}
                  </button>
                </div>
                <div className="ll-small ll-muted" style={{ marginTop: 6 }}>
                  {editing.control.enforced_reason || (pauseCap && !pauseCap.supported ? pauseCap.reason : "Enforced via isolated nftables set inet linklab_guard/paused_macs.")}
                </div>
              </div>

              <div className="ll-grid-2">
                <div className="ll-field">
                  <label>Download Limit (Mbps, 0=off)</label>
                  <input className="ll-input mono" type="number" min={0} value={downMbps} onChange={(e) => setDownMbps(Number(e.target.value))} disabled={!isAdmin} />
                </div>
                <div className="ll-field">
                  <label>Upload Limit (Mbps, 0=off)</label>
                  <input className="ll-input mono" type="number" min={0} value={upMbps} onChange={(e) => setUpMbps(Number(e.target.value))} disabled={!isAdmin} />
                </div>
              </div>
              <div className="ll-field">
                <label>Daily Quota (MB, 0=unlimited)</label>
                <input className="ll-input mono" type="number" min={0} value={quotaMB} onChange={(e) => setQuotaMB(Number(e.target.value))} disabled={!isAdmin} />
              </div>
            </div>
            <div className="ll-drawer-foot">
              <button className="ll-btn" onClick={() => setEditing(null)}>Close</button>
              <button
                className="ll-btn ll-btn-primary"
                disabled={!isAdmin}
                title={!isAdmin ? t("common.viewerLocked") : ""}
                onClick={() => setConfirmOpen(true)}
              >
                Apply & Verify
              </button>
            </div>
          </div>
        </div>
      )}

      <ConfirmModal
        open={confirmOpen}
        title="Apply device control policy?"
        description={`Update enforcement for ${editing?.alias || editing?.mac} (${editing?.mac}). LinkLab reads back kernel state after applying.`}
        impact={[
          `Access: ${paused ? "PAUSED (block forward traffic)" : "ALLOWED"}`,
          `Rate limit: ↓ ${downMbps} Mbps / ↑ ${upMbps} Mbps`,
          `Daily quota: ${quotaMB > 0 ? `${quotaMB} MB` : "Unlimited"}`,
        ]}
        danger={paused}
        onConfirm={() => void applyControl()}
        onClose={() => setConfirmOpen(false)}
      />
    </div>
  );
}
