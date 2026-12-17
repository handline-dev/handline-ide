// Requests' list sections: a heading with a box that picks every row of it, over rows that open and close their height.
import { AnimatePresence, motion } from 'framer-motion';
import { Children, isValidElement, type ReactNode } from 'react';
import { pickAllState, pickGroup, type Picked } from '@handline/app-core/requests';
import { ChevronRight } from 'lucide-react';
import { spring } from '#src/motion.ts';
import { usePick } from '#src/requests/RowMenu.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { UnreadDot } from '#src/ui/Dot.tsx';

/** A section's rows: one that comes or goes opens or closes its height, and the rest move to their new places (a row whose time
 *  changed moves to its new place in the order). */
export function Rows({ children }: { children?: ReactNode }) {
  return (
    <div className="flex flex-col">
      <AnimatePresence initial={false}>
        {Children.map(children, (c) =>
          isValidElement(c) ? (
            <motion.div
              key={c.key}
              layout="position"
              initial={{ height: 0, opacity: 0 }}
              animate={{ height: 'auto', opacity: 1 }}
              exit={{ height: 0, opacity: 0 }}
              transition={spring}
              className="overflow-hidden"
            >
              {c}
            </motion.div>
          ) : null,
        )}
      </AnimatePresence>
    </div>
  );
}

/** A section that folds to its heading, which then says `end` at its right, and a dot when a row in it is `fresh`. */
type Fold = { open: boolean; setOpen: (open: boolean) => void; end?: string; fresh: boolean };

/** A section of the list. Its title holds a box that picks every row of it, beside picks in other sections. */
export function Section({
  title,
  rows,
  count = rows.length,
  empty,
  action,
  fold,
  children,
}: {
  title: string;
  /** The rows it picks from; `count`, every row it shows (another cluster's too). */
  rows: Picked[];
  count?: number;
  empty: string;
  action?: ReactNode;
  fold?: Fold;
  children?: ReactNode;
}) {
  const pick = usePick();
  const keep = useKeepPlace(fold?.open);
  const open = !fold || fold.open;
  // The box stands for one kind: the kind picked, else the top row's.
  const kind = pick?.picked.values().next().value ?? rows[0];
  const ofKind = kind ? rows.filter((r) => pickGroup(r) === pickGroup(kind)) : rows;
  const all = pick ? pickAllState(ofKind, pick.picked) : 'none';
  return (
    <section className="flex flex-col">
      {/* The section's name stays under the tab bar while its rows pass below it. */}
      <h2 className="sticky top-0 z-20 flex min-h-9 items-center gap-2.5 border-b border-border bg-bg px-2 text-sm font-medium text-fg">
        {fold && (
          <button
            type="button"
            {...keep}
            aria-expanded={open}
            onClick={() => fold.setOpen(!open)}
            className="flex min-h-9 min-w-0 flex-1 items-center gap-1.5 text-left"
          >
            <ChevronRight size={14} aria-hidden className={`shrink-0 text-muted transition-transform ${open ? 'rotate-90' : ''}`} />
            {title}
            <span className="text-muted tabular-nums">{count}</span>
            {!open && fold.fresh && <UnreadDot label="New" />}
            {!open && fold.end && <span className="ml-auto text-xs font-normal text-muted tabular-nums">{fold.end}</span>}
          </button>
        )}
        {pick && open && rows.length > 0 && (
          <input
            type="checkbox"
            aria-label={`Pick every row of ${title}`}
            title={`Pick every row of ${title}`}
            checked={all === 'all'}
            ref={(box) => {
              if (box) box.indeterminate = all === 'some';
            }}
            onChange={() => pick.pickAll(ofKind, all !== 'all')}
            className="size-4 accent-accent"
          />
        )}
        {!fold && (
          <>
            <span>{title}</span>
            <span className="flex-1 text-muted tabular-nums">{count > 0 ? count : ''}</span>
          </>
        )}
        {action}
      </h2>
      {open && <Rows>{children}</Rows>}
      {count === 0 && <p className="px-2 py-3 text-muted">{empty}</p>}
    </section>
  );
}
