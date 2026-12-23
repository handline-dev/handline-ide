// Requests' Done: the founder's requests that ended and that they have not opened, newest end first.
import { useState } from 'react';
import type { EndedRequest } from '@handline/client';
import { ChevronRight } from 'lucide-react';
import { UnreadDot } from '#src/ui/Dot.tsx';
import { usePersisted } from '#src/persist/kv.ts';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { EndedLine } from '#src/requests/EndedLine.tsx';
import { Rows } from '#src/requests/Sections.tsx';

/** A row stays where it is while it is looked at: one opened leaves this list on the next load, not under the eye. */
export function Ended({
  items,
  painted,
  onPick,
}: {
  items: EndedRequest[];
  painted: (task: number) => boolean;
  onPick?: (task: number) => void;
}) {
  const [shown, setShown] = useState<EndedRequest[]>(items);
  const [seenItems, setSeenItems] = useState(items);
  // New items arrive: rows that left them stay, marked opened, until the next load.
  if (seenItems !== items) {
    setSeenItems(items);
    const ids = new Set(items.map((r) => r.task));
    const kept = shown.filter((r) => !ids.has(r.task)).map((r) => ({ ...r, unseen: false }));
    setShown([...items, ...kept].sort((x, y) => Date.parse(y.at) - Date.parse(x.at)));
  }
  const shut = true;
  const [open, setOpen] = usePersisted('requests/ended-open', shut);
  const keep = useKeepPlace(open);
  if (!shown.length) return null;
  const fresh = shown.some((r) => r.unseen);
  return (
    <section className="flex flex-col">
      <h2 className="sticky top-0 z-20 flex min-h-9 items-center gap-2 border-b border-border bg-bg px-2 text-sm font-medium text-fg">
        <button type="button" {...keep} aria-expanded={open} onClick={() => setOpen(!open)} className="flex min-w-0 items-center gap-1.5">
          <ChevronRight size={14} aria-hidden className={`shrink-0 text-muted transition-transform ${open ? 'rotate-90' : ''}`} />
          Done
          <span className="text-muted tabular-nums">{items.length}</span>
          {!open && fresh && <UnreadDot label="New" />}
        </button>
      </h2>
      {open && (
        <Rows>
          {shown.map((r) => (
            <EndedLine key={r.task} r={r} chosen={painted(r.task)} fresh={r.unseen} onPick={onPick && (() => onPick(r.task))} />
          ))}
        </Rows>
      )}
    </section>
  );
}
