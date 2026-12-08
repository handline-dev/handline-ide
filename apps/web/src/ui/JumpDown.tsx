import { ArrowDown } from 'lucide-react';
import { NEAR } from '#src/chat/useChatScroll.ts';
import { useEffect, useState, type ReactNode, type RefObject } from 'react';

/** The round button centred over a scroll area's bottom while the reader is above its end, with `beside` next to it. */
export function JumpDown({
  box,
  onDown,
  beside,
}: {
  box: RefObject<HTMLElement | null>;
  /** Down to the end; a plain glide when not given. */
  onDown?: () => void;
  beside?: ReactNode;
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
  if (!away && !beside) return null;
  return (
    <div className="absolute bottom-3 left-1/2 z-10 flex -translate-x-1/2 items-center gap-2">
      {beside}
      {away && (
        <button
          type="button"
          aria-label="Go to the latest"
          title="Go to the latest"
          onClick={onDown ?? (() => box.current?.scrollTo({ top: box.current.scrollHeight, behavior: 'smooth' }))}
          className="grid size-9 place-items-center rounded-full border border-border bg-surface text-fg hover:bg-hover"
        >
          <ArrowDown size={16} strokeWidth={2.5} />
        </button>
      )}
    </div>
  );
}
