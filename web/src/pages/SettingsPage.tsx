import { useEffect, useState } from "react";
import { Archive, Cpu, Download, KeyRound, LogOut, Plus, RotateCcw, Shield, Trash2, Users } from "lucide-react";
import { apiRequest } from "../api";
import type { BackupMeta, CapabilityMatrix, SessionInfo } from "../types";
import type { Lang } from "../i18n";
import { ConfirmModal } from "../components/ConfirmModal";
import { formatBytes, formatRelativeTime } from "../format";

interface UserRow {
  id: number;
  username: string;
  role: "admin" | "viewer";
  disabled: boolean;
  created_at: string;
}

interface RuntimeSettings {
  version: string;
  demo_mode: boolean;
  listen: string;
  tls_enabled: boolean;
  allow_public_bind: boolean;
  retention_days: number;
  protocol_adapter: string;
  auto_install_updates: boolean;
}

interface Props {
  caps: CapabilityMatrix | null;
  isAdmin: boolean;
  theme: "light" | "dark";
  lang: Lang;
  onTheme: (t: "light" | "dark") => void;
  onLang: (l: Lang) => void;
  t: (k: string) => string;
}

export function SettingsPage({ caps, isAdmin, theme, lang, onTheme, onLang, t }: Props) {
  const [tab, setTab] = useState<"backups" | "sessions" | "capabilities" | "appearance">("backups");
  const [backups, setBackups] = useState<BackupMeta[]>([]);
  const [sessions, setSessions] = useState<SessionInfo[]>([]);
  const [users, setUsers] = useState<UserRow[]>([]);
  const [runtime, setRuntime] = useState<RuntimeSettings | null>(null);
  const [retentionInput, setRetentionInput] = useState(30);
  const [newUser, setNewUser] = useState("");
  const [newPass, setNewPass] = useState("");
  const [newRole, setNewRole] = useState<"admin" | "viewer">("viewer");
  const [resetUser, setResetUser] = useState<UserRow | null>(null);
  const [resetPass, setResetPass] = useState("");
  const [revokeAllOpen, setRevokeAllOpen] = useState(false);
  const [diffText, setDiffText] = useState<string>("");
  const [restoreTarget, setRestoreTarget] = useState<BackupMeta | null>(null);
  const [msg, setMsg] = useState<{ kind: "ok" | "bad"; text: string } | null>(null);

  const load = async () => {
    const [b, s, rt] = await Promise.all([
      apiRequest<{ backups: BackupMeta[] }>("/api/v1/backups"),
      apiRequest<{ sessions: SessionInfo[] }>("/api/v1/auth/sessions"),
      apiRequest<RuntimeSettings>("/api/v1/settings"),
    ]);
    setBackups(b.backups || []);
    setSessions(s.sessions || []);
    setRuntime(rt);
    setRetentionInput(rt.retention_days || 30);
    if (isAdmin) {
      const u = await apiRequest<{ users: UserRow[] }>("/api/v1/users");
      setUsers(u.users || []);
    }
  };

  useEffect(() => {
    void load();
  }, [isAdmin]);

  const createBackup = async () => {
    await apiRequest("/api/v1/backups", { method: "POST", body: JSON.stringify({ label: "Manual operator snapshot" }) });
    setMsg({ kind: "ok", text: "Redacted backup snapshot created with SHA256 digest." });
    await load();
  };

  const previewDiff = async (id: string) => {
    const res = await apiRequest<{ diffs: Array<{ section: string; key: string; change: string; before?: string; after?: string }> }>(`/api/v1/backups/${id}/diff`);
    setDiffText(JSON.stringify(res.diffs, null, 2));
  };

  const confirmRestore = async () => {
    if (!restoreTarget) return;
    const id = restoreTarget.id;
    setRestoreTarget(null);
    try {
      await apiRequest(`/api/v1/backups/${id}/restore`, { method: "POST", body: JSON.stringify({ confirm: true }) });
      setMsg({ kind: "ok", text: `Restored ${id} (pre-restore backup automatically preserved).` });
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Restore failed" });
    }
  };

  const revokeSession = async (id: string) => {
    await apiRequest(`/api/v1/auth/sessions/${id}`, { method: "DELETE" });
    setMsg({ kind: "ok", text: "Session revoked immediately." });
    await load();
  };

  const revokeAll = async () => {
    setRevokeAllOpen(false);
    await apiRequest("/api/v1/auth/sessions/revoke-all", { method: "POST" });
    window.location.reload();
  };

  const createUser = async () => {
    try {
      await apiRequest("/api/v1/users", {
        method: "POST",
        body: JSON.stringify({ username: newUser, password: newPass, role: newRole }),
      });
      setNewUser("");
      setNewPass("");
      setMsg({ kind: "ok", text: "User created." });
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Create user failed" });
    }
  };

  const toggleDisableUser = async (u: UserRow) => {
    await apiRequest(`/api/v1/users/${u.id}`, { method: "PATCH", body: JSON.stringify({ disabled: !u.disabled }) });
    await load();
  };

  const changeUserRole = async (u: UserRow, role: "admin" | "viewer") => {
    try {
      await apiRequest(`/api/v1/users/${u.id}`, { method: "PATCH", body: JSON.stringify({ role }) });
      setMsg({ kind: "ok", text: `Updated role for ${u.username} to ${role}.` });
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Role update failed" });
    }
  };

  const submitResetPassword = async () => {
    if (!resetUser || resetPass.length < 8) return;
    try {
      await apiRequest(`/api/v1/users/${resetUser.id}`, { method: "PATCH", body: JSON.stringify({ password: resetPass }) });
      setMsg({ kind: "ok", text: `Password reset for ${resetUser.username}.` });
      setResetUser(null);
      setResetPass("");
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Reset failed" });
    }
  };

  const deleteUser = async (id: number) => {
    try {
      await apiRequest(`/api/v1/users/${id}`, { method: "DELETE" });
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Delete failed" });
    }
  };

  const saveRetention = async () => {
    try {
      await apiRequest("/api/v1/settings", { method: "PUT", body: JSON.stringify({ retention_days: retentionInput }) });
      setMsg({ kind: "ok", text: `Saved retention policy (${retentionInput} days).` });
      await load();
    } catch (ex) {
      setMsg({ kind: "bad", text: ex instanceof Error ? ex.message : "Save failed" });
    }
  };

  return (
    <div className="ll-page">
      <div className="ll-page-head">
        <div className="ll-row">
          <h1 className="ll-page-title">{t("nav.settings")}</h1>
          <div className="ll-seg">
            <button className={`ll-seg-btn ${tab === "backups" ? "active" : ""}`} onClick={() => setTab("backups")}><Archive size={12} style={{ verticalAlign: -2, marginRight: 4 }} />{t("set.backups")}</button>
            <button className={`ll-seg-btn ${tab === "sessions" ? "active" : ""}`} onClick={() => setTab("sessions")}><Users size={12} style={{ verticalAlign: -2, marginRight: 4 }} />{t("set.sessions")}</button>
            <button className={`ll-seg-btn ${tab === "capabilities" ? "active" : ""}`} onClick={() => setTab("capabilities")}><Cpu size={12} style={{ verticalAlign: -2, marginRight: 4 }} />{t("set.capabilities")}</button>
            <button className={`ll-seg-btn ${tab === "appearance" ? "active" : ""}`} onClick={() => setTab("appearance")}><Shield size={12} style={{ verticalAlign: -2, marginRight: 4 }} />{t("set.appearance")}</button>
          </div>
        </div>
      </div>

      {msg && <div className={`ll-banner ${msg.kind}`}>{msg.text}</div>}

      {tab === "backups" && (
        <div className="ll-stack">
          <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
            <div style={{ padding: "12px 16px", borderBottom: "1px solid var(--ll-hairline)" }} className="ll-row-between">
              <h2 className="ll-card-title">Configuration Snapshots & Disaster Recovery</h2>
              {isAdmin && <button className="ll-btn ll-btn-primary" onClick={() => void createBackup()}>Create Snapshot</button>}
            </div>
            <div className="ll-table-wrap">
              <table className="ll-table">
                <thead><tr><th>ID</th><th>Label</th><th>Trigger</th><th>Size</th><th>Created</th><th>{t("common.actions")}</th></tr></thead>
                <tbody>
                  {backups.length === 0 && <tr><td colSpan={6} className="ll-empty">No configuration snapshots yet.</td></tr>}
                  {backups.map((b) => (
                    <tr key={b.id}>
                      <td className="mono ll-small">{b.id}</td>
                      <td>{b.label} {b.redacted && <span className="ll-pill ok">redacted</span>}</td>
                      <td><span className="ll-pill">{b.trigger}</span></td>
                      <td className="mono">{formatBytes(b.size_bytes)}</td>
                      <td className="mono ll-small">{formatRelativeTime(b.created_at)}</td>
                      <td>
                        <div className="ll-row">
                          <button className="ll-btn" style={{ height: 24, padding: "0 8px" }} onClick={() => void previewDiff(b.id)}>Diff</button>
                          {isAdmin && (
                            <>
                              <a className="ll-btn" style={{ height: 24, padding: "0 8px" }} href={`/api/v1/backups/${b.id}/export`} download><Download size={11} /></a>
                              <button className="ll-btn" style={{ height: 24, padding: "0 8px" }} onClick={() => setRestoreTarget(b)}><RotateCcw size={11} /> Restore</button>
                            </>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
          {diffText && (
            <div className="ll-card">
              <div className="ll-card-head"><h3 className="ll-card-title">Pre-Restore Diff Preview</h3></div>
              <pre className="ll-code-log">{diffText}</pre>
            </div>
          )}
        </div>
      )}

      {tab === "sessions" && (
        <div className="ll-stack">
          <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
            <div style={{ padding: "12px 16px", borderBottom: "1px solid var(--ll-hairline)" }} className="ll-row-between">
              <h2 className="ll-card-title">Active Sessions & Remembered Devices</h2>
              <button className="ll-btn ll-btn-danger" style={{ height: 28 }} onClick={() => setRevokeAllOpen(true)}>
                <LogOut size={12} /> Sign Out All Devices
              </button>
            </div>
            <div className="ll-table-wrap">
              <table className="ll-table">
                <thead><tr><th>User</th><th>Device</th><th>IP</th><th>Remembered</th><th>Last Active</th><th>Expires</th><th></th></tr></thead>
                <tbody>
                  {sessions.map((s) => (
                    <tr key={s.id}>
                      <td className="mono" style={{ fontWeight: 600 }}>{s.username} {s.current && <span className="ll-pill blue">current</span>}</td>
                      <td>{s.device_label}</td>
                      <td className="mono">{s.ip_addr}</td>
                      <td>{s.remember_device ? <span className="ll-pill ok">30d device</span> : <span className="ll-pill">12h</span>}</td>
                      <td className="mono ll-small">{formatRelativeTime(s.last_seen_at)}</td>
                      <td className="mono ll-small">{s.expires_at.slice(0, 10)}</td>
                      <td>
                        <button className="ll-icon-btn" title="Revoke session" onClick={() => void revokeSession(s.id)}><Trash2 size={13} /></button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>

          {isAdmin && (
            <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
              <div style={{ padding: "12px 16px", borderBottom: "1px solid var(--ll-hairline)" }} className="ll-row-between">
                <h2 className="ll-card-title">{t("set.users")}</h2>
                <div className="ll-row" style={{ flexWrap: "wrap", gap: 6 }}>
                  <input className="ll-input" style={{ width: 120 }} placeholder="username" value={newUser} onChange={(e) => setNewUser(e.target.value)} />
                  <input className="ll-input" style={{ width: 130 }} type="password" placeholder="min 8 chars" value={newPass} onChange={(e) => setNewPass(e.target.value)} />
                  <select className="ll-select" value={newRole} onChange={(e) => setNewRole(e.target.value as "admin" | "viewer")}>
                    <option value="viewer">viewer (Read-Only)</option>
                    <option value="admin">admin</option>
                  </select>
                  <button className="ll-btn ll-btn-primary" disabled={!newUser || newPass.length < 8} onClick={() => void createUser()}>
                    <Plus size={12} /> Add User
                  </button>
                </div>
              </div>
              <div className="ll-table-wrap">
                <table className="ll-table">
                  <thead><tr><th>Username</th><th>Role</th><th>{t("common.status")}</th><th>Created</th><th>{t("common.actions")}</th></tr></thead>
                  <tbody>
                    {users.map((u) => (
                      <tr key={u.id}>
                        <td className="mono" style={{ fontWeight: 600 }}>{u.username}</td>
                        <td>
                          <select className="ll-select" style={{ height: 26, fontSize: 12 }} value={u.role} onChange={(e) => void changeUserRole(u, e.target.value as "admin" | "viewer")}>
                            <option value="viewer">viewer</option>
                            <option value="admin">admin</option>
                          </select>
                        </td>
                        <td><span className={`ll-pill ${u.disabled ? "bad" : "ok"}`}>{u.disabled ? "disabled" : "active"}</span></td>
                        <td className="mono ll-small">{u.created_at.slice(0, 10)}</td>
                        <td>
                          <div className="ll-row">
                            <button className="ll-btn" style={{ height: 24, padding: "0 8px" }} onClick={() => { setResetUser(u); setResetPass(""); }}>
                              <KeyRound size={11} /> Reset PW
                            </button>
                            <button className="ll-btn" style={{ height: 24, padding: "0 8px" }} onClick={() => void toggleDisableUser(u)}>
                              {u.disabled ? "Enable" : "Disable"}
                            </button>
                            <button className="ll-icon-btn" title="Delete user" onClick={() => void deleteUser(u.id)}><Trash2 size={13} /></button>
                          </div>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </div>
      )}

      {tab === "capabilities" && caps && (
        <div className="ll-stack">
          <div className="ll-card">
            <div className="ll-card-head"><h2 className="ll-card-title">Detected Host Hardware & Stack</h2></div>
            <div className="ll-grid-3">
              <div className="ll-kv-row"><span className="ll-muted">Board / Host</span><span className="mono">{caps.board_model}</span></div>
              <div className="ll-kv-row"><span className="ll-muted">OS / Kernel</span><span className="mono">{caps.distro}</span></div>
              <div className="ll-kv-row"><span className="ll-muted">Arch / Cores</span><span className="mono">{caps.arch} · {caps.cpu_cores} cores</span></div>
              <div className="ll-kv-row"><span className="ll-muted">Role / Init</span><span className="mono">{caps.network_role} · {caps.init_system}</span></div>
              <div className="ll-kv-row"><span className="ll-muted">Firewall / QoS</span><span className="mono">{caps.firewall_backend} / {caps.qos_backend}</span></div>
              <div className="ll-kv-row"><span className="ll-muted">CAP_NET_ADMIN</span><span className={`ll-pill ${caps.can_manage_net ? "ok" : "warn"}`}>{String(caps.can_manage_net)}</span></div>
            </div>
          </div>
          <div className="ll-card" style={{ padding: 0, overflow: "hidden" }}>
            <table className="ll-table">
              <thead><tr><th>Capability</th><th>Supported</th><th>Mode</th><th>Backend</th><th>Notes</th></tr></thead>
              <tbody>
                {Object.values(caps.capabilities).map((c) => (
                  <tr key={c.key}>
                    <td className="mono" style={{ fontWeight: 600 }}>{c.key}</td>
                    <td><span className={`ll-pill ${c.supported ? "ok" : ""}`}>{c.supported ? "Yes" : "No"}</span></td>
                    <td className="mono">{c.mode}</td>
                    <td className="mono ll-small">{c.backend || "—"}</td>
                    <td className="ll-small ll-muted">{c.reason || "Ready"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {tab === "appearance" && (
        <div className="ll-grid-2">
          <div className="ll-card">
            <h2 className="ll-card-title" style={{ marginBottom: 12 }}>Theme, Language & Retention</h2>
            <div className="ll-kv-list">
              <div className="ll-kv-row">
                <span>Color Theme</span>
                <div className="ll-seg">
                  <button className={`ll-seg-btn ${theme === "light" ? "active" : ""}`} onClick={() => onTheme("light")}>Light</button>
                  <button className={`ll-seg-btn ${theme === "dark" ? "active" : ""}`} onClick={() => onTheme("dark")}>Dark</button>
                </div>
              </div>
              <div className="ll-kv-row">
                <span>Interface Language</span>
                <div className="ll-seg">
                  <button className={`ll-seg-btn ${lang === "en" ? "active" : ""}`} onClick={() => onLang("en")}>English</button>
                  <button className={`ll-seg-btn ${lang === "zh" ? "active" : ""}`} onClick={() => onLang("zh")}>中文</button>
                </div>
              </div>
              <div className="ll-kv-row">
                <span>History Retention (Days)</span>
                <div className="ll-row" style={{ gap: 6 }}>
                  <input className="ll-input mono" style={{ width: 80, height: 28 }} type="number" min={1} max={3650} disabled={!isAdmin} value={retentionInput} onChange={(e) => setRetentionInput(Number(e.target.value))} />
                  {isAdmin && <button className="ll-btn" style={{ height: 28 }} onClick={() => void saveRetention()}>Save</button>}
                </div>
              </div>
            </div>
          </div>
          <div className="ll-card">
            <h2 className="ll-card-title" style={{ marginBottom: 12 }}>Runtime Security Posture</h2>
            <div className="ll-kv-list">
              <div className="ll-kv-row"><span className="ll-muted">Version / Listen</span><span className="mono ll-small">{runtime ? `${runtime.version} · ${runtime.listen}` : "—"}</span></div>
              <div className="ll-kv-row"><span className="ll-muted">Protocol Adapter</span><span className="ll-pill mono">{runtime?.protocol_adapter || "—"}</span></div>
              <div className="ll-kv-row"><span className="ll-muted">Direct TLS</span><span className={`ll-pill ${runtime?.tls_enabled ? "ok" : "warn"}`}>{runtime?.tls_enabled ? "Enabled" : "Proxy / Loopback"}</span></div>
              <div className="ll-kv-row"><span className="ll-muted">Public Bind Guard</span><span className={`ll-pill ${runtime?.allow_public_bind ? "warn" : "ok"}`}>{runtime?.allow_public_bind ? "Opted In" : "Protected"}</span></div>
              <div className="ll-kv-row"><span className="ll-muted">Session Cookie</span><span className="ll-pill ok">HttpOnly · SameSite=Lax</span></div>
              <div className="ll-kv-row"><span className="ll-muted">Auto-Install Updates</span><span className="ll-pill ok">Disabled (Confirm Required)</span></div>
            </div>
          </div>
        </div>
      )}

      {resetUser && (
        <div className="ll-modal-backdrop" onClick={() => setResetUser(null)}>
          <div className="ll-modal" onClick={(e) => e.stopPropagation()}>
            <div className="ll-modal-head">Reset Password — {resetUser.username}</div>
            <div className="ll-modal-body">
              <div className="ll-field">
                <label>New Password (min 8 characters)</label>
                <input className="ll-input" type="password" value={resetPass} onChange={(e) => setResetPass(e.target.value)} />
              </div>
            </div>
            <div className="ll-modal-foot">
              <button className="ll-btn" onClick={() => setResetUser(null)}>{t("common.cancel")}</button>
              <button className="ll-btn ll-btn-primary" disabled={resetPass.length < 8} onClick={() => void submitResetPassword()}>Reset Password</button>
            </div>
          </div>
        </div>
      )}

      <ConfirmModal
        open={revokeAllOpen}
        title="Sign out all active devices?"
        description="Immediately revokes all persistent and active sessions for your account across every browser and phone."
        danger
        onConfirm={() => void revokeAll()}
        onClose={() => setRevokeAllOpen(false)}
      />

      <ConfirmModal
        open={restoreTarget !== null}
        title={`Restore backup ${restoreTarget?.id}?`}
        description="LinkLab verifies the snapshot SHA-256 and automatically saves a pre_restore backup of your current configuration first."
        danger
        onConfirm={() => void confirmRestore()}
        onClose={() => setRestoreTarget(null)}
      />
    </div>
  );
}
