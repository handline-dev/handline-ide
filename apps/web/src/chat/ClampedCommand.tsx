// A command cut to two lines; a click shows it whole and another cuts it again. A drag to select text is not a click.
import { ChevronDown, ChevronUp } from 'lucide-react';
import { useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react';

export function ClampedCommand({ children, className = '' }: { children: ReactNode; className?: string }) {
  const [open, setOpen] = useState(false);
  const [cut, setCut] = useState(false);
  const ref = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const look = () => setCut(el.scrollHeight > el.clientHeight + 1);
    look();
    const ro = new ResizeObserver(look);
    ro.observe(el);
    return () => ro.disconnect();
  }, [children]);
  const foldable = open || cut;
  const flip = () => {
    if (!foldable || window.getSelection()?.toString()) return;
    setOpen((o) => !o);
  };
  const key = (e: KeyboardEvent) => {
    if (!foldable || (e.key !== 'Enter' && e.key !== ' ')) return;
    e.preventDefault();
    setOpen((o) => !o);
  };
  const Chevron = open ? ChevronUp : ChevronDown;
  return (
    <span
      role={foldable ? 'button' : undefined}
      tabIndex={foldable ? 0 : undefined}
      aria-expanded={foldable ? open : undefined}
      onClick={flip}
      onKeyDown={key}
      className={`flex min-w-0 items-start gap-1 ${foldable ? 'cursor-pointer' : ''} ${className}`}
    >
      <code
        ref={ref}
        className={`${open ? '' : 'line-clamp-2'} min-w-0 flex-1 font-mono text-xs [overflow-wrap:anywhere] whitespace-pre-wrap`}
      >
        {children}
      </code>
      {foldable && <Chevron size={14} className="mt-px shrink-0 text-muted" />}
    </span>
  );
}
