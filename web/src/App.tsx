import { useCallback, useEffect, useMemo, useState } from "react";
import {
  Activity,
  History,
  Home,
  Languages,
  LogOut,
  Menu,
  Monitor,
  Moon,
  Network,
  Pause,
  Play,
  RefreshCw,
  Search,
  Server,
  Settings,
  Shield,
  Sun,
  X,
} from "lucide-react";
import { apiRequest, setCSRFToken } from "./api";
import { createT, type Lang } from "./i18n";
import type { AuthMe, OverviewPayload } from "./types";
import { CommandPalette, type PaletteItem } from "./components/CommandPalette";
import { LoginPage } from "./pages/LoginPage";
import { OverviewPage } from "./pages/OverviewPage";
import { TopologyPage } from "./pages/TopologyPage";
import { DevicesPage } from "./pages/DevicesPage";
import { NodesPage } from "./pages/NodesPage";
import { DiagnosticsPage } from "./pages/DiagnosticsPage";
import { PoliciesPage } from "./pages/PoliciesPage";
import { UpdatesPage } from "./pages/UpdatesPage";
import { HistoryPage } from "./pages/HistoryPage";
import { SettingsPage } from "./pages/SettingsPage";

type PageKey = "overview" | "topology" | "devices" | "nodes" | "diagnostics" | "policies" | "updates" | "history" | "settings";

