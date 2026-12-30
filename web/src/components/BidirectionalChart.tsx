import { useMemo, useState } from "react";
import type { ThroughputPoint } from "../types";
import { formatBps, formatShortTime } from "../format";

interface Props {
  points: ThroughputPoint[];
  height?: number;
  uploadLabel?: string;
  downloadLabel?: string;
}

export function BidirectionalChart({ points, height = 190, uploadLabel = "Upload", downloadLabel = "Download" }: Props) {
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const maxRate = useMemo(() => {
    let m = 10_000_000;
    for (const p of points) {
      if (p.wan_rx_bps > m) m = p.wan_rx_bps;
      if (p.wan_tx_bps > m) m = p.wan_tx_bps;
    }
    return m * 1.1;
  }, [points]);

  if (!points.length) {
    return (
      <div className="ll-empty" style={{ height }}>
        No throughput samples recorded yet.
      </div>
    );
  }

  const w = 800;
  const padT = 10;
  const padB = 22;
  const plotH = height - padT - padB;
  const midY = padT + plotH * 0.38;
  const upMaxH = midY - padT;
  const dnMaxH = padT + plotH - midY;
  const step = w / Math.max(points.length, 1);
  const barW = Math.max(2, step * 0.62);

  const hovered = hoverIdx !== null && points[hoverIdx] ? points[hoverIdx] : null;
  const labelIndexes = [0, Math.floor(points.length * 0.33), Math.floor(points.length * 0.66), points.length - 1];

  return (
    <div style={{ position: "relative", width: "100%" }}>
      <svg
        viewBox={`0 0 ${w} ${height}`}
        style={{ width: "100%", height, display: "block", overflow: "visible" }}
        onMouseLeave={() => setHoverIdx(null)}
      >
        {/* Subtle horizontal guides */}
        <line x1={0} y1={midY} x2={w} y2={midY} stroke="var(--ll-border)" strokeWidth={1} />
        <line x1={0} y1={padT} x2={w} y2={padT} stroke="var(--ll-hairline)" strokeDasharray="3 4" />
        <line x1={0} y1={padT + plotH} x2={w} y2={padT + plotH} stroke="var(--ll-hairline)" strokeDasharray="3 4" />

        {points.map((p, i) => {
          const x = i * step + (step - barW) / 2;
          const upH = Math.max(1.5, (p.wan_tx_bps / maxRate) * upMaxH);
          const dnH = Math.max(1.5, (p.wan_rx_bps / maxRate) * dnMaxH);
          const isHov = hoverIdx === i;
          return (
            <g key={`${p.ts}-${i}`} onMouseEnter={() => setHoverIdx(i)} style={{ cursor: "crosshair" }}>
              <rect x={i * step} y={padT} width={step} height={plotH} fill={isHov ? "var(--ll-hover)" : "transparent"} />
              <rect
                x={x}
                y={midY - upH}
                width={barW}
                height={upH}
                rx={Math.min(2, barW / 2)}
                fill="var(--ll-up)"
                opacity={isHov ? 1 : 0.88}
              />
              <rect
                x={x}
                y={midY + 1}
                width={barW}
                height={dnH}
                rx={Math.min(2, barW / 2)}
                fill="var(--ll-down)"
                opacity={isHov ? 1 : 0.88}
              />
            </g>
          );
        })}

        {labelIndexes.map((idx, k) => {
          const pt = points[idx];
          if (!pt) return null;
          const x = idx * step + step / 2;
          const anchor = k === 0 ? "start" : k === labelIndexes.length - 1 ? "end" : "middle";
          return (
            <text
              key={`${idx}-${k}`}
              x={k === 0 ? 0 : k === labelIndexes.length - 1 ? w : x}
              y={height - 4}
              textAnchor={anchor}
              fill="var(--ll-ink-3)"
              fontSize={11}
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
            right: 4,
            background: "var(--ll-surface)",
            border: "1px solid var(--ll-border)",
            borderRadius: 8,
            padding: "5px 9px",
            fontSize: 11,
            display: "flex",
            gap: 10,
            boxShadow: "var(--ll-shadow-xs)",
            pointerEvents: "none",
          }}
        >
          <span className="mono ll-muted">{formatShortTime(hovered.ts)}</span>
          <span className="mono" style={{ color: "var(--ll-up)" }}>↑ {uploadLabel}: {formatBps(hovered.wan_tx_bps)}</span>
          <span className="mono" style={{ color: "var(--ll-down)" }}>↓ {downloadLabel}: {formatBps(hovered.wan_rx_bps)}</span>
        </div>
      )}
    </div>
  );
}
