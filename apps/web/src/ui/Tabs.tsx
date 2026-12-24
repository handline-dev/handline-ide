import { useLayer } from '#src/ui/layers.tsx';
import { howOf, type How } from '#src/layout/openTab.tsx';
import { AppWindow, ArrowLeftToLine, Plus, X } from 'lucide-react';
import { useEffect, useRef, useState, type ReactNode, type MouseEvent } from 'react';
import { clickPick, dragged, noPick, type Pick } from '#src/ui/tabPick.ts';
import { dragChip } from '#src/ui/dnd.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useSpringOpen } from '#src/ui/springOpen.ts';
import { useScrollFade } from '#src/ui/ScrollFade.tsx';
import { ContextMenu, Menu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';

/** The + menu always adds a tab: a plain pick is a new tab, not the shown one replaced. */
const paneOf = (e: Parameters<typeof howOf>[0]): How => (howOf(e) === 'here' ? 'tab' : howOf(e));

/** `closable: false` pins a tab: no close button, and onClose is never called for it. `dot`: what marks it right of its label. */
/** `label`: what the tab shows when it is not its plain `title` (a joined cluster's tab, named with that cluster's names). */
export type TabItem = {
  id: string;
  title: string;
  label?: ReactNode;
  closable?: boolean;
  icon?: ReactNode;
  dot?: ReactNode;
  mark?: ReactNode;
};

const moveLabel = (to: 'new' | 'main', n: number) => {
  const where = to === 'new' ? 'new' : 'main';
  return n > 1 ? `Move ${n} tabs to ${where} window` : `Move to ${where} window`;
};

export function Tab({
  tab,
  active,
  picked = false,
  faded = false,
  onSelect,
  onPress,
  onClose,
  onDragStart,
  onDragEnd,
}: {
  tab: TabItem;
  active: boolean;
  /** One of several tabs picked together (Cmd/Ctrl+click, Shift+click). */
  picked?: boolean;
  /** Being dragged away with the others picked. */
  faded?: boolean;
  onSelect: () => void;
  /** A click, with its keys; without it a click selects. */
  onPress?: (e: React.MouseEvent) => void;
  onDragEnd?: (e: React.DragEvent) => void;
  onClose: () => void;
  /** Makes the tab draggable, a pinned one too; fill the drag's dataTransfer here. */
  onDragStart?: (e: React.DragEvent) => void;
}) {
  const closable = tab.closable !== false;
  const draggable = !!onDragStart;
  // Files held over a tab bring it up, so they can be dropped in it.
  const spring = useSpringOpen(onSelect);
  // The shown tab is always in view of a bar that scrolls.
  const el = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (active) el.current?.scrollIntoView?.({ block: 'nearest', inline: 'center' });
  }, [active]);
  const look = picked
    ? 'bg-accent/12 text-fg ring-1 ring-accent/45 ring-inset'
    : active
      ? 'bg-hover text-fg'
      : 'text-muted hover:bg-hover/50 hover:text-fg';
  const closeTab = (e: MouseEvent<HTMLButtonElement>) => {
    e.stopPropagation();
    onClose();
  };
  return (
    <div
      ref={el}
      {...spring.props}
      draggable={draggable}
      onDragStart={draggable ? onDragStart : undefined}
      onDragEnd={onDragEnd}
      onClick={onPress ?? onSelect}
      className={`group relative flex h-7 select-none w-40 shrink-0 cursor-default items-center gap-1 rounded-md text-sm px-3 ${look} ${faded ? 'opacity-35' : ''}`}
    >
      <button
        type="button"
        role="tab"
        aria-selected={active}
        className="flex min-w-0 flex-1 cursor-default items-center gap-1 rounded-md text-left outline-none focus-visible:ring-2 focus-visible:ring-accent/60"
      >
        {tab.icon && <span className="grid shrink-0 place-items-center text-muted">{tab.icon}</span>}
        <span className="flex-1 truncate">{tab.label ?? tab.title}</span>
      </button>
      {tab.mark}
      {tab.dot}
      {closable && (
        <span className="invisible absolute inset-y-0 right-1 grid place-items-center group-focus-within:visible group-hover:visible">
          <IconButton size="sm" label={`Close ${tab.title}`} onClick={closeTab}>
            <X size={12} />
          </IconButton>
        </span>
      )}
    </div>
  );
}

