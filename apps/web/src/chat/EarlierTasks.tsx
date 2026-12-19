// A temp's chat opens on its last task; the tasks before it are one muted line at the top that opens them in place.
import { count } from '@handline/app-core/shared';
import { ChevronRight } from 'lucide-react';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';

export function EarlierTasks({ n, open, toggle }: { n: number; open: boolean; toggle: () => void }) {
  const keep = useKeepPlace(open);
  return (
    <button
      {...keep}
      type="button"
      aria-expanded={open}
      onClick={toggle}
      className="mb-3 flex w-full items-center gap-1.5 border-b border-border pb-2 text-left text-xs text-muted hover:text-fg"
    >
      <ChevronRight size={14} className={`transition-transform ${open ? 'rotate-90' : ''}`} />
      {count(n, 'earlier task')}
    </button>
  );
}
