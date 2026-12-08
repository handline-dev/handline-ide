import type { LucideProps } from 'lucide-react';
import { useEffect, useState, type ReactNode, type RefObject } from 'react';

/** A pill to the row that asks the founder (`at`, a selector inside `box`) while it is out of view; it stands in for the state mark in
 * the title line. */
export function TurnJump({
  box,
  at,
  look: s,
}: {
  box: RefObject<HTMLElement | null>;
  at: string;
  look: { icon: (p: LucideProps) => ReactNode; word: string; tone: string };
}) {
  const [hidden, setHidden] = useState(false);
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const read = () => {
      const row = el.querySelector(at)?.getBoundingClientRect();
      const view = el.getBoundingClientRect();
      // The row's first line is what asks; the rest of it can be long.
      setHidden(!!row && (row.top < view.top || row.top > view.bottom - 40));
    };
    read();
    el.addEventListener('scroll', read, { passive: true });
    return () => el.removeEventListener('scroll', read);
  }, [box, at]);
  if (!hidden) return null;
  return (
    <button
      type="button"
      onClick={() => box.current?.querySelector(at)?.scrollIntoView({ block: 'center', behavior: 'smooth' })}
      className={`flex h-9 items-center gap-1.5 rounded-full px-3 text-xs font-medium text-accent-fg ${s.tone}`}
    >
      <s.icon size={14} strokeWidth={2.5} />
      {s.word}
    </button>
  );
}
