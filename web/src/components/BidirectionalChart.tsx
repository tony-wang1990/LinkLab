import { useId, useMemo, useState } from "react";
import type { ThroughputPoint } from "../types";
import { formatBps, formatShortTime } from "../format";

interface Props {
  points: ThroughputPoint[];
  height?: number;
  uploadLabel?: string;
  downloadLabel?: string;
}

function buildSmoothPath(coords: Array<[number, number]>): string {
  if (coords.length === 0) return "";
  if (coords.length === 1) return `M${coords[0][0].toFixed(1)},${coords[0][1].toFixed(1)}`;
  let d = `M${coords[0][0].toFixed(1)},${coords[0][1].toFixed(1)}`;
  for (let i = 0; i < coords.length - 1; i++) {
    const p0 = coords[Math.max(0, i - 1)];
    const p1 = coords[i];
    const p2 = coords[i + 1];
    const p3 = coords[Math.min(coords.length - 1, i + 2)];
    const cp1x = p1[0] + (p2[0] - p0[0]) / 6;
    const cp1y = p1[1] + (p2[1] - p0[1]) / 6;
    const cp2x = p2[0] - (p3[0] - p1[0]) / 6;
    const cp2y = p2[1] - (p3[1] - p1[1]) / 6;
    d += ` C${cp1x.toFixed(1)},${cp1y.toFixed(1)} ${cp2x.toFixed(1)},${cp2y.toFixed(1)} ${p2[0].toFixed(1)},${p2[1].toFixed(1)}`;
  }
  return d;
}

