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
        return true;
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
    const props = { size: 14, strokeWidth: 1.7 };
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
            const isConnectedToSel = e.source === selectedId || e.target === selectedId;
            const dimmed = spotlight && !isConnectedToSel;
            const activeTunnel = e.medium === "tunnel" && e.status === "active";
            const isWifi = e.medium === "wifi_5g" || e.medium === "wifi_24g";
            const stroke = activeTunnel
              ? "var(--ll-blue)"
              : e.origin === "planned"
              ? "var(--ll-ink-off)"
              : isWifi
              ? "var(--ll-green)"
              : "var(--ll-border-strong)";
            const edgeOpacity = dimmed ? 0.14 : isWifi && !isConnectedToSel ? 0.45 : 1;
            const mx = (p1[0] + p2[0]) / 2;
            const my = (p1[1] + p2[1]) / 2;
            const speedLbl = e.link_speed_mbps ? (e.link_speed_mbps >= 1000 ? `${e.link_speed_mbps / 1000}G` : `${e.link_speed_mbps}M`) : e.label;
            return (
              <g key={e.id} opacity={edgeOpacity}>
                <path
                  d={`M${p1[0]},${p1[1]} C${mx},${p1[1]} ${mx},${p2[1]} ${p2[0]},${p2[1]}`}
                  fill="none"
                  stroke={stroke}
                  strokeWidth={activeTunnel ? 2 : 1.25}
                  strokeDasharray={activeTunnel ? "6 4" : e.origin === "planned" ? "4 4" : isWifi ? "3 3" : undefined}
                  className={activeTunnel ? "ll-edge-flow" : undefined}
                />
                {speedLbl && (
                  <g transform={`translate(${mx},${my})`}>
                    <rect
                      x={-24}
                      y={-8.5}
                      width={48}
                      height={17}
                      rx={4}
                      fill="var(--ll-surface)"
                      stroke={activeTunnel ? "var(--ll-blue)" : "var(--ll-border)"}
                      strokeWidth={0.9}
                    />
                    <text
                      textAnchor="middle"
                      y={3.5}
                      fontSize={9.5}
                      fontWeight={activeTunnel ? 600 : 500}
                      fill={activeTunnel ? "var(--ll-blue)" : "var(--ll-ink-2)"}
                      fontFamily="var(--ll-font-mono)"
                    >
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
            const isGateway = n.kind === "gateway";
            const dotColor =
              n.status === "online" || n.status === "active"
                ? "var(--ll-green)"
                : n.status === "degraded"
                ? "var(--ll-amber)"
                : n.status === "offline"
                ? "var(--ll-red)"
                : "var(--ll-ink-off)";
            const cardW = n.kind === "client" ? 164 : isGateway ? 182 : 172;
            const cardH = n.kind === "client" ? 42 : isGateway ? 54 : 48;
            const bgFill = isGateway
              ? "var(--ll-chassis-bg)"
              : isSel
              ? "var(--ll-selected)"
              : "var(--ll-surface)";
            const strokeColor = isSel
              ? "var(--ll-blue)"
              : isGateway
              ? "var(--ll-chassis-border)"
              : n.origin === "planned"
              ? "var(--ll-ink-off)"
              : "var(--ll-border)";
            const titleColor = isGateway ? "var(--ll-chassis-ink)" : "var(--ll-ink)";
            const subColor = isGateway ? "var(--ll-chassis-muted)" : "var(--ll-ink-3)";
            const iconColor = isGateway ? "var(--ll-chassis-ink)" : isSel ? "var(--ll-blue)" : "var(--ll-ink-2)";
            return (
              <g
                key={n.id}
                transform={`translate(${pos[0] - cardW / 2}, ${pos[1] - cardH / 2})`}
                opacity={dimmed ? 0.2 : 1}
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
                  rx={isGateway ? 8 : 6}
                  fill={bgFill}
                  stroke={strokeColor}
                  strokeWidth={isSel ? 1.8 : 1}
                  strokeDasharray={n.origin === "planned" ? "4 3" : undefined}
                />
                <g transform={`translate(11, ${cardH / 2 - 7})`} color={iconColor}>
                  {renderIcon(n)}
                </g>
                <text x={32} y={cardH / 2 - 3} fontSize={11.5} fontWeight={600} fill={titleColor}>
                  {n.label.length > 17 ? n.label.slice(0, 16) + "…" : n.label}
                </text>
                <text x={32} y={cardH / 2 + 12} fontSize={9.5} fill={subColor} fontFamily="var(--ll-font-mono)">
                  {n.kind === "client" && n.live_rx_bps ? `↓${formatBps(n.live_rx_bps)}` : (n.subtitle || n.ip || n.origin).slice(0, 21)}
                </text>
                <circle cx={cardW - 10} cy={11} r={3} fill={dotColor} />
              </g>
            );
          })}
        </g>
      </svg>

      <div className="ll-topo-toolbar">
        <button className="ll-icon-btn" title="Zoom in" onClick={() => setZoom((z) => Math.min(2, z + 0.15))}><ZoomIn size={13} /></button>
        <button className="ll-icon-btn" title="Zoom out" onClick={() => setZoom((z) => Math.max(0.5, z - 0.15))}><ZoomOut size={13} /></button>
        <button className="ll-icon-btn" title="Reset view" onClick={() => { setZoom(1); setPan({ x: 0, y: 0 }); }}><Maximize2 size={13} /></button>
      </div>
    </div>
  );
}
