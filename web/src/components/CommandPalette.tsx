import { useEffect, useState } from "react";
import { Search } from "lucide-react";

export interface PaletteItem {
  id: string;
  label: string;
  hint: string;
  onSelect: () => void;
}

interface Props {
  open: boolean;
  onClose: () => void;
  items: PaletteItem[];
}

export function CommandPalette({ open, onClose, items }: Props) {
  const [q, setQ] = useState("");

  useEffect(() => {
    if (open) setQ("");
  }, [open]);

  if (!open) return null;
  const filtered = items.filter((it) => (it.label + " " + it.hint).toLowerCase().includes(q.toLowerCase()));

  return (
    <div className="ll-modal-backdrop" onClick={onClose}>
      <div className="ll-modal" style={{ width: "min(520px, 100%)" }} onClick={(e) => e.stopPropagation()} role="dialog" aria-label="Command palette">
        <div style={{ display: "flex", alignItems: "center", gap: 10, padding: "12px 14px", borderBottom: "1px solid var(--ll-hairline)" }}>
          <Search size={15} color="var(--ll-ink-3)" />
          <input
            autoFocus
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Jump to page, node, or device…"
            style={{ border: "none", outline: "none", background: "transparent", width: "100%", fontSize: 13 }}
          />
          <kbd className="ll-pill mono">Esc</kbd>
        </div>
        <div style={{ maxHeight: 320, overflowY: "auto", padding: 6 }}>
          {filtered.length === 0 && <div className="ll-empty">No matching items.</div>}
          {filtered.map((it) => (
            <button
              key={it.id}
              className="ll-nav-item"
              onClick={() => {
                it.onSelect();
                onClose();
              }}
            >
              <span>{it.label}</span>
              <span className="ll-small ll-muted mono" style={{ marginLeft: "auto" }}>{it.hint}</span>
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}
