// The one way to open and close content in place: what opens grows below the button, and the button stays where it was pressed, in
// whatever scrolls around it. Lint refuses an aria-expanded element that does not spread useKeepPlace's `keep` (eslint.config.js).
import { AnimatePresence } from 'framer-motion';
import { useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { Grow } from '#src/ui/Grow.tsx';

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
    const box = scrollerOf(p.el);
    const drift = box ? p.el.getBoundingClientRect().top - placeFor(p.el, p.top, box) : 0;
    if (box && drift) box.scrollTop += drift;
  }, [open]);
  const note = (e: { currentTarget: Element }) =>
    void (pressed.current = { el: e.currentTarget, top: e.currentTarget.getBoundingClientRect().top });
  return { onPointerDownCapture: note, onKeyDownCapture: note };
}

/** Where an expand button pressed at `top` belongs: one that stuck as it opened never goes above its scroll area's top edge, so a press
 *  on one cut by that edge must not scroll after a place it cannot take. */
export const placeFor = (el: Element, top: number, box: Element) =>
  el.hasAttribute('data-stick') ? Math.max(top, box.getBoundingClientRect().top) : top;

/** An open button kept at the top of what scrolls while its content is in view; spread on it with `data-stick`, which keeps that edge
 *  sharp (SHARP_TOP on the scroll area) while any is open in it. */
export const STUCK = 'sticky top-0 z-10 bg-bg';
export const SHARP_TOP = 'has-[[data-stick]]:[--fade-top:0px]';

export function Disclosure({
  summary,
  children,
  className,
  disabled = false,
  stick = false,
}: {
  /** The button's content; `open` turns its chevron. */
  summary: (open: boolean) => ReactNode;
  children: ReactNode;
  className?: string;
  disabled?: boolean;
  /** Open, the button stays at the top of what scrolls while its content is in view (STUCK). */
  stick?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const keep = useKeepPlace(open);
  return (
    <div className="flex min-w-0 flex-col">
      <button
        {...keep}
        type="button"
        aria-expanded={open}
        disabled={disabled}
        data-stick={stick && open ? '' : undefined}
        onClick={() => setOpen(!open)}
        className={`${className ?? ''} ${stick && open ? STUCK : ''}`}
      >
        {summary(open)}
      </button>
      <AnimatePresence initial={false}>{open && <Grow key="open">{children}</Grow>}</AnimatePresence>
    </div>
  );
}
