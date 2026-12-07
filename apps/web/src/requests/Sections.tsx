// Requests' list sections: a heading with a box that picks every row of it, over rows that open and close their height.
import { AnimatePresence, motion } from 'framer-motion';
import { Children, isValidElement, type ReactNode } from 'react';
import { pickAllState, pickGroup, type Picked } from '@handline/app-core/requests';
import { spring } from '#src/motion.ts';
import { usePick } from '#src/requests/RowMenu.tsx';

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

/** A section of the list. Its title holds a box that picks every row of it, beside picks in other sections. */
export function Section({
  title,
  rows,
  count = rows.length,
  empty,
  action,
  children,
}: {
  title: string;
  /** The rows it picks from; `count`, every row it shows (another cluster's too). */
  rows: Picked[];
  count?: number;
  empty: string;
  action?: ReactNode;
  children?: ReactNode;
}) {
  const pick = usePick();
  // The box stands for one kind: the kind picked, else the top row's.
  const kind = pick?.picked.values().next().value ?? rows[0];
  const ofKind = kind ? rows.filter((r) => pickGroup(r) === pickGroup(kind)) : rows;
  const all = pick ? pickAllState(ofKind, pick.picked) : 'none';
  return (
    <section className="flex flex-col">
      {/* The section's name stays under the tab bar while its rows pass below it. */}
      <h2 className="sticky top-0 z-20 flex min-h-9 items-center gap-2.5 border-b border-border bg-bg px-2 text-sm font-medium text-fg">
        {pick && rows.length > 0 && (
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
        <span>{title}</span>
        <span className="flex-1 text-muted tabular-nums">{count > 0 ? count : ''}</span>
        {action}
      </h2>
      <Rows>{children}</Rows>
      {count === 0 && <p className="px-2 py-3 text-muted">{empty}</p>}
    </section>
  );
}