export function BidirectionalChart({ points, height = 210, uploadLabel = "Upload", downloadLabel = "Download" }: Props) {
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);
  const uid = useId().replace(/:/g, "");

  const maxRate = useMemo(() => {
    let m = 1_000_000;
    for (const p of points) {
      if (p.wan_rx_bps > m) m = p.wan_rx_bps;
      if (p.wan_tx_bps > m) m = p.wan_tx_bps;
    }
    return m * 1.15;
  }, [points]);

  if (!points.length) {
    return (
      <div className="ll-empty" style={{ height }}>
        No throughput samples recorded yet.
      </div>
    );
  }

  const w = 800;
  const padL = 6;
  const padR = 78;
  const padT = 14;
  const padB = 24;
  const plotW = w - padL - padR;
  const plotH = height - padT - padB;
  const baseY = padT + plotH;

  const sx = (i: number) => (points.length <= 1 ? padL + plotW / 2 : padL + (i / (points.length - 1)) * plotW);
  const sy = (v: number) => padT + (1 - Math.max(0, v) / maxRate) * plotH;

  const rxCoords: Array<[number, number]> = points.map((p, i) => [sx(i), sy(p.wan_rx_bps)]);
  const txCoords: Array<[number, number]> = points.map((p, i) => [sx(i), sy(p.wan_tx_bps)]);

  const rxLine = buildSmoothPath(rxCoords);
  const txLine = buildSmoothPath(txCoords);
  const firstX = sx(0).toFixed(1);
  const lastX = sx(points.length - 1).toFixed(1);
  const rxArea = `${rxLine} L${lastX},${baseY.toFixed(1)} L${firstX},${baseY.toFixed(1)} Z`;
  const txArea = `${txLine} L${lastX},${baseY.toFixed(1)} L${firstX},${baseY.toFixed(1)} Z`;

  const hovered = hoverIdx !== null && points[hoverIdx] ? points[hoverIdx] : null;
  const labelIndexes =
    points.length <= 1
      ? [0]
      : points.length < 6
        ? [0, points.length - 1]
        : [0, Math.floor(points.length * 0.33), Math.floor(points.length * 0.66), points.length - 1].filter(
            (v, i, arr) => i === 0 || v > arr[i - 1],
          );

  return (
    <div style={{ position: "relative", width: "100%" }}>
      <svg
        viewBox={`0 0 ${w} ${height}`}
        style={{ width: "100%", height, display: "block" }}
        onMouseLeave={() => setHoverIdx(null)}
        onMouseMove={(e) => {
          const rect = e.currentTarget.getBoundingClientRect();
          const relX = ((e.clientX - rect.left) / rect.width) * w;
          const t = Math.max(0, Math.min(1, (relX - padL) / Math.max(1, plotW)));
          setHoverIdx(Math.round(t * (points.length - 1)));
        }}
      >
        <defs>
          <linearGradient id={`dn-${uid}`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="var(--ll-down)" stopOpacity="0.19" />
            <stop offset="100%" stopColor="var(--ll-down)" stopOpacity="0" />
          </linearGradient>
          <linearGradient id={`up-${uid}`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="var(--ll-up)" stopOpacity="0.12" />
            <stop offset="100%" stopColor="var(--ll-up)" stopOpacity="0" />
          </linearGradient>
        </defs>

        {/* Precision horizontal gridlines & right Y-axis labels */}
        {[0, 0.5, 1].map((frac) => {
          const y = padT + frac * plotH;
          const val = maxRate * (1 - frac);
          return (
            <g key={frac}>
              <line
                x1={padL}
                y1={y}
                x2={padL + plotW}
                y2={y}
                stroke={frac === 1 ? "var(--ll-border)" : "var(--ll-hairline)"}
                strokeDasharray={frac === 1 ? undefined : "2 4"}
                strokeWidth={1}
              />
              <text
                x={padL + plotW + 8}
                y={y + 3.5}
                fill="var(--ll-ink-3)"
                fontSize={10}
                fontFamily="var(--ll-font-mono)"
              >
                {val < 1000 ? "0" : formatBps(val)}
              </text>
            </g>
          );
        })}

        {/* Download area + line */}
        <path d={rxArea} fill={`url(#dn-${uid})`} />
        <path d={rxLine} fill="none" stroke="var(--ll-down)" strokeWidth={1.8} strokeLinejoin="round" strokeLinecap="round" />

        {/* Upload area + line */}
        <path d={txArea} fill={`url(#up-${uid})`} />
        <path d={txLine} fill="none" stroke="var(--ll-up)" strokeWidth={1.5} strokeLinejoin="round" strokeLinecap="round" />

        {/* Hover hairline crosshair + data markers */}
        {hoverIdx !== null && hovered && (
          <g>
            <line
              x1={sx(hoverIdx)}
              y1={padT}
              x2={sx(hoverIdx)}
              y2={baseY}
              stroke="var(--ll-border-strong)"
              strokeWidth={1}
              strokeDasharray="2 3"
            />
            <circle cx={sx(hoverIdx)} cy={sy(hovered.wan_rx_bps)} r={3.5} fill="var(--ll-surface)" stroke="var(--ll-down)" strokeWidth={2} />
            <circle cx={sx(hoverIdx)} cy={sy(hovered.wan_tx_bps)} r={3.5} fill="var(--ll-surface)" stroke="var(--ll-up)" strokeWidth={2} />
          </g>
        )}

        {/* X-axis timestamps */}
        {labelIndexes.map((idx, k) => {
          const pt = points[idx];
          if (!pt) return null;
          const x = sx(idx);
          const anchor = k === 0 ? "start" : k === labelIndexes.length - 1 ? "end" : "middle";
          return (
            <text
              key={`${idx}-${k}`}
              x={x}
              y={height - 6}
              textAnchor={anchor}
              fill="var(--ll-ink-3)"
              fontSize={10}
              fontFamily="var(--ll-font-mono)"
            >
              {k === labelIndexes.length - 1 ? "Now" : formatShortTime(pt.ts)}
            </text>
          );
        })}
      </svg>

      {hovered && (
        <div
          style={{
            position: "absolute",
            top: 4,
            left: 8,
            background: "var(--ll-surface)",
            border: "1px solid var(--ll-border)",
            borderRadius: 6,
            padding: "4px 9px",
            fontSize: 11,
            display: "flex",
            alignItems: "center",
            gap: 12,
            boxShadow: "var(--ll-shadow-xs)",
            pointerEvents: "none",
          }}
        >
          <span className="mono ll-muted">{formatShortTime(hovered.ts)}</span>
          <span className="mono" style={{ color: "var(--ll-down)" }}>↓ {downloadLabel} {formatBps(hovered.wan_rx_bps)}</span>
          <span className="mono" style={{ color: "var(--ll-up)" }}>↑ {uploadLabel} {formatBps(hovered.wan_tx_bps)}</span>
        </div>
      )}
    </div>
  );
}
