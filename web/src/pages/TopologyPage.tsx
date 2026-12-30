import { useEffect, useState } from "react";
import { GitCommitHorizontal, Plus, Upload, X } from "lucide-react";
import { apiRequest } from "../api";
import type { TopoNode, TopologyGraph } from "../types";
import { TopologyCanvas } from "../components/TopologyCanvas";

interface Props {
  isAdmin: boolean;
  t: (k: string) => string;
}

export function TopologyPage({ isAdmin, t }: Props) {
  const [graph, setGraph] = useState<TopologyGraph | null>(null);
  const [tab, setTab] = useState<"topology" | "floorplan">("topology");
  const [selected, setSelected] = useState<TopoNode | null>(null);
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState<"all" | "online" | "offline">("all");
  const [connFilter, setConnFilter] = useState<"all" | "wired" | "wifi_5g" | "wifi_24g" | "vps">("all");
  const [collapseClients, setCollapseClients] = useState(false);
  const [linkOpen, setLinkOpen] = useState(false);
  const [linkSource, setLinkSource] = useState("");
  const [linkTarget, setLinkTarget] = useState("");
  const [linkOrigin, setLinkOrigin] = useState<"user_confirmed" | "planned">("user_confirmed");
  const [linkMedium, setLinkMedium] = useState("ethernet");
  const [linkLabel, setLinkLabel] = useState("");
  const [floorplan, setFloorplan] = useState<{ configured: boolean; floorplan: unknown }>({ configured: false, floorplan: null });
  const [fpMsg, setFpMsg] = useState("");

  const load = async () => {
    const g = await apiRequest<TopologyGraph>("/api/v1/topology");
    setGraph(g);
    if (!linkSource && g.nodes.length >= 2) {
      setLinkSource(g.nodes[0].id);
      setLinkTarget(g.nodes[1].id);
    }
    const fp = await apiRequest<{ configured: boolean; floorplan: unknown }>("/api/v1/topology/floorplan");
    setFloorplan(fp);
  };

  useEffect(() => {
    void load();
  }, []);

  const savePositions = async (positions: Record<string, [number, number]>) => {
    if (!isAdmin) return;
    await apiRequest("/api/v1/topology/layout", {
      method: "PUT",
      body: JSON.stringify({ positions }),
    });
  };

  const confirmEdge = async () => {
    if (!isAdmin || !linkSource || !linkTarget || linkSource === linkTarget) return;
    await apiRequest("/api/v1/topology/confirm-edge", {
      method: "POST",
      body: JSON.stringify({ source: linkSource, target: linkTarget, origin: linkOrigin, medium: linkMedium, label: linkLabel }),
    });
    setLinkOpen(false);
    setLinkLabel("");
    await load();
  };

  const handleImportFloorplan = async (file: File | undefined) => {
    if (!file || !isAdmin) return;
    try {
      const text = await file.text();
      const parsed = JSON.parse(text);
      await apiRequest("/api/v1/topology/floorplan", { method: "PUT", body: JSON.stringify(parsed) });
      setFpMsg("Floor plan imported.");
      void load();
    } catch {
      setFpMsg("Invalid JSON floor plan file.");
    }
  };

  return (
    <div className="ll-page">
      <div className="ll-page-head">
        <div className="ll-row">
          <h1 className="ll-page-title">{t("nav.topology")}</h1>
          <div className="ll-seg">
            <button className={`ll-seg-btn ${tab === "topology" ? "active" : ""}`} onClick={() => setTab("topology")}>{t("topo.graph")}</button>
            <button className={`ll-seg-btn ${tab === "floorplan" ? "active" : ""}`} onClick={() => setTab("floorplan")}>{t("topo.floorplan")}</button>
          </div>
        </div>
        {tab === "topology" && (
          <div className="ll-row">
            <span className="ll-pill ok">{t("topo.legendSolid")}</span>
            <span className="ll-pill">{t("topo.legendDashed")}</span>
            <span className="ll-pill blue">{t("topo.legendTunnel")}</span>
            {isAdmin && (
              <button className="ll-btn ll-btn-primary" onClick={() => setLinkOpen(true)}>
                <Plus size={13} /> {t("topo.addLink")}
              </button>
            )}
          </div>
        )}
      </div>

      {tab === "topology" && (
        <>
          <div className="ll-card ll-card-tight">
            <div className="ll-row-between">
              <div className="ll-row">
                <input
                  className="ll-input"
                  style={{ width: 200 }}
                  placeholder={t("search.placeholder")}
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                />
                <div className="ll-seg">
                  {(["all", "wired", "wifi_5g", "wifi_24g", "vps"] as const).map((k) => (
                    <button key={k} className={`ll-seg-btn ${connFilter === k ? "active" : ""}`} onClick={() => setConnFilter(k)}>
                      {k === "all" ? t("common.all") : k === "wifi_5g" ? "5G" : k === "wifi_24g" ? "2.4G" : k === "vps" ? "VPS" : "Wired"}
                    </button>
                  ))}
                </div>
                <select className="ll-select" value={statusFilter} onChange={(e) => setStatusFilter(e.target.value as "all" | "online" | "offline")}>
                  <option value="all">{t("common.all")} {t("common.status")}</option>
                  <option value="online">{t("common.online")}</option>
                  <option value="offline">{t("common.offline")}</option>
                </select>
                <button className="ll-btn" style={{ height: 30 }} onClick={() => setCollapseClients((v) => !v)}>
                  <GitCommitHorizontal size={13} />
                  {collapseClients ? t("topo.expandClients") : t("topo.collapseClients")}
                </button>
              </div>
              {graph && (
                <span className="ll-small ll-muted mono">
                  {graph.nodes.length} nodes · {graph.edges.length} links
                </span>
              )}
            </div>
          </div>

          <div style={{ display: "grid", gridTemplateColumns: selected ? "minmax(0,1fr) 290px" : "1fr", gap: 16 }}>
            {graph ? (
              <TopologyCanvas
                graph={graph}
                selectedId={selected?.id || null}
                onSelect={setSelected}
                onSavePositions={savePositions}
                filterText={search}
                filterStatus={statusFilter}
                filterConn={connFilter}
                collapseClients={collapseClients}
              />
            ) : (
              <div className="ll-card ll-empty">{t("common.loading")}</div>
            )}

            {selected && (
              <div className="ll-card">
                <div className="ll-card-head">
                  <h2 className="ll-card-title">{selected.label}</h2>
                  <button className="ll-icon-btn" onClick={() => setSelected(null)}><X size={15} /></button>
                </div>
                <div className="ll-kv-list">
                  <div className="ll-kv-row"><span className="ll-muted">Kind</span><span className="ll-pill">{selected.kind}</span></div>
                  <div className="ll-kv-row"><span className="ll-muted">{t("common.status")}</span><span className={`ll-pill ${selected.status === "online" ? "ok" : ""}`}>{selected.status}</span></div>
                  <div className="ll-kv-row"><span className="ll-muted">Origin</span><span className="ll-pill blue">{selected.origin}</span></div>
                  <div className="ll-kv-row"><span className="ll-muted">IP</span><span className="mono">{selected.ip || "—"}</span></div>
                  {selected.mac && <div className="ll-kv-row"><span className="ll-muted">MAC</span><span className="mono">{selected.mac}</span></div>}
                  {selected.rssi_dbm !== undefined && <div className="ll-kv-row"><span className="ll-muted">{t("dev.signal")}</span><span className="mono">{selected.rssi_dbm} dBm</span></div>}
                  <div className="ll-kv-row" style={{ flexDirection: "column", alignItems: "flex-start", gap: 4 }}>
                    <span className="ll-muted">Provenance</span>
                    <span className="ll-small">{selected.provenance_note}</span>
                  </div>
                </div>
              </div>
            )}
          </div>
        </>
      )}

      {tab === "floorplan" && (
        <div className="ll-card">
          <div className="ll-card-head">
            <h2 className="ll-card-title">{t("topo.floorplan")} & RF Coverage</h2>
            {isAdmin && (
              <label className="ll-btn" style={{ cursor: "pointer" }}>
                <Upload size={13} />
                Import JSON
                <input type="file" accept=".json" hidden onChange={(e) => void handleImportFloorplan(e.target.files?.[0])} />
              </label>
            )}
          </div>
          {fpMsg && <div className="ll-banner ok" style={{ marginBottom: 12 }}>{fpMsg}</div>}
          {!floorplan.configured ? (
            <div className="ll-empty">
              No floor plan or RF calibration measurements have been imported. LinkLab does not fabricate synthetic heatmaps or wall layouts.
            </div>
          ) : (
            <pre className="ll-code-log">{JSON.stringify(floorplan.floorplan, null, 2)}</pre>
          )}
        </div>
      )}

      {linkOpen && graph && (
        <div className="ll-modal-backdrop" onClick={() => setLinkOpen(false)}>
          <div className="ll-modal" onClick={(e) => e.stopPropagation()}>
            <div className="ll-modal-head">{t("topo.addLink")}</div>
            <div className="ll-modal-body">
              <div className="ll-grid-2">
                <div className="ll-field">
                  <label>Source Node</label>
                  <select className="ll-select" value={linkSource} onChange={(e) => setLinkSource(e.target.value)}>
                    {graph.nodes.map((n) => <option key={n.id} value={n.id}>{n.label}</option>)}
                  </select>
                </div>
                <div className="ll-field">
                  <label>Target Node</label>
                  <select className="ll-select" value={linkTarget} onChange={(e) => setLinkTarget(e.target.value)}>
                    {graph.nodes.map((n) => <option key={n.id} value={n.id}>{n.label}</option>)}
                  </select>
                </div>
              </div>
              <div className="ll-grid-2">
                <div className="ll-field">
                  <label>Origin</label>
                  <select className="ll-select" value={linkOrigin} onChange={(e) => setLinkOrigin(e.target.value as "user_confirmed" | "planned")}>
                    <option value="user_confirmed">user_confirmed (solid)</option>
                    <option value="planned">planned (dashed)</option>
                  </select>
                </div>
                <div className="ll-field">
                  <label>Medium</label>
                  <select className="ll-select" value={linkMedium} onChange={(e) => setLinkMedium(e.target.value)}>
                    <option value="ethernet">ethernet</option>
                    <option value="wifi_5g">wifi_5g</option>
                    <option value="tunnel">tunnel</option>
                  </select>
                </div>
              </div>
              <div className="ll-field">
                <label>Link Label (optional)</label>
                <input className="ll-input" value={linkLabel} onChange={(e) => setLinkLabel(e.target.value)} placeholder="e.g. 2.5G DAC or Planned fiber" />
              </div>
            </div>
            <div className="ll-modal-foot">
              <button className="ll-btn" onClick={() => setLinkOpen(false)}>{t("common.cancel")}</button>
              <button className="ll-btn ll-btn-primary" disabled={!linkSource || !linkTarget || linkSource === linkTarget} onClick={() => void confirmEdge()}>{t("common.save")}</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
