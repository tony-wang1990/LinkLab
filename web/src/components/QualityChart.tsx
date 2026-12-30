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

export function QualityChart({ points, series, field, unit, color = "var(--ll-blue)", height = 165 }: Props) {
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
  const padR = 12;
  const padT = 12;
  const padB = 22;

  const sy = (v: number) => padT + (1 - (v - lo) / Math.max(hi - lo, 0.01)) * (height - padT - padB);
  const firstSeries = parsed[0].valid;

  return (
    <div>
      <svg viewBox={`0 0 ${w} ${height}`} style={{ width: "100%", height, display: "block" }}>
        {[0, 0.5, 1].map((t) => {
          const y = padT + t * (height - padT - padB);
          const val = hi - t * (hi - lo);
          return (
            <g key={t}>
              <line x1={padL} y1={y} x2={w - padR} y2={y} stroke="var(--ll-hairline)" strokeDasharray="3 4" />
              <text x={padL - 6} y={y + 4} textAnchor="end" fontSize={11} fill="var(--ll-ink-3)" fontFamily="var(--ll-font-mono)">
                {val >= 100 ? val.toFixed(0) : val.toFixed(1)}
              </text>
            </g>
          );
        })}
        {parsed.map((s, si) => {
          const sx = (i: number) => padL + (i / (s.valid.length - 1)) * (w - padL - padR);
          const line = s.valid.map((d, i) => `${i === 0 ? "M" : "L"}${sx(i).toFixed(1)},${sy(d.val).toFixed(1)}`).join(" ");
          const area = `${line} L${sx(s.valid.length - 1).toFixed(1)},${(height - padB).toFixed(1)} L${sx(0).toFixed(1)},${(height - padB).toFixed(1)} Z`;
          return (
            <g key={s.label}>
              {si === 0 && parsed.length === 1 && <path d={area} fill={s.color} opacity={0.1} />}
              <path d={line} fill="none" stroke={s.color} strokeWidth={parsed.length > 1 ? 1.8 : 2} strokeLinejoin="round" />
            </g>
          );
        })}
        <text x={padL} y={height - 4} fontSize={11} fill="var(--ll-ink-3)" fontFamily="var(--ll-font-mono)">
          {formatShortTime(firstSeries[0].ts)}
        </text>
        <text x={w - padR} y={height - 4} textAnchor="end" fontSize={11} fill="var(--ll-ink-3)" fontFamily="var(--ll-font-mono)">
          {formatShortTime(firstSeries[firstSeries.length - 1].ts)} ({unit})
        </text>
      </svg>
      {parsed.length > 1 && (
        <div className="ll-row" style={{ gap: 12, marginTop: 6, justifyContent: "flex-end" }}>
          {parsed.map((s) => (
            <span key={s.label} className="ll-small mono ll-row" style={{ gap: 5 }}>
              <span style={{ width: 8, height: 8, borderRadius: 2, background: s.color, display: "inline-block" }} />
              {s.label}
            </span>
          ))}
        </div>
      )}
    </div>
  );
}
