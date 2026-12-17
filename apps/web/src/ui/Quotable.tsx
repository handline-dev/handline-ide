import { useState, type ReactNode } from 'react';

/** Words selected in it offer a small Quote (or `label`) above them. `onQuote` gets the selection as selected, its lines kept, and its
 *  range; `accept`, when given, turns a selection away. */
export function Quotable({
  on,
  onQuote,
  accept,
  label = 'Quote',
  icon,
  children,
}: {
  on: boolean;
  onQuote: (picked: string, range: Range) => void;
  accept?: (picked: string) => boolean;
  label?: string;
  icon?: ReactNode;
  children: ReactNode;
}) {
  const [sel, setSel] = useState<{ text: string; range: Range; x: number; y: number } | null>(null);
  const select = () => {
    const s = window.getSelection();
    const picked = s?.toString().trim();
    if (!on || !picked || !s?.rangeCount || (accept && !accept(picked))) return setSel(null);
    const range = s.getRangeAt(0);
    const r = range.getBoundingClientRect();
    setSel({ text: picked, range, x: r.left + r.width / 2, y: r.top });
  };
  const quoteSelection = () => {
    if (!sel) return;
    onQuote(sel.text, sel.range);
    setSel(null);
    window.getSelection()?.removeAllRanges();
  };
  return (
    // pointerdown, not mousedown: a press that keeps the text from being selected (a drag on a diff's line numbers) has no mousedown.
    <div className="contents" onPointerDown={(e) => !(e.target as Element).closest('[data-quote]') && setSel(null)} onMouseUp={select}>
      {children}
      {sel && (
        <button
          type="button"
          data-quote
          className="fixed z-30 -translate-x-1/2 -translate-y-full flex items-center gap-1 rounded-md bg-fg px-2 py-1 text-xs text-bg"
          style={{ left: sel.x, top: sel.y - 6 }}
          onMouseDown={(e) => e.preventDefault()}
          onClick={quoteSelection}
        >
          {icon}
          {label}
        </button>
      )}
    </div>
  );
}
