import { type ReactNode } from 'react';
import { AnimatePresence, motion } from 'framer-motion';
import { spring as ease } from '#src/motion.ts';
import { useOpenable } from '#src/layout/openable.tsx';
import { useSpringOpen } from '#src/ui/springOpen.ts';

/** A sidebar row: click shows it in the focused tab, drag drops it on a tab bar or a pane's edge. */
export function Row({
  opens,
  title,
  icon,
  selected = false,
  trail,
  mark,
  dim = false,
  note,
  unread = 0,
  menu = true,
  onShow,
  enterRow,
}: {
  opens: string;
  title: string;
  /** Before the title; a row without one starts its title flush left. */
  icon?: ReactNode;
  /** At the very right, after the trail (an agent's status). */
  mark?: ReactNode;
  /** The title in the muted colour (an asleep agent). */
  dim?: boolean;
  /** True for the focused pane's item; 'other' for one another pane shows, lit more quietly. */
  selected?: boolean | 'other';
  /** Drawn at the right end, muted (a time). */
  trail?: ReactNode;
  /** A second line under the title, one line long (an unread message, or what it waits on). */
  note?: ReactNode;
  /** How many messages the note stands for, shown beside it when more than none. */
  unread?: number;
  /** False when the row sits in a menu of its own (an agent's), which has the open items at its top. */
  menu?: boolean;
  onShow: () => void;
  /** A row that Enter goes into, where the list stands in the town (nearKeys.ts). */
  enterRow?: boolean;
}) {
  // Held there, dragged files show the row, to be dropped where they go.
  const spring = useSpringOpen(onShow);
  return (
    <div
      {...spring.props}
      role="button"
      data-enter-row={enterRow || undefined}
      aria-current={selected === true || undefined}
      data-other={selected === 'other' || undefined}
      tabIndex={0}
      {...useOpenable(opens, { here: onShow, menu })}
      className="group flex cursor-default flex-col rounded-md px-2 py-0.5 text-base text-fg outline-none select-none focus-visible:bg-hover aria-[current]:bg-selected data-[other]:bg-selected-other data-[spring]:bg-hover"
    >
      <span className="flex h-5 items-center gap-1.5 group-aria-[current]:font-medium">
        {icon && <span className="grid size-4 shrink-0 place-items-center text-muted">{icon}</span>}
        <span title={title} className={`flex-1 truncate transition-colors ${dim ? 'text-muted' : ''}`}>
          {title}
        </span>
        {trail && <span className="shrink-0 text-xs text-muted tabular-nums">{trail}</span>}
        {mark && <span className="grid size-4 shrink-0 place-items-center">{mark}</span>}
      </span>
      {/* Under the title, from the name's left edge. */}
      <AnimatePresence initial={false}>
        {note && (
          <motion.span
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: 'auto', opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={ease}
            className="flex items-center gap-1.5 overflow-hidden text-xs text-muted"
          >
            {icon && <span className="w-4 shrink-0" />}
            <span className="min-w-0 flex-1 truncate">{note}</span>
            {unread > 0 && <span className="shrink-0 font-medium text-fg tabular-nums">{unread}</span>}
          </motion.span>
        )}
      </AnimatePresence>
    </div>
  );
}

/** How a row is marked: lit when the focused pane shows it, lit quietly when another pane does. */
export const markOf = (shown: string[], here: string | undefined, key: string): boolean | 'other' =>
  !shown.includes(key) ? false : key === here ? true : 'other';
