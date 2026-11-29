// The one way to open and close content in place: what opens grows below the button, and the button stays where it was pressed, in
// whatever scrolls around it. Lint refuses an aria-expanded element that does not spread useKeepPlace's `keep` (eslint.config.js).
import { useLayoutEffect, useRef, useState, type ReactNode } from 'react';

const scrollerOf = (el: Element | null): Element | null => {
  for (let n = el?.parentElement; n; n = n.parentElement) if (/(auto|scroll)/.test(getComputedStyle(n).overflowY)) return n;
  return null;
};

/** Spread on expand buttons as `{...keep}` (one hook serves a list of them): a press notes where that button is, and once `open` (the state
 *  the buttons change) has changed, it is put back there. */
export function useKeepPlace(open: unknown) {
  const pressed = useRef<{ el: Element; top: number } | null>(null);
  useLayoutEffect(() => {
    const p = pressed.current;
    pressed.current = null;
    if (!p?.el.isConnected) return;
    const drift = p.el.getBoundingClientRect().top - p.top;
    const box = scrollerOf(p.el);
    if (box && drift) box.scrollTop += drift;
  }, [open]);
  const note = (e: { currentTarget: Element }) =>
    void (pressed.current = { el: e.currentTarget, top: e.currentTarget.getBoundingClientRect().top });
  return { onPointerDownCapture: note, onKeyDownCapture: note };
}

export function Disclosure({
  summary,
  children,
  className,
  disabled = false,
}: {
  /** The button's content; `open` turns its chevron. */
  summary: (open: boolean) => ReactNode;
  children: ReactNode;
  className?: string;
  disabled?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const keep = useKeepPlace(open);
  return (
    <div className="flex min-w-0 flex-col">
      <button {...keep} type="button" aria-expanded={open} disabled={disabled} onClick={() => setOpen(!open)} className={className}>
        {summary(open)}
      </button>
      {open && children}
    </div>
  );
}
