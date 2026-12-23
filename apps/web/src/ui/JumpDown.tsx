import { ArrowDown, Hand } from 'lucide-react';
import { NEAR } from '#src/chat/useChatScroll.ts';
import { useEffect, useState, type RefObject } from 'react';

/** The labelled button centred over a scroll area's bottom while the reader is above its end; with `aim`, it first takes the
 * reader to the start of the element `aim` names while that element is still below the view. */
export function JumpDown({
  box,
  onDown,
  aim,
}: {
  box: RefObject<HTMLElement | null>;
  /** Down to the end; a plain glide when not given. */
  onDown?: () => void;
  /** A selector inside the box for a row worth stopping at on the way down, and the button's words while it is below. */
  aim?: { selector: string; label: string };
}) {
  const [mode, setMode] = useState<'none' | 'aim' | 'end'>('none');
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const read = () => {
      const row = aim ? el.querySelector<HTMLElement>(aim.selector) : null;
      if (row && row.getBoundingClientRect().top >= el.getBoundingClientRect().bottom - NEAR) return setMode('aim');
      setMode(el.scrollHeight - el.scrollTop - el.clientHeight >= NEAR ? 'end' : 'none');
    };
    read();
    el.addEventListener('scroll', read, { passive: true });
    const grow = new ResizeObserver(read);
    grow.observe(el);
    for (const c of el.children) grow.observe(c);
    return () => {
      el.removeEventListener('scroll', read);
      grow.disconnect();
    };
  }, [box, aim]);
  if (mode === 'none') return null;
  const go =
    mode === 'aim' && aim
      ? () => box.current?.querySelector(aim.selector)?.scrollIntoView({ block: 'start', behavior: 'smooth' })
      : (onDown ?? (() => box.current?.scrollTo({ top: box.current.scrollHeight, behavior: 'smooth' })));
  return (
    <button
      type="button"
      onClick={go}
      className={`absolute bottom-3 left-1/2 z-10 flex h-8 -translate-x-1/2 items-center gap-1.5 rounded-full px-3 text-sm font-medium border ${
        mode === 'aim' ? 'border-warning bg-warning text-bg' : 'border-border bg-surface text-fg'
      } ${mode === 'aim' ? '' : 'hover:bg-hover'}`}
    >
      {mode === 'aim' ? <Hand size={14} strokeWidth={2.5} /> : <ArrowDown size={14} strokeWidth={2.5} />}
      {mode === 'aim' ? aim?.label : 'Latest'}
      {mode === 'aim' && <ArrowDown size={14} strokeWidth={2.5} />}
    </button>
  );
}