export function TabBar({
  tabs,
  active,
  onSelect,
  onClose,
  onCloseTabs,
  newTabKinds = [],
  onAdd,
  onTabDragStart,
  move,
  onDragOut,
}: {
  tabs: TabItem[];
  active: string | null;
  onSelect: (id: string) => void;
  onClose: (id: string) => void;
  /** Right-click on a tab: Close others, Close tabs to the right, Close all (pinned tabs stay). */
  onCloseTabs?: (ids: string[]) => void;
  /** What + can open: a menu of these; picking one calls onAdd with its kind.
   * `hint` is said muted at its right (whose worktree a Terminal opens in). */
  newTabKinds?: { kind: string; label: string; icon?: ReactNode; hint?: string }[];
  onAdd?: (kind: string, how: How) => void;
  /** A drag from tab `id`; `ids` is what it carries: the picked tabs when `id` is one of them, else `id` alone. */
  onTabDragStart?: (id: string, ids: string[], e: React.DragEvent) => void;
  /** Right-click's first item: the tabs go to a new window (`to: 'new'`) or back to the main one. `can` says whether they may leave this window. */
  move?: { to: 'new' | 'main'; can: (ids: string[]) => boolean; onMove: (ids: string[]) => void };
  /** A drag let go past this window's edge, with what it carried and the screen point it was dropped at. */
  onDragOut?: (ids: string[], at: { x: number; y: number }) => void;
}) {
  const [pick, setPick] = useState<Pick>(noPick);
  const strip = useRef<HTMLDivElement>(null);
  const fade = useScrollFade(strip); // the edges fade while more tabs are off that side
  const [dragging, setDragging] = useState(false);
  const ids = tabs.map((t) => t.id);
  const key = ids.join('|');
  // A move out of this bar unmounts the dragged tab, so its dragend may never come: a changed bar lets go of the drag.
  const [seen, setSeen] = useState(key);
  if (seen !== key) {
    setSeen(key);
    setDragging(false);
  }
  const shown = new Set(pick.picked.length > 1 ? pick.picked.filter((id) => ids.includes(id)) : []);
  // Escape lets go of the pick.
  useLayer({ close: () => setPick(noPick), on: shown.size > 0 });
  const click = (id: string, e: React.MouseEvent) => {
    const next = clickPick({ p: pick, ids, active, id, m: { add: e.metaKey || e.ctrlKey, range: e.shiftKey } });
    setPick(next);
    if (next.show) onSelect(id);
  };
  return (
    // Tabs keep their width; the strip scrolls sideways, by wheel too; + stays at the end.
    <div className="flex h-10 items-center gap-1 border-b border-border bg-surface px-2">
      <div
        ref={strip}
        style={fade}
        role="tablist"
        aria-multiselectable
        onWheel={(e) => {
          if (Math.abs(e.deltaY) > Math.abs(e.deltaX)) e.currentTarget.scrollLeft += e.deltaY;
        }}
        className="flex min-w-0 items-center gap-1 overflow-x-auto"
      >
        {tabs.map((t, i) => {
          const endTabDrag = (e: React.DragEvent) => {
            if (dragging) setPick(noPick);
            setDragging(false);
            const away = e.clientX < 0 || e.clientY < 0 || e.clientX > window.innerWidth || e.clientY > window.innerHeight;
            if (onDragOut && away && e.dataTransfer.dropEffect === 'none')
              onDragOut(dragged({ ...pick, picked: [...shown] }, t.id), { x: e.screenX, y: e.screenY });
          };
          const tab = (
            <Tab
              key={t.id}
              tab={t}
              active={t.id === active}
              picked={shown.has(t.id)}
              faded={dragging && shown.has(t.id)}
              onSelect={() => onSelect(t.id)}
              onPress={(e) => click(t.id, e)}
              onClose={() => t.closable !== false && onClose(t.id)}
              onDragStart={
                onTabDragStart &&
                ((e) => {
                  const carried = dragged({ ...pick, picked: [...shown] }, t.id);
                  if (carried.length > 1) {
                    setDragging(true);
                    dragChip(e, `${carried.length} tabs`);
                  }
                  onTabDragStart(t.id, carried, e);
                })
              }
              onDragEnd={endTabDrag}
            />
          );
          if (!onCloseTabs) return tab;
          const closable = (l: TabItem[]) => l.filter((x) => x.closable !== false).map((x) => x.id);
          const others = closable(tabs.filter((x) => x.id !== t.id));
          const right = closable(tabs.slice(i + 1));
          const picked = shown.has(t.id) ? closable(tabs.filter((x) => shown.has(x.id))) : [];
          const carried = dragged({ ...pick, picked: [...shown] }, t.id);
          const moveCarried = () => {
            setPick(noPick);
            move?.onMove(carried);
          };
          const closePicked = () => {
            setPick(noPick);
            onCloseTabs(picked);
          };
          return (
            <ContextMenu
              key={t.id}
              items={
                <>
                  {move && (
                    <>
                      <MenuItem
                        icon={move.to === 'new' ? <AppWindow size={14} /> : <ArrowLeftToLine size={14} />}
                        disabled={!move.can(carried)}
                        onClick={moveCarried}
                      >
                        {moveLabel(move.to, carried.length)}
                      </MenuItem>
                      <MenuSeparator />
                    </>
                  )}
                  {picked.length > 1 ? (
                    <MenuItem onClick={closePicked}>Close {picked.length} picked tabs</MenuItem>
                  ) : (
                    <MenuItem disabled={t.closable === false} onClick={() => onClose(t.id)}>
                      Close
                    </MenuItem>
                  )}
                  <MenuItem disabled={!others.length} onClick={() => onCloseTabs(others)}>
                    Close others
                  </MenuItem>
                  <MenuItem disabled={!right.length} onClick={() => onCloseTabs(right)}>
                    Close tabs to the right
                  </MenuItem>
                  <MenuSeparator />
                  <MenuItem disabled={!closable(tabs).length} onClick={() => onCloseTabs(closable(tabs))}>
                    Close all
                  </MenuItem>
                </>
              }
            >
              {tab}
            </ContextMenu>
          );
        })}
      </div>
      {onAdd && newTabKinds.length > 0 && (
        <Menu
          trigger={
            <IconButton label="New tab">
              <Plus size={16} />
            </IconButton>
          }
        >
          {newTabKinds.map((k) => (
            <MenuItem key={k.kind} icon={k.icon} onClick={(e) => onAdd(k.kind, paneOf(e))}>
              <span className="flex items-center justify-between gap-4">
                {k.label}
                {k.hint && <span className="text-muted">{k.hint}</span>}
              </span>
            </MenuItem>
          ))}
        </Menu>
      )}
    </div>
  );
}
