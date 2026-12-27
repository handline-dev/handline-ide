import { useEffect, useId, useRef, type ReactNode } from 'react';
import { createStore } from '#src/persist/store.ts';

type Offer = { owner: string; text: string; range: Range; x: number; y: number };
/** The one Quote button on the page, whichever message offers it: a new offer replaces it, so two can never show. */
const offer = createStore<Offer | null>(null);

function selectionWithin(box: Element | null): boolean {
  const s = window.getSelection();
  if (!box || !s || s.isCollapsed || !s.toString().trim()) return false;
  return !!s.anchorNode && !!s.focusNode && box.contains(s.anchorNode) && box.contains(s.focusNode);
}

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
  const id = useId();
  const shown = offer.useValue();
  const sel = shown?.owner === id ? shown : null;
  const setSel = (next: Offer | null) => offer.set(next);
  const box = useRef<HTMLDivElement>(null);
  // The button follows the real selection: it goes when the selection empties or leaves this subtree, or a press lands elsewhere.
  useEffect(() => {
    if (!sel) return;
    const follow = () => {
      if (!selectionWithin(box.current)) setSel(null);
    };
    const press = (e: PointerEvent) => {
      if (!(e.target as Element | null)?.closest?.('[data-quote]')) setSel(null);
    };
    document.addEventListener('selectionchange', follow);
    document.addEventListener('pointerdown', press, { capture: true });
    return () => {
      document.removeEventListener('selectionchange', follow);
      document.removeEventListener('pointerdown', press, { capture: true });
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- follows whether this message owns the button, not each change of it
  }, [!!sel]);
  // A message that goes away takes its offer with it.
  useEffect(
    () => () => {
      if (offer.get()?.owner === id) offer.set(null);
    },
    [id],
  );
  const select = () => {
    const s = window.getSelection();
    const picked = s?.toString().trim();
    if (!on || !picked || !s?.rangeCount || (accept && !accept(picked))) return setSel(null);
    const range = s.getRangeAt(0);
    const r = range.getBoundingClientRect();
    setSel({ owner: id, text: picked, range, x: r.left + r.width / 2, y: r.top });
  };
  const quoteSelection = () => {
    if (!sel) return;
    onQuote(sel.text, sel.range);
    setSel(null);
    window.getSelection()?.removeAllRanges();
  };
  return (
    <div ref={box} className="contents" onMouseUp={select}>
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
