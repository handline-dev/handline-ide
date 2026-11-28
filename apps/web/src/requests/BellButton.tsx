import { UnreadDot } from '#src/ui/Dot.tsx';
import { Inbox } from 'lucide-react';
import { useOpenable } from '#src/layout/openable.tsx';
import { InCluster } from '#src/connection/clusters.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { useState, type RefObject } from 'react';
import { TurnLine } from '#src/requests/rows.tsx';
import { ServiceRow, useServiceDown } from '#src/requests/ServiceRow.tsx';
import { useAllRequests, useTurnCount } from '#src/requests/shared.tsx';

const SHOWN = 5;

/** The Requests mark (its tab's inbox), the one way into Requests: its number is what waits on the founder's action in every cluster; a click opens the
 * first Your turn rows as the bar's other items do, with Open Requests below. A dot marks an unread note or notice, or a finished request not yet seen. */
export function BellButton({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const [shown, setShown] = useState(false);
  const all = useAllRequests() ?? [];
  const down = useServiceDown();
  const count = useTurnCount();
  const fresh = all.some((a) => a.data.unseen > 0 || a.data.notes.length > 0);
  const open = useOpenable('requests', { onOpen: () => setShown(false) });
  const rows = all.flatMap((a) => a.data.turn.map((p) => ({ cluster: a.cluster, p }))).slice(0, SHOWN);
  return (
    <Popover
      side="top"
      align="end"
      corner={bar}
      open={shown}
      onOpenChange={setShown}
      trigger={
        <button type="button" className="relative flex items-center gap-1" aria-label={`Requests, ${count} waiting on you`}>
          <Inbox size={14} className={count ? 'text-fg' : ''} />
          {count > 0 && <span className="text-fg tabular-nums">{count}</span>}
          {fresh && <UnreadDot label="new" className="absolute -top-0.5 -right-1" />}
        </button>
      }
    >
      <div className="flex w-80 flex-col text-sm">
        <p className="px-2 pt-1 pb-1 text-xs font-medium text-muted">Your turn</p>
        {down && <ServiceRow />}
        {rows.map(({ cluster, p }) => (
          <InCluster key={`${cluster}/${p.source}:${p.id ?? p.task}`} id={cluster}>
            <TurnLine p={p} onOpened={() => setShown(false)} />
          </InCluster>
        ))}
        {!down && rows.length === 0 && <p className="px-2 py-1.5 text-muted">Nothing waits on you</p>}
        <button type="button" {...open} className="mt-1 border-t border-border px-2 pt-2 pb-1 text-left text-muted hover:text-fg">
          Open Requests{count > rows.length + (down ? 1 : 0) ? ` · ${count} in all` : ''}
        </button>
      </div>
    </Popover>
  );
}
