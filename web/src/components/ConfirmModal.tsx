import { AlertTriangle, X } from "lucide-react";

interface Props {
  open: boolean;
  title: string;
  description: string;
  impact?: string[];
  danger?: boolean;
  confirmLabel?: string;
  cancelLabel?: string;
  loading?: boolean;
  onConfirm: () => void;
  onClose: () => void;
}

export function ConfirmModal({
  open,
  title,
  description,
  impact,
  danger,
  confirmLabel = "Confirm",
  cancelLabel = "Cancel",
  loading,
  onConfirm,
  onClose,
}: Props) {
  if (!open) return null;
  return (
    <div className="ll-modal-backdrop" onClick={onClose}>
      <div className="ll-modal" onClick={(e) => e.stopPropagation()} role="dialog" aria-modal="true" aria-label={title}>
        <div className="ll-modal-head">
          <span className="ll-row">
            <AlertTriangle size={17} color={danger ? "var(--ll-red)" : "var(--ll-amber)"} />
            {title}
          </span>
          <button className="ll-icon-btn" onClick={onClose} aria-label="Close">
            <X size={16} />
          </button>
        </div>
        <div className="ll-modal-body">
          <div>{description}</div>
          {impact && impact.length > 0 && (
            <ul style={{ margin: 0, paddingLeft: 18, display: "flex", flexDirection: "column", gap: 4, color: "var(--ll-ink)" }}>
              {impact.map((line, i) => (
                <li key={i} style={{ fontSize: 12 }}>{line}</li>
              ))}
            </ul>
          )}
        </div>
        <div className="ll-modal-foot">
          <button className="ll-btn" onClick={onClose} disabled={loading}>{cancelLabel}</button>
          <button className={`ll-btn ${danger ? "ll-btn-danger" : "ll-btn-primary"}`} onClick={onConfirm} disabled={loading}>
            {loading ? "Executing…" : confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}
