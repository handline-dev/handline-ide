// The one fold for what only a developer sets: closed until opened, its rows under it.
import { Unfold } from '#src/ui/Grow.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { ChevronRight, SlidersHorizontal } from 'lucide-react';
import { useState, type ReactNode } from 'react';

export function Expert({
  children,
  line = true,
}: {
  children: ReactNode;
  /** A border line above it, as at the end of a settings block. */ line?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const keep = useKeepPlace(open);
  return (
    <>
      <button
        type="button"
        {...keep}
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        className={`flex w-full items-center gap-2 text-sm text-muted hover:text-fg ${line ? 'border-t border-border pt-3' : ''}`}
      >
        <ChevronRight size={14} className={`transition-transform ${open ? 'rotate-90' : ''}`} />
        <SlidersHorizontal size={14} />
        Expert
      </button>
      <Unfold open={open} className="flex flex-col gap-6">
        {children}
      </Unfold>
    </>
  );
}
