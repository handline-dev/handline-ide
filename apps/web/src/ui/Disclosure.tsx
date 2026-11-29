// The one way to open and close content in place: a button that opens what is under it. The button stays where it was pressed while the
// content grows or shrinks below it, in whatever scrolls around it. Lint keeps every other expand button out (eslint.config.js).
import { useLayoutEffect, useRef, useState, type ReactNode } from 'react';

const scrollerOf = (el: Element | null): Element | null => {
  for (let n = el?.parentElement; n; n = n.parentElement) if (/(auto|scroll)/.test(getComputedStyle(n).overflowY)) return n;
  return null;
};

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
  const button = useRef<HTMLButtonElement>(null);
  const before = useRef<number | null>(null);
  useLayoutEffect(() => {
    const el = button.current;
    if (before.current === null || !el) return;
    const drift = el.getBoundingClientRect().top - before.current;
    before.current = null;
    const box = scrollerOf(el);
    if (box && drift) box.scrollTop += drift;
  }, [open]);
  return (
    <div className="flex min-w-0 flex-col">
      <button
        ref={button}
        type="button"
        aria-expanded={open}
        disabled={disabled}
        onClick={() => {
          before.current = button.current?.getBoundingClientRect().top ?? null;
          setOpen(!open);
        }}
        className={className}
      >
        {summary(open)}
      </button>
      {open && children}
    </div>
  );
}
