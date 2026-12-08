import { ArrowDown } from 'lucide-react';
import { NEAR } from '#src/chat/useChatScroll.ts';
import { useEffect, useState, type RefObject } from 'react';

/** The labelled button centred over a scroll area's bottom while the reader is above its end. */
export function JumpDown({
  box,
  onDown,
}: {
  box: RefObject<HTMLElement | null>;
  /** Down to the end; a plain glide when not given. */
  onDown?: () => void;
}) {
  const [away, setAway] = useState(false);
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const read = () => setAway(el.scrollHeight - el.scrollTop - el.clientHeight >= NEAR);
    read();
    el.addEventListener('scroll', read, { passive: true });
    const grow = new ResizeObserver(read);
    grow.observe(el);
    for (const c of el.children) grow.observe(c);
    return () => {
      el.removeEventListener('scroll', read);
      grow.disconnect();
    };
  }, [box]);
  if (!away) return null;
  return (
    <button
      type="button"
      onClick={onDown ?? (() => box.current?.scrollTo({ top: box.current.scrollHeight, behavior: 'smooth' }))}
      className="absolute bottom-3 left-1/2 z-10 flex h-8 -translate-x-1/2 items-center gap-1.5 rounded-full px-3 text-sm font-medium border border-border bg-surface text-fg hover:bg-hover"
    >
      Latest
      <ArrowDown size={14} strokeWidth={2.5} />
    </button>
  );
}
