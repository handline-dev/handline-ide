// A sidebar section: a heading under a full-width line (fold, title, marks, action), its rows, and a drop target for an agent row.
import { AnimatePresence, motion } from 'framer-motion';
import { ChevronDown, ChevronRight } from 'lucide-react';
import { useSyncExternalStore, type DragEvent, type MouseEvent, type ReactNode } from 'react';
import { spring } from '#src/motion.ts';
import { useOpenable } from '#src/layout/openable.tsx';
import type { Placing } from '#src/sidebar/workspaceDrag.ts';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { dragChip } from '#src/ui/dnd.tsx';
import { useDropTarget } from '#src/ui/dropTarget.tsx';

/** The agent row being dragged, the list it came from and its workspace (`scope`): a drop reorders within that list, or moves it to
 *  another group of the same workspace. */
export const drag: { current: { name: string; group: string; scope?: string } | null } = { current: null };

let dragging: string | null = null;
const heard = new Set<() => void>();

function setDragging(scope: string | null) {
  if (scope === dragging) return;
  dragging = scope;
  for (const f of heard) f();
}

export function startDrag(row: NonNullable<typeof drag.current>) {
  drag.current = row;
  setDragging(row.scope ?? null);
}

/** Called on the row's dragend, and by a drop that moves the row to another list: its element is replaced, so no dragend reaches it. */
export function endDrag() {
  drag.current = null;
  setDragging(null);
}

/** The workspace a row is dragged in now, or null: only that workspace offers a new group. */
export const useDragging = () =>
  useSyncExternalStore(
    (f) => {
      heard.add(f);
      return () => heard.delete(f);
    },
    () => dragging,
  );

/** The agent of the row dropped here, its drag ended. */
export function takeRow(): string {
  const { name } = drag.current!;
  endDrag();
  return name;
}

/** `ownMenu`: the heading has a right-click menu of its own, which lists the open items itself. `onOpen` hears a click open it. */
function TitleLink({
  opens,
  title,
  ownMenu,
  placing,
  onOpen,
}: {
  opens: string;
  title: string;
  ownMenu: boolean;
  placing?: Placing;
  onOpen?: () => void;
}) {
  const open = useOpenable(opens, { menu: !ownMenu });
  const pickUp = (e: DragEvent) => {
    open.onDragStart?.(e);
    dragChip(e, title);
    placing?.onPick();
  };
  const click = (e: MouseEvent) => {
    open.onClick(e);
    onOpen?.();
  };
  return (
    <button
      type="button"
      {...open}
      onClick={click}
      onDragStart={pickUp}
      onDragEnd={placing?.onEnd}
      title={title}
      className="min-w-0 truncate rounded-sm text-left outline-none hover:text-fg focus-visible:text-fg"
    >
      {title}
    </button>
  );
}

/** A sidebar section under a full-width line: a heading (with an optional action), then its rows. */
export function Section({
  title,
  icon,
  action,
  accepts,
  onAgentDrop,
  placing,
  folded,
  shows,
  onFold,
  opens,
  onOpen,
  word,
  marks,
  around,
  add,
  under,
  children,
}: {
  /** Drawn under the heading, before the rows (a move's bar). */
  under?: ReactNode;
  /** Always shown at the heading's right: the section's most common action (New agent). */
  add?: ReactNode;
  /** Wraps the heading: a right-click menu of what the section names. */
  around?: (heading: ReactNode) => ReactNode;
  /** Drawn at the header's right: what waits inside. */
  marks?: ReactNode;
  title: string;
  /** Whose it is, after the title: another cluster's name. */
  word?: ReactNode;
  /** What the title opens as a tab: a workspace's page. */
  opens?: string;
  /** The title clicked to open it. */
  onOpen?: () => void;
  /** Folded: header only. onFold adds the chevron. */
  folded?: boolean;
  onFold?: () => void;
  /** Rows shown though folded: a mark's filtered list. */
  shows?: boolean;
  icon?: ReactNode;
  action?: ReactNode;
  /** Whether an agent dragged from another section may land here, and what landing does. */
  accepts?: (name: string) => boolean;
  onAgentDrop?: (name: string) => void;
  /** Its title is dragged to place it among the other sections, and it takes one of them. */
  placing?: Placing;
  children: ReactNode;
}) {
  const keep = useKeepPlace(folded);
  const take = useDropTarget(
    placing?.drop ?? {
      accepts: () => !!drag.current && !!accepts?.(drag.current.name),
      onDrop: () => onAgentDrop?.(takeRow()),
    },
  );
  // Its action overlays the heading's right while the pointer is on it, one has focus or its menu is open; it holds no room at rest.
  const heading = (
    <div className="group @container relative flex h-7 items-center justify-between gap-2 px-2">
      <h2 className="flex min-w-12 flex-1 items-center gap-1.5 text-xs font-medium text-muted">
        {icon}
        {opens ? (
          <TitleLink opens={opens} title={title} ownMenu={!!around} placing={placing} onOpen={onOpen} />
        ) : (
          <span title={title} className="truncate">
            {title}
          </span>
        )}
        {onFold && (
          <button
            type="button"
            aria-label={folded ? `Unfold ${title}` : `Fold ${title}`}
            {...keep}
            aria-expanded={!folded}
            onClick={onFold}
            className={`shrink-0 rounded text-muted ${folded ? '' : 'opacity-0 group-hover:opacity-100 focus-visible:opacity-100 [@media(hover:none)]:opacity-100'} outline-none hover:text-fg focus-visible:text-fg`}
          >
            {folded ? <ChevronRight size={12} /> : <ChevronDown size={12} />}
          </button>
        )}
      </h2>
      {action && (
        <span className="absolute inset-y-0 right-9 hidden items-center bg-bg group-hover:flex focus-within:flex has-aria-expanded:flex [@media(hover:none)]:flex">
          {action}
        </span>
      )}
      {word}
      {marks}
      {add}
    </div>
  );
  return (
    // It moves with the same spring as its rows, so a heading never runs ahead of them; a removed one closes up instead of vanishing.
    <motion.section
      layout="position"
      exit={{ height: 0, opacity: 0, paddingTop: 0, paddingBottom: 0, overflow: 'hidden' }}
      transition={spring}
      className={`relative -mx-2 flex flex-col border-t border-border px-2 pt-1 pb-1 transition ${take.over && !placing ? 'bg-selected' : ''} ${placing?.carried ? 'opacity-45' : ''}`}
      {...take.handlers}
    >
      {placing?.line && (
        <span
          className={`pointer-events-none absolute inset-x-1 h-0.5 rounded-full bg-accent ${placing.line === 'top' ? '-top-px' : 'bottom-0'}`}
        />
      )}
      {around ? around(heading) : heading}
      {under}
      {/* Its rows open and close in the flow, so the sections below move with them. */}
      <AnimatePresence initial={false}>
        {(!folded || shows) && (
          <motion.div
            key="rows"
            initial={{ height: 0 }}
            animate={{ height: 'auto' }}
            exit={{ height: 0 }}
            transition={spring}
            className="overflow-hidden"
          >
            <div className="flex flex-col gap-1 pt-1 pb-1">{children}</div>
          </motion.div>
        )}
      </AnimatePresence>
    </motion.section>
  );
}
