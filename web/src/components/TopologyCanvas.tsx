import React, { useMemo, useRef, useState } from "react";
import { Globe, Monitor, Router, Server, Smartphone, Wifi, ZoomIn, ZoomOut, Maximize2, Shield } from "lucide-react";
import type { TopoEdge, TopoNode, TopologyGraph } from "../types";
import { formatBps } from "../format";

interface Props {
  graph: TopologyGraph;
  selectedId: string | null;
  onSelect: (node: TopoNode | null) => void;
  onSavePositions?: (pos: Record<string, [number, number]>) => void;
  filterText?: string;
  filterStatus?: "all" | "online" | "offline";
  filterConn?: "all" | "wired" | "wifi_5g" | "wifi_24g" | "vps";
  collapseClients?: boolean;
}

export function TopologyCanvas({
  graph,
  selectedId,
  onSelect,
  onSavePositions,
  filterText = "",
  filterStatus = "all",
  filterConn = "all",
  collapseClients = false,
}: Props) {
  const [zoom, setZoom] = useState(1);
  const [pan, setPan] = useState({ x: 0, y: 0 });
  const [overrides, setOverrides] = useState<Record<string, [number, number]>>({});
  const [dragState, setDragState] = useState<{ id: string | null; startX: number; startY: number; origX: number; origY: number } | null>(null);
  const svgRef = useRef<SVGSVGElement | null>(null);

  const visibleNodes = useMemo(() => {
    const q = filterText.trim().toLowerCase();
    return graph.nodes.filter((n) => {
      if (n.kind === "client") {
        if (collapseClients) return false;
        if (filterStatus === "online" && n.status !== "online") return false;
        if (filterStatus === "offline" && n.status === "online") return false;
        if (filterConn === "wired" && n.conn_type !== "wired") return false;
        if (filterConn === "wifi_5g" && n.conn_type !== "wifi_5g") return false;
        if (filterConn === "wifi_24g" && n.conn_type !== "wifi_24g") return false;
        if (filterConn === "vps") return false;
      } else if (n.kind === "vps" && filterConn !== "all" && filterConn !== "vps") {
        return true; // keep infrastructure context visible
      }
      if (q && !(n.label + " " + (n.ip || "") + " " + (n.subtitle || "")).toLowerCase().includes(q)) {
        return n.kind === "gateway" || n.kind === "router" || n.kind === "modem";
      }
      return true;
    });
  }, [graph.nodes, filterText, filterStatus, filterConn, collapseClients]);

  const posMap = useMemo(() => {
    const m: Record<string, [number, number]> = {};
    visibleNodes.forEach((n, i) => {
      if (overrides[n.id]) {
        m[n.id] = overrides[n.id];
      } else if (typeof n.x === "number" && typeof n.y === "number") {
        m[n.id] = [n.x, n.y];
      } else {
        m[n.id] = [140 + (i % 5) * 180, 100 + Math.floor(i / 5) * 110];
      }
    });
    return m;
  }, [visibleNodes, overrides]);

  const visibleIDs = useMemo(() => new Set(visibleNodes.map((n) => n.id)), [visibleNodes]);
  const visibleEdges = useMemo(() => graph.edges.filter((e) => visibleIDs.has(e.source) && visibleIDs.has(e.target)), [graph.edges, visibleIDs]);

  // 1-hop neighborhood spotlight
  const spotlight = useMemo(() => {
    if (!selectedId) return null;
    const set = new Set<string>([selectedId]);
    for (const e of visibleEdges) {
      if (e.source === selectedId) set.add(e.target);
      if (e.target === selectedId) set.add(e.source);
    }
    return set;
  }, [selectedId, visibleEdges]);

  const handlePointerMove = (e: React.PointerEvent) => {
    if (!dragState) return;
    const dx = (e.clientX - dragState.startX) / zoom;
    const dy = (e.clientY - dragState.startY) / zoom;
    if (dragState.id === null) {
      setPan({ x: dragState.origX + dx * zoom, y: dragState.origY + dy * zoom });
    } else {
      setOverrides((prev) => ({
        ...prev,
        [dragState.id!]: [dragState.origX + dx, dragState.origY + dy],
      }));
    }
  };

  const handlePointerUp = () => {
    if (dragState?.id && onSavePositions && overrides[dragState.id]) {
      onSavePositions({ [dragState.id]: overrides[dragState.id] });
    }
    setDragState(null);
  };

  const renderIcon = (n: TopoNode) => {
    const props = { size: 15, strokeWidth: 1.8 };
    switch (n.kind) {
      case "modem": return <Globe {...props} />;
      case "router": return <Shield {...props} />;
      case "gateway": return <Router {...props} />;
      case "ap": return <Wifi {...props} />;
      case "vps": return <Server {...props} />;
      default:
        return n.device_type === "phone" || n.device_type === "tablet" ? <Smartphone {...props} /> : <Monitor {...props} />;
    }
  };

  return (
    <div className="ll-topo-wrap" style={{ height: 590 }}>
      <svg
        ref={svgRef}
        viewBox="0 0 1160 600"
        preserveAspectRatio="xMidYMid meet"
        style={{ width: "100%", height: "100%", display: "block", cursor: dragState ? "grabbing" : "grab", userSelect: "none" }}
        onPointerDown={(e) => {
          if ((e.target as Element).tagName === "svg") {
            onSelect(null);
            setDragState({ id: null, startX: e.clientX, startY: e.clientY, origX: pan.x, origY: pan.y });
          }
        }}
        onPointerMove={handlePointerMove}
        onPointerUp={handlePointerUp}
        onPointerLeave={handlePointerUp}
      >
        <g transform={`translate(${pan.x}, ${pan.y}) scale(${zoom})`}>
          {visibleEdges.map((e: TopoEdge) => {
            const p1 = posMap[e.source];
            const p2 = posMap[e.target];
            if (!p1 || !p2) return null;
            const dimmed = spotlight && !(e.source === selectedId || e.target === selectedId);
            const activeTunnel = e.medium === "tunnel" && e.status === "active";
            const stroke = activeTunnel
              ? "var(--ll-blue)"
              : e.origin === "planned"
              ? "var(--ll-ink-off)"
              : e.medium === "wifi_5g" || e.medium === "wifi_24g"
              ? "var(--ll-green)"
              : "var(--ll-border-strong)";
            const mx = (p1[0] + p2[0]) / 2;
            const my = (p1[1] + p2[1]) / 2;
            const speedLbl = e.link_speed_mbps ? (e.link_speed_mbps >= 1000 ? `${e.link_speed_mbps / 1000}G` : `${e.link_speed_mbps}M`) : e.label;
            return (
              <g key={e.id} opacity={dimmed ? 0.16 : 1}>
                <path
                  d={`M${p1[0]},${p1[1]} C${mx},${p1[1]} ${mx},${p2[1]} ${p2[0]},${p2[1]}`}
                  fill="none"
                  stroke={stroke}
                  strokeWidth={activeTunnel ? 2.4 : 1.4}
                  strokeDasharray={e.origin === "planned" ? "5 5" : e.medium.startsWith("wifi") ? "4 3" : undefined}
                />
                {speedLbl && (
                  <g transform={`translate(${mx},${my})`}>
                    <rect x={-23} y={-9} width={46} height={18} rx={9} fill="var(--ll-surface)" stroke="var(--ll-hairline)" />
                    <text textAnchor="middle" y={4} fontSize={10} fill="var(--ll-ink-2)" fontFamily="var(--ll-font-mono)">
                      {speedLbl}
                    </text>
                  </g>
                )}
              </g>
            );
          })}

          {visibleNodes.map((n) => {
            const pos = posMap[n.id];
            if (!pos) return null;
            const dimmed = spotlight && !spotlight.has(n.id);
            const isSel = selectedId === n.id;
            const dotColor =
              n.status === "online" || n.status === "active"
                ? "var(--ll-green)"
                : n.status === "degraded"
                ? "var(--ll-amber)"
                : n.status === "offline"
                ? "var(--ll-red)"
                : "var(--ll-ink-off)";
            const cardW = n.kind === "client" ? 164 : 172;
            const cardH = n.kind === "client" ? 42 : 48;
            return (
              <g
                key={n.id}
                transform={`translate(${pos[0] - cardW / 2}, ${pos[1] - cardH / 2})`}
                opacity={dimmed ? 0.22 : 1}
                style={{ cursor: "pointer" }}
                onPointerDown={(e) => {
                  e.stopPropagation();
                  onSelect(n);
                  setDragState({ id: n.id, startX: e.clientX, startY: e.clientY, origX: pos[0], origY: pos[1] });
                }}
              >
                <rect
                  width={cardW}
                  height={cardH}
                  rx={9}
                  fill={isSel ? "var(--ll-selected)" : "var(--ll-surface)"}
                  stroke={isSel ? "var(--ll-blue)" : n.origin === "planned" ? "var(--ll-ink-off)" : "var(--ll-border)"}
                  strokeWidth={isSel ? 1.8 : 1}
                  strokeDasharray={n.origin === "planned" ? "4 3" : undefined}
                />
                <g transform={`translate(10, ${cardH / 2 - 7})`} color={isSel ? "var(--ll-blue)" : "var(--ll-ink-2)"}>
                  {renderIcon(n)}
                </g>
                <text x={30} y={cardH / 2 - 3} fontSize={11.5} fontWeight={600} fill="var(--ll-ink)">
                  {n.label.length > 17 ? n.label.slice(0, 16) + "…" : n.label}
                </text>
                <text x={30} y={cardH / 2 + 12} fontSize={10} fill="var(--ll-ink-3)" fontFamily="var(--ll-font-mono)">
                  {n.kind === "client" && n.live_rx_bps ? `↓${formatBps(n.live_rx_bps)}` : (n.subtitle || n.ip || n.origin).slice(0, 20)}
                </text>
                <circle cx={cardW - 10} cy={11} r={3.5} fill={dotColor} />
              </g>
            );
          })}
        </g>
      </svg>

      <div className="ll-topo-toolbar">
        <button className="ll-icon-btn" title="Zoom in" onClick={() => setZoom((z) => Math.min(2, z + 0.15))}><ZoomIn size={14} /></button>
        <button className="ll-icon-btn" title="Zoom out" onClick={() => setZoom((z) => Math.max(0.5, z - 0.15))}><ZoomOut size={14} /></button>
        <button className="ll-icon-btn" title="Reset view" onClick={() => { setZoom(1); setPan({ x: 0, y: 0 }); }}><Maximize2 size={14} /></button>
      </div>
    </div>
  );
}
