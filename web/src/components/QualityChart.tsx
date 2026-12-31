import { useState } from "react";
import type { NodeHistoryPoint } from "../types";
import { formatShortTime } from "../format";

export interface QualitySeries {
  label: string;
  color: string;
  points: NodeHistoryPoint[];
}

interface Props {
  points?: NodeHistoryPoint[];
  series?: QualitySeries[];
  field: "rtt_ms" | "jitter_ms" | "loss_pct" | "cpu_pct";
  unit: string;
  color?: string;
  height?: number;
}

function smoothPath(coords: Array<[number, number]>): string {
  if (coords.length === 0) return "";
  if (coords.length === 1) return `M${coords[0][0].toFixed(1)},${coords[0][1].toFixed(1)}`;
  let d = `M${coords[0][0].toFixed(1)},${coords[0][1].toFixed(1)}`;
  for (let i = 0; i < coords.length - 1; i++) {
    const p0 = coords[Math.max(0, i - 1)];
    const p1 = coords[i];
    const p2 = coords[i + 1];
    const p3 = coords[Math.min(coords.length - 1, i + 2)];
    d += ` C${(p1[0] + (p2[0] - p0[0]) / 6).toFixed(1)},${(p1[1] + (p2[1] - p0[1]) / 6).toFixed(1)} ${(p2[0] - (p3[0] - p1[0]) / 6).toFixed(1)},${(p2[1] - (p3[1] - p1[1]) / 6).toFixed(1)} ${p2[0].toFixed(1)},${p2[1].toFixed(1)}`;
  }
  return d;
}

export function QualityChart({ points, series, field, unit, color = "var(--ll-blue)", height = 175 }: Props) {
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const activeSeries: QualitySeries[] =
    series && series.length > 0
      ? series
      : points
      ? [{ label: field, color, points }]
      : [];

  const parsed = activeSeries
    .map((s) => ({
      label: s.label,
      color: s.color,
      valid: s.points
        .map((p) => ({ ts: p.sampled_at, val: p[field] }))
        .filter((d): d is { ts: string; val: number } => typeof d.val === "number" && !Number.isNaN(d.val)),
    }))
    .filter((s) => s.valid.length >= 2);

  if (parsed.length === 0) {
    return (
      <div className="ll-empty" style={{ height }}>
        Insufficient historical samples for {field}.
      </div>
    );
  }

  const allVals = parsed.flatMap((s) => s.valid.map((v) => v.val));
  const minV = Math.min(...allVals);
  const maxV = Math.max(...allVals);
  const span = Math.max(maxV - minV, 1);
  const lo = Math.max(0, minV - span * 0.15);
  const hi = maxV + span * 0.15;

  const w = 680;
  const padL = 42;
  const padR = 14;
  const padT = 14;
  const padB = 24;
  const plotW = w - padL - padR;

  const sy = (v: number) => padT + (1 - (v - lo) / Math.max(hi - lo, 0.01)) * (height - padT - padB);
  const firstSeries = parsed[0].valid;
  const baseY = height - padB;
  const hoverX = hoverIdx !== null && firstSeries.length > 1 ? padL + (hoverIdx / (firstSeries.length - 1)) * plotW : null;

  return (
    <div style={{ position: "relative" }}>
      <svg
        viewBox={`0 0 ${w} ${height}`}
        style={{ width: "100%", height, display: "block" }}
        onMouseLeave={() => setHoverIdx(null)}
        onMouseMove={(e) => {
          const rect = e.currentTarget.getBoundingClientRect();
          const relX = ((e.clientX - rect.left) / rect.width) * w;
          const t = Math.max(0, Math.min(1, (relX - padL) / Math.max(1, plotW)));
          setHoverIdx(Math.round(t * (firstSeries.length - 1)));
        }}
      >
        {[0, 0.5, 1].map((t) => {
          const y = padT + t * (height - padT - padB);
          const val = hi - t * (hi - lo);
          return (
            <g key={t}>
              <line x1={padL} y1={y} x2={w - padR} y2={y} stroke={t === 1 ? "var(--ll-border)" : "var(--ll-hairline)"} strokeDasharray={t === 1 ? undefined : "2 4"} />
              <text x={padL - 7} y={y + 3.5} textAnchor="end" fontSize={10} fill="var(--ll-ink-3)" fontFamily="var(--ll-font-mono)">
                {val >= 100 ? val.toFixed(0) : val.toFixed(1)}
              </text>
            </g>
          );
        })}
        {parsed.map((s, si) => {
          const sx = (i: number) => padL + (i / (s.valid.length - 1)) * plotW;
          const coords: Array<[number, number]> = s.valid.map((d, i) => [sx(i), sy(d.val)]);
          const line = smoothPath(coords);
          const area = `${line} L${sx(s.valid.length - 1).toFixed(1)},${baseY.toFixed(1)} L${sx(0).toFixed(1)},${baseY.toFixed(1)} Z`;
          const hiIdx = hoverIdx !== null ? Math.min(s.valid.length - 1, hoverIdx) : null;
          return (
            <g key={s.label}>
              {si === 0 && parsed.length === 1 && <path d={area} fill={s.color} opacity={0.1} />}
              <path d={line} fill="none" stroke={s.color} strokeWidth={parsed.length > 1 ? 1.75 : 2} strokeLinejoin="round" strokeLinecap="round" />
              {hiIdx !== null && (
                <circle cx={sx(hiIdx)} cy={sy(s.valid[hiIdx].val)} r={3.2} fill="var(--ll-surface)" stroke={s.color} strokeWidth={1.8} />
              )}
            </g>
          );
        })}
        {hoverX !== null && (
          <line x1={hoverX} y1={padT} x2={hoverX} y2={baseY} stroke="var(--ll-border-strong)" strokeWidth={1} strokeDasharray="2 3" />
        )}
        <text x={padL} y={height - 6} fontSize={10} fill="var(--ll-ink-3)" fontFamily="var(--ll-font-mono)">
          {formatShortTime(firstSeries[0].ts)}
        </text>
        <text x={w - padR} y={height - 6} textAnchor="end" fontSize={10} fill="var(--ll-ink-3)" fontFamily="var(--ll-font-mono)">
          {formatShortTime(firstSeries[firstSeries.length - 1].ts)} ({unit})
        </text>
      </svg>

      {hoverIdx !== null && (
        <div
          style={{
            position: "absolute",
            top: 2,
            right: 10,
            background: "var(--ll-surface)",
            border: "1px solid var(--ll-border)",
            borderRadius: 6,
            padding: "4px 8px",
            fontSize: 10.5,
            display: "flex",
            gap: 10,
            boxShadow: "var(--ll-shadow-xs)",
            pointerEvents: "none",
          }}
        >
          {parsed.map((s) => {
            const idx = Math.min(s.valid.length - 1, hoverIdx);
            return (
              <span key={s.label} className="mono" style={{ color: s.color }}>
                {s.label}: {s.valid[idx].val.toFixed(1)}{unit}
              </span>
            );
          })}
        </div>
      )}

      {parsed.length > 1 && (
        <div className="ll-row" style={{ gap: 14, marginTop: 6, justifyContent: "flex-end" }}>
          {parsed.map((s) => (
            <span key={s.label} className="ll-small mono ll-row" style={{ gap: 5, color: "var(--ll-ink-2)" }}>
              <span style={{ width: 8, height: 2, background: s.color, display: "inline-block", borderRadius: 1 }} />
              {s.label}
            </span>
          ))}
        </div>
      )}
    </div>
  );
}
