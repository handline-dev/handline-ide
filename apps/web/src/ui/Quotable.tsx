import { useState, type ReactNode } from 'react';

/** Words selected in it offer a small Quote above them. `onQuote` gets the selection as selected, its lines kept; `accept`, when given,
 *  turns a selection away. */
export function Quotable({
  on,
  onQuote,
  accept,
  children,
}: {
  on: boolean;
  onQuote: (picked: string) => void;
  accept?: (picked: string) => boolean;
  children: ReactNode;
}) {
  const [sel, setSel] = useState<{ text: string; x: number; y: number } | null>(null);
  const select = () => {
    const s = window.getSelection();
    const picked = s?.toString().trim();
    if (!on || !picked || !s?.rangeCount || (accept && !accept(picked))) return setSel(null);
    const r = s.getRangeAt(0).getBoundingClientRect();
    setSel({ text: picked, x: r.left + r.width / 2, y: r.top });
  };
  const quoteSelection = () => {
    if (!sel) return;
    onQuote(sel.text);
    setSel(null);
    window.getSelection()?.removeAllRanges();
  };
  return (
    <div className="contents" onMouseDown={() => setSel(null)} onMouseUp={select}>
      {children}
      {sel && (
        <button
          type="button"
          className="fixed z-30 -translate-x-1/2 -translate-y-full rounded-md bg-fg px-2 py-1 text-xs text-bg"
          style={{ left: sel.x, top: sel.y - 6 }}
          onMouseDown={(e) => e.preventDefault()}
          onClick={quoteSelection}
        >
          Quote
        </button>
      )}
    </div>
  );
}
