import React, { useState } from "react";
import { Lock, Network, ShieldCheck } from "lucide-react";
import { apiRequest, setCSRFToken } from "../api";
import type { AuthMe } from "../types";

interface Props {
  needsSetup: boolean;
  demoMode: boolean;
  version: string;
  onSuccess: (me: AuthMe) => void;
  t: (k: string) => string;
}

export function LoginPage({ needsSetup, demoMode, version, onSuccess, t }: Props) {
  const [username, setUsername] = useState(demoMode ? "admin" : "");
  const [password, setPassword] = useState(demoMode ? "linklab-demo" : "");
  const [remember, setRemember] = useState(true);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr("");
    setBusy(true);
    try {
      const endpoint = needsSetup ? "/api/v1/auth/setup" : "/api/v1/auth/login";
      const res = await apiRequest<{ csrf_token: string }>(endpoint, {
        method: "POST",
        body: JSON.stringify({ username, password, remember_device: remember }),
      });
      setCSRFToken(res.csrf_token);
      const me = await apiRequest<AuthMe>("/api/v1/auth/me");
      onSuccess(me);
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Authentication failed");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="ll-login-wrap">
      <form className="ll-login-card" onSubmit={submit}>
        <div className="ll-row-between">
          <div className="ll-row" style={{ gap: 10 }}>
            <div className="ll-brand-mark" style={{ width: 32, height: 32 }}>
              <Network size={18} />
            </div>
            <div>
              <div style={{ fontSize: 17, fontWeight: 700, letterSpacing: "-0.02em" }}>LinkLab</div>
              <div className="ll-small ll-muted mono">v{version} · Local-First Console</div>
            </div>
          </div>
          {demoMode && <span className="ll-demo-pill">{t("demo.badge")}</span>}
        </div>

        <div>
          <h1 style={{ margin: "0 0 4px", fontSize: 16, fontWeight: 650 }}>
            {needsSetup ? t("auth.setup") : t("auth.signin")}
          </h1>
          <div className="ll-small ll-muted">
            {needsSetup
              ? "Create the first local administrator account (min 8-character password)."
              : "Sessions are stored server-side as SHA-256 hashes in HttpOnly cookies."}
          </div>
        </div>

        {demoMode && (
          <div className="ll-banner warn" style={{ flexDirection: "column", alignItems: "flex-start", gap: 4 }}>
            <div style={{ fontWeight: 600 }}>Demo Mode Credentials (Simulated Data)</div>
            <div className="mono ll-small">Admin: admin / linklab-demo</div>
            <div className="mono ll-small">Read-Only: viewer / linklab-viewer</div>
          </div>
        )}

        {err && <div className="ll-banner bad">{err}</div>}

        <div className="ll-field">
          <label htmlFor="ll-user">{t("auth.username")}</label>
          <input
            id="ll-user"
            className="ll-input"
            autoComplete="username"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            required
          />
        </div>

        <div className="ll-field">
          <label htmlFor="ll-pass">{t("auth.password")}</label>
          <input
            id="ll-pass"
            className="ll-input"
            type="password"
            autoComplete={needsSetup ? "new-password" : "current-password"}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
          />
        </div>

        <label className="ll-row" style={{ fontSize: 12, color: "var(--ll-ink-2)", cursor: "pointer" }}>
          <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
          {t("auth.remember")}
        </label>

        <button className="ll-btn ll-btn-primary" style={{ height: 38 }} disabled={busy} type="submit">
          {needsSetup ? <ShieldCheck size={15} /> : <Lock size={15} />}
          {busy ? "Verifying…" : needsSetup ? t("auth.submit.setup") : t("auth.submit.login")}
        </button>
      </form>
    </div>
  );
}
