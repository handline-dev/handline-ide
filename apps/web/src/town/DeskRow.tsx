// The row over the nearby window at the founder's desk: what the desk opens, the chosen one's page under it. Left and Right go along it,
// the focus going to the new page's first row. It stands in the nearby window, or over the tab where that is one (nearTab.ts).
import { unreadCount } from '@handline/app-core/shared';
import { useAgents } from '@handline/app-data';
import { iconOf, labelOf } from '#src/layout/kinds.tsx';
import { createStore } from '#src/persist/store.ts';
import { useAlong } from '#src/town/nearKeys.ts';

const PAGES = ['requests', 'tasks', 'unread', 'preferences', 'help'] as const;
type DeskPage = (typeof PAGES)[number];

const chosen = createStore<DeskPage>('requests');
export const useDeskPage = chosen.useValue;
/** Each stop at the desk begins at Requests. */
export const resetDeskPage = () => chosen.set('requests');

export function DeskRow() {
  const page = useDeskPage();
  const unread = unreadCount(useAgents().data?.agents ?? []);
  const row = useAlong((by) => {
    const next = PAGES[PAGES.indexOf(chosen.get()) + by];
    if (!next) return null;
    chosen.set(next);
    return next;
  });
  return (
    <div ref={row} className="@container flex shrink-0 border-b border-border">
      <div className="flex h-11 min-w-0 flex-1 items-center gap-1 px-2 text-sm">
        {PAGES.map((p) => {
          const on = p === page;
          return (
            <button
              key={p}
              type="button"
              data-desk-item={p}
              aria-current={on ? 'page' : undefined}
              aria-label={p === 'unread' && unread > 0 ? `${labelOf(p)} ${unread}` : labelOf(p)}
              title={labelOf(p)}
              onClick={() => chosen.set(p)}
              className={`flex h-7 shrink-0 items-center gap-1.5 rounded-md px-2 ${on ? 'bg-selected font-medium' : 'text-muted'}`}
            >
              {iconOf(p)}
              <span className={on ? '' : '@max-[29rem]:hidden'}>{labelOf(p)}</span>
              {p === 'unread' && unread > 0 && <span className="text-xs font-medium text-accent">{unread}</span>}
            </button>
          );
        })}
      </div>
    </div>
  );
}
