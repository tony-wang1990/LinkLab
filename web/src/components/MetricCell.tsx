import type { Metric } from "../types";
import { formatRelativeTime } from "../format";

interface Props<T> {
  metric: Metric<T> | undefined;
  format?: (v: T) => string;
  showBadge?: boolean;
}

export function MetricCell<T>({ metric, format, showBadge = false }: Props<T>) {
  if (!metric) return <span className="ll-metric-empty">—</span>;

  const prov = [
    `Source: ${metric.source}`,
    `Status: ${metric.validity}`,
    metric.collected_at ? `Sampled: ${formatRelativeTime(metric.collected_at)}` : "",
    metric.note || "",
  ]
    .filter(Boolean)
    .join(" · ");

  if (metric.value === null || metric.value === undefined || metric.validity === "missing" || metric.validity === "unsupported" || metric.validity === "unbound") {
    return (
      <span className="ll-metric ll-metric-empty mono" title={prov}>
        —
        {showBadge && metric.validity !== "ok" && (
          <span className={`ll-pill ${metric.validity === "unsupported" ? "" : "warn"}`} style={{ fontSize: 10, height: 17 }}>
            {metric.validity}
          </span>
        )}
      </span>
    );
  }

  const rendered = format ? format(metric.value) : `${String(metric.value)}${metric.unit ? ` ${metric.unit}` : ""}`;
  return (
    <span className="ll-metric tnum" title={prov}>
      {rendered}
      {showBadge && metric.validity === "stale" && <span className="ll-pill warn">stale</span>}
    </span>
  );
}
