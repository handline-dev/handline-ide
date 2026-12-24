import { ChevronDown, ChevronUp } from 'lucide-react';
import type { ReactNode } from 'react';
import type { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { Unfold } from '#src/ui/Grow.tsx';

/** One row of a chip's popover: kind icon, name, a chevron and how long it has run, then its actions at the right; a click on the name
 *  unfolds `details` (the full command). */
export function PopRow({
  icon,
  name,
  since,
  actions,
  open,
  onToggle,
  keep,
  children,
}: {
  icon: ReactNode;
  name: string;
  since: string | null;
  actions: ReactNode;
  open: boolean;
  onToggle: () => void;
  keep: ReturnType<typeof useKeepPlace>;
  children: ReactNode;
}) {
  return (
    <li className="relative px-3 py-2 hover:bg-hover/30">
      <div className="flex h-7 items-center gap-2 text-sm text-fg" title={name}>
        <span className="shrink-0 text-muted">{icon}</span>
        <button
          {...keep}
          type="button"
          aria-expanded={open}
          onClick={onToggle}
          className="min-w-0 flex-1 truncate text-left outline-none after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-accent focus-visible:after:ring-inset"
        >
          {name}
        </button>
        <span className="shrink-0 text-muted" aria-hidden>
          {open ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
        </span>
        {since && <span className="w-9 shrink-0 text-right text-xs text-muted tabular-nums">{since}</span>}
        <span className="relative flex shrink-0 items-center">{actions}</span>
      </div>
      <Unfold open={open}>{children}</Unfold>
    </li>
  );
}
