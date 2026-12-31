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
            <div className="ll-brand-mark" style={{ width: 30, height: 30, borderRadius: 6 }}>
              <Network size={16} strokeWidth={2.1} />
            </div>
            <div>
              <div style={{ fontSize: 16, fontWeight: 700, letterSpacing: "-0.025em", lineHeight: 1.2 }}>LinkLab</div>
              <div className="ll-small ll-muted mono">v{version} · Local Console</div>
            </div>
          </div>
          {demoMode && <span className="ll-pill warn">Demo</span>}
        </div>

        <div style={{ borderTop: "1px solid var(--ll-hairline)", paddingTop: 14 }}>
          <h1 style={{ margin: "0 0 4px", fontSize: 15, fontWeight: 650, letterSpacing: "-0.015em" }}>
            {needsSetup ? t("auth.setup") : t("auth.signin")}
          </h1>
          <div className="ll-small ll-muted">
            {needsSetup
              ? "Create the first local administrator account (min 8 characters)."
              : "Server-side hashed sessions via HttpOnly cookie."}
          </div>
        </div>

        {err && <div className="ll-banner bad">{err}</div>}

        <div className="ll-field">
          <label htmlFor="ll-user">{t("auth.username")}</label>
          <input
            id="ll-user"
            className="ll-input"
            style={{ height: 34 }}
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
            style={{ height: 34 }}
            type="password"
            autoComplete={needsSetup ? "new-password" : "current-password"}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
          />
        </div>

        <label className="ll-row" style={{ fontSize: 11.5, color: "var(--ll-ink-2)", cursor: "pointer" }}>
          <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
          {t("auth.remember")}
        </label>

        <button className="ll-btn ll-btn-primary" style={{ height: 36 }} disabled={busy} type="submit">
          {needsSetup ? <ShieldCheck size={14} /> : <Lock size={14} />}
          {busy ? "Verifying…" : needsSetup ? t("auth.submit.setup") : t("auth.submit.login")}
        </button>

        {demoMode && (
          <div className="ll-login-fills">
            <button
              type="button"
              className="ll-btn"
              style={{ height: "auto", padding: "7px 9px", flexDirection: "column", alignItems: "flex-start", gap: 2 }}
              onClick={() => {
                setUsername("admin");
                setPassword("linklab-demo");
                setErr("");
              }}
            >
              <span style={{ fontWeight: 600, fontSize: 11.5 }}>Fill Admin</span>
              <span className="mono ll-muted" style={{ fontSize: 10 }}>admin / linklab-demo</span>
            </button>
            <button
              type="button"
              className="ll-btn"
              style={{ height: "auto", padding: "7px 9px", flexDirection: "column", alignItems: "flex-start", gap: 2 }}
              onClick={() => {
                setUsername("viewer");
                setPassword("linklab-viewer");
                setErr("");
              }}
            >
              <span style={{ fontWeight: 600, fontSize: 11.5 }}>Fill Viewer</span>
              <span className="mono ll-muted" style={{ fontSize: 10 }}>viewer / linklab-viewer</span>
            </button>
          </div>
        )}
      </form>
    </div>
  );
}
