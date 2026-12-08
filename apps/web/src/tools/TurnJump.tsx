import { ArrowDown, ArrowUp } from 'lucide-react';
import { useEffect, useState, type RefObject } from 'react';

/** The one button over a task's bottom while the founder is asked: its word and an arrow up or down to the asking row (`at`, inside `box`) while it is
 * out of view, in the turn's colour. It stands in for the state mark in the title line and for the jump down. */
export function TurnJump({ box, at, look: s }: { box: RefObject<HTMLElement | null>; at: string; look: { word: string; tone: string } }) {
  const [where, setWhere] = useState<'up' | 'down' | null>(null);
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const read = () => {
      const row = el.querySelector(at)?.getBoundingClientRect();
      const view = el.getBoundingClientRect();
      // The row's first line is what asks; the rest of it can be long.
      setWhere(!row ? null : row.top < view.top ? 'up' : row.top > view.bottom - 40 ? 'down' : null);
    };
    read();
    el.addEventListener('scroll', read, { passive: true });
    return () => el.removeEventListener('scroll', read);
  }, [box, at]);
  if (!where) return null;
  const Arrow = where === 'up' ? ArrowUp : ArrowDown;
  return (
    <button
      type="button"
      onClick={() => box.current?.querySelector(at)?.scrollIntoView({ block: 'center', behavior: 'smooth' })}
      className={`absolute bottom-3 left-1/2 z-10 flex h-8 -translate-x-1/2 items-center gap-1.5 rounded-full px-3 text-sm font-medium text-accent-fg ${s.tone}`}
    >
      {s.word}
      <Arrow size={14} strokeWidth={2.5} />
    </button>
  );
}