export function App() {
  const [authStatus, setAuthStatus] = useState<{ needs_setup: boolean; authenticated: boolean; demo_mode: boolean; version: string } | null>(null);
  const [me, setMe] = useState<AuthMe | null>(null);
  const [page, setPage] = useState<PageKey>("overview");
  const [overview, setOverview] = useState<OverviewPayload | null>(null);
  const [theme, setTheme] = useState<"light" | "dark">(() => (window.localStorage.getItem("ll_theme") === "dark" ? "dark" : "light"));
  const [lang, setLang] = useState<Lang>(() => (window.localStorage.getItem("ll_lang") === "zh" ? "zh" : "en"));
  const [live, setLive] = useState(true);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [moreDrawer, setMoreDrawer] = useState(false);

  const t = useMemo(() => createT(lang), [lang]);

  useEffect(() => {
    document.documentElement.setAttribute("data-theme", theme);
    window.localStorage.setItem("ll_theme", theme);
  }, [theme]);

  useEffect(() => {
    window.localStorage.setItem("ll_lang", lang);
  }, [lang]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPaletteOpen((v) => !v);
      } else if (e.key === "Escape") {
        setPaletteOpen(false);
        setMoreDrawer(false);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const bootstrap = useCallback(async () => {
    const st = await apiRequest<{ needs_setup: boolean; authenticated: boolean; demo_mode: boolean; version: string }>("/api/v1/auth/status");
    setAuthStatus(st);
    if (st.authenticated) {
      const m = await apiRequest<AuthMe>("/api/v1/auth/me");
      setCSRFToken(m.csrf_token);
      setMe(m);
    }
  }, []);

  useEffect(() => {
    void bootstrap();
  }, [bootstrap]);

  const loadOverview = useCallback(async () => {
    if (!me) return;
    const ov = await apiRequest<OverviewPayload>("/api/v1/overview");
    setOverview(ov);
  }, [me]);

  useEffect(() => {
    if (!me) return;
    void loadOverview();
    if (!live) return;
    const es = new EventSource("/api/v1/stream");
    es.addEventListener("tick", () => {
      void loadOverview();
    });
    const timer = window.setInterval(() => void loadOverview(), 5000);
    return () => {
      es.close();
      window.clearInterval(timer);
    };
  }, [me, live, loadOverview]);

  const logout = async () => {
    await apiRequest("/api/v1/auth/logout", { method: "POST" });
    setMe(null);
    setOverview(null);
    await bootstrap();
  };

  if (!authStatus) {
    return <div className="ll-empty" style={{ paddingTop: 120 }}>Connecting to LinkLab…</div>;
  }

  if (!me) {
    return (
      <LoginPage
        needsSetup={authStatus.needs_setup}
        demoMode={authStatus.demo_mode}
        version={authStatus.version}
        onSuccess={(m) => {
          setCSRFToken(m.csrf_token);
          setMe(m);
        }}
        t={t}
      />
    );
  }

  const isAdmin = me.user.role === "admin";
  const monitorNav: Array<{ key: PageKey; label: string; icon: typeof Home; badge?: number; red?: boolean }> = [
    { key: "overview", label: t("nav.overview"), icon: Home },
    { key: "topology", label: t("nav.topology"), icon: Network },
    { key: "devices", label: t("nav.devices"), icon: Monitor },
    { key: "nodes", label: t("nav.nodes"), icon: Server },
  ];
  const operateNav: Array<{ key: PageKey; label: string; icon: typeof Home; badge?: number; red?: boolean }> = [
    { key: "diagnostics", label: t("nav.diagnostics"), icon: Activity },
    { key: "policies", label: t("nav.policies"), icon: Shield },
    { key: "updates", label: t("nav.updates"), icon: RefreshCw, badge: overview?.updates_available || undefined },
    { key: "history", label: t("nav.history"), icon: History, badge: overview?.unread_alerts || undefined, red: true },
    { key: "settings", label: t("nav.settings"), icon: Settings },
  ];
  const allNav = [...monitorNav, ...operateNav];
  const currentNavLabel = allNav.find((n) => n.key === page)?.label || t("nav.overview");

  const paletteItems: PaletteItem[] = [
    ...allNav.map((n) => ({
      id: "pg-" + n.key,
      label: n.label,
      hint: "Page",
      onSelect: () => setPage(n.key),
    })),
    ...(overview?.nodes || []).map((nv) => ({
      id: "nd-" + nv.node.id,
      label: `${nv.node.name} (${nv.node.region})`,
      hint: "VPS Node",
      onSelect: () => setPage("nodes"),
    })),
  ];

  const navigate = (k: string) => {
    setPage(k as PageKey);
    setMoreDrawer(false);
  };

  return (
    <div className="ll-shell">
      {/* Recessed Full-Height Left Navigation Rail */}
      <nav className="ll-sidebar" aria-label="Main navigation">
        <div className="ll-sidebar-head">
          <div className="ll-brand" onClick={() => setPage("overview")}>
            <div className="ll-brand-mark"><Network size={13} strokeWidth={2.2} /></div>
            <span className="ll-brand-text">LinkLab</span>
            <span className="ll-brand-ver mono">v{me.version}</span>
          </div>
        </div>

        <div className="ll-nav-sections">
          <div className="ll-nav-group">
            <div className="ll-nav-label">{t("nav.monitor")}</div>
            {monitorNav.map((it) => {
              const Icon = it.icon;
              return (
                <button key={it.key} className={`ll-nav-item ${page === it.key ? "active" : ""}`} onClick={() => setPage(it.key)}>
                  <Icon size={15} strokeWidth={1.75} />
                  <span className="ll-nav-text">{it.label}</span>
                </button>
              );
            })}
          </div>
          <div className="ll-nav-group">
            <div className="ll-nav-label">{t("nav.operate")}</div>
            {operateNav.map((it) => {
              const Icon = it.icon;
              return (
                <button key={it.key} className={`ll-nav-item ${page === it.key ? "active" : ""}`} onClick={() => setPage(it.key)}>
                  <Icon size={15} strokeWidth={1.75} />
                  <span className="ll-nav-text">{it.label}</span>
                  {it.badge !== undefined && it.badge > 0 && (
                    <span className={`ll-nav-badge ${it.red ? "red" : ""}`}>{it.badge}</span>
                  )}
                </button>
              );
            })}
          </div>
        </div>

        <div className="ll-sidebar-foot">
          {overview && (
            <div className="ll-sys-strip" onClick={() => setPage("overview")} title={overview.gateway.board_model}>
              <span className={`ll-dot ${overview.gateway.health.grade === "healthy" ? "ok" : "warn"}`} />
              <div className="ll-sys-meta">
                <span className="ll-sys-host mono">{overview.gateway.hostname || "gateway"}</span>
                <span className="ll-sys-sub mono">
                  CPU {overview.gateway.cpu_percent.value !== null ? `${overview.gateway.cpu_percent.value.toFixed(0)}%` : "—"}
                  {overview.active_exit_name ? ` · ${overview.active_exit_name}` : ""}
                </span>
              </div>
            </div>
          )}
          {me.demo_mode && <div className="ll-demo-tag">{t("demo.badge")}</div>}
        </div>
      </nav>

      {/* Right Workspace Column */}
      <div className="ll-workspace">
        <header className="ll-topbar">
          <div className="ll-topbar-left">
            <div className="ll-mobile-brand" onClick={() => setPage("overview")}>
              <div className="ll-brand-mark"><Network size={13} strokeWidth={2.2} /></div>
              <span>LinkLab</span>
            </div>
            <div className="ll-breadcrumb">
              <span className="ll-breadcrumb-root">LinkLab</span>
              <span className="ll-breadcrumb-sep">/</span>
              <span className="ll-breadcrumb-cur">{currentNavLabel}</span>
            </div>
          </div>

          <div className="ll-topbar-right">
            <button className="ll-cmd-trigger" title="Quick search (Ctrl+K)" onClick={() => setPaletteOpen(true)}>
              <Search size={13} />
              <span>{lang === "zh" ? "快速跳转…" : "Search…"}</span>
              <kbd className="ll-cmd-kbd">⌘K</kbd>
            </button>
            <button className="ll-live-chip mono" title={live ? "Pause live updates" : "Resume live updates"} onClick={() => setLive((v) => !v)}>
              <span className={`ll-dot ${live ? "ok" : ""}`} />
              <span>{live ? "Live" : "Paused"}</span>
              {live ? <Pause size={11} /> : <Play size={11} />}
            </button>
            <button className="ll-icon-btn" title="Switch Language (EN/中文)" onClick={() => setLang((l) => (l === "en" ? "zh" : "en"))}>
              <Languages size={15} strokeWidth={1.75} />
            </button>
            <button className="ll-icon-btn" title="Toggle Theme" onClick={() => setTheme((th) => (th === "light" ? "dark" : "light"))}>
              {theme === "light" ? <Moon size={15} strokeWidth={1.75} /> : <Sun size={15} strokeWidth={1.75} />}
            </button>
            <span className="ll-user-tag ll-hide-mobile">
              {me.user.username} · {isAdmin ? t("role.admin") : t("role.viewer")}
            </span>
            <button className="ll-icon-btn" title={t("auth.logout")} onClick={() => void logout()}><LogOut size={15} strokeWidth={1.75} /></button>
          </div>
        </header>

        <main className="ll-main">
          {me.demo_mode && (
            <div className="ll-show-mobile" style={{ marginBottom: 10, width: "100%", justifyContent: "center" }}>
              <span className="ll-demo-tag">{t("demo.badge")}</span>
            </div>
          )}
          {page === "overview" && <OverviewPage data={overview} onNavigate={navigate} t={t} />}
          {page === "topology" && <TopologyPage isAdmin={isAdmin} t={t} />}
          {page === "devices" && <DevicesPage caps={overview?.capabilities || null} isAdmin={isAdmin} t={t} />}
          {page === "nodes" && <NodesPage isAdmin={isAdmin} t={t} />}
          {page === "diagnostics" && <DiagnosticsPage isAdmin={isAdmin} t={t} />}
          {page === "policies" && <PoliciesPage caps={overview?.capabilities || null} isAdmin={isAdmin} t={t} />}
          {page === "updates" && <UpdatesPage isAdmin={isAdmin} demoMode={me.demo_mode} t={t} />}
          {page === "history" && <HistoryPage isAdmin={isAdmin} t={t} />}
          {page === "settings" && (
            <SettingsPage
              caps={overview?.capabilities || null}
              isAdmin={isAdmin}
              theme={theme}
              lang={lang}
              onTheme={setTheme}
              onLang={setLang}
              t={t}
            />
          )}
        </main>
      </div>

      {/* Mobile Floating Bottom Dock */}
      <nav className="ll-mobile-dock" aria-label="Mobile navigation">
        <button className={`ll-dock-btn ${page === "overview" ? "active" : ""}`} onClick={() => setPage("overview")}><Home size={18} strokeWidth={1.7} /><span>{t("nav.overview").slice(0, 8)}</span></button>
        <button className={`ll-dock-btn ${page === "nodes" ? "active" : ""}`} onClick={() => setPage("nodes")}><Server size={18} strokeWidth={1.7} /><span>Nodes</span></button>
        <button className={`ll-dock-btn ${page === "devices" ? "active" : ""}`} onClick={() => setPage("devices")}><Monitor size={18} strokeWidth={1.7} /><span>Clients</span></button>
        <button className={`ll-dock-btn ${page === "topology" ? "active" : ""}`} onClick={() => setPage("topology")}><Network size={18} strokeWidth={1.7} /><span>Map</span></button>
        <button className={`ll-dock-btn ${moreDrawer ? "active" : ""}`} onClick={() => setMoreDrawer(true)}><Menu size={18} strokeWidth={1.7} /><span>More</span></button>
      </nav>

      {moreDrawer && (
        <div className="ll-drawer-backdrop" onClick={() => setMoreDrawer(false)}>
          <div className="ll-drawer" style={{ width: "min(300px, 85vw)" }} onClick={(e) => e.stopPropagation()}>
            <div className="ll-drawer-head">
              <strong>{t("nav.operate")}</strong>
              <button className="ll-icon-btn" onClick={() => setMoreDrawer(false)}><X size={16} /></button>
            </div>
            <div className="ll-drawer-body" style={{ gap: 4 }}>
              {operateNav.map((it) => {
                const Icon = it.icon;
                return (
                  <button key={it.key} className={`ll-nav-item ${page === it.key ? "active" : ""}`} onClick={() => navigate(it.key)}>
                    <Icon size={15} strokeWidth={1.75} />
                    <span>{it.label}</span>
                  </button>
                );
              })}
            </div>
          </div>
        </div>
      )}

      <CommandPalette open={paletteOpen} onClose={() => setPaletteOpen(false)} items={paletteItems} />
    </div>
  );
}
export default App;
