// A workspace's rows by group: those in no group first, then each group under its grey name. A row is dragged between groups, onto a
// group's name, onto the workspace's own heading (no group) or onto New group, which shows at the list's end while a row is dragged.
import { byGroup } from '@handline/app-core/shared';
import { groupFold, useNav, useGroupChange } from '@handline/app-data';
import type { Workspace, WorkspaceGroup } from '@handline/client';
import { ChevronDown, ChevronRight, Pencil, Plus, Trash2 } from 'lucide-react';
import { useState, useSyncExternalStore, type DragEvent, type KeyboardEvent, type ReactNode } from 'react';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { AgentRows, type Pick } from '#src/sidebar/AgentRows.tsx';
import type { Merged } from '#src/sidebar/Beside.tsx';
import { drag, takeRow, useDragging } from '#src/sidebar/Section.tsx';
import { FoldMarks } from '#src/sidebar/Unread.tsx';
import { DropArea } from '#src/ui/dropTarget.tsx';
import { ContextMenu, MenuItem } from '#src/ui/Menu.tsx';

/** Which group of which workspace a dragged row would land last in: a group's id, or 'none'. One at a time, so a store. */
type Lit = { ws: string; group: number | 'none' } | null;
let lit: Lit = null;
const heard = new Set<() => void>();
const light = (next: Lit) => {
  if (next?.ws === lit?.ws && next?.group === lit?.group) return;
  lit = next;
  for (const f of heard) f();
};
const useLit = (ws: string): number | 'none' | null =>
  useSyncExternalStore(
    (f) => {
      heard.add(f);
      return () => heard.delete(f);
    },
    () => (lit?.ws === ws ? lit.group : null),
  );

/** The group heading being dragged to reorder the groups. */
const groupDrag: { current: { ws: string; group: number } | null } = { current: null };

/** The row being given a new group's name, in the workspace it is in: started from a drop on New group or from the row's menu. */
let naming: { ws: string; agent: string } | null = null;
const nameHeard = new Set<() => void>();
export const askGroupName = (ws: string, agent: string | null) => {
  naming = agent ? { ws, agent } : null;
  for (const f of nameHeard) f();
};
const useNaming = (ws: string): string | null =>
  useSyncExternalStore(
    (f) => {
      nameHeard.add(f);
      return () => nameHeard.delete(f);
    },
    () => (naming?.ws === ws ? naming.agent : null),
  );

const inScope = (ws: string) => drag.current?.scope === ws;

/** Sends changes to `ws`'s groups; a row moved to a group goes where `names` says in the person's order. */
function useGroupMoves(ws: string, onMove: (names: string[]) => void) {
  const change = useGroupChange(ws);
  const send = (op: Parameters<typeof change.mutate>[0]['op']) => change.mutate({ workspace: ws, op });
  const move = (group: number | null) => (name: string, names: string[]) => {
    send({ op: 'move', agent: name, group });
    onMove(names);
  };
  /** A row put last in a group (or in none), unless it is there already. */
  const last = (group: number | null, inIt: Merged[]) => (name: string) => {
    if (inIt.some((a) => a.key === name)) return;
    move(group)(name, [...inIt.map((a) => a.key), name]);
  };
  return { send, move, last };
}

/** The workspace's heading takes a row of a group back to no group, last there; the rows in no group tint meanwhile. */
export function NoGroupDrop({
  ws,
  agents,
  onMove,
  children,
}: {
  ws: Workspace;
  agents: Merged[];
  onMove: (names: string[]) => void;
  children: ReactNode;
}) {
  const { last } = useGroupMoves(ws.key, onMove);
  const none = byGroup(ws, agents).find((g) => !g.group)?.agents ?? [];
  const over = (e: DragEvent) => {
    e.stopPropagation();
    light({ ws: ws.key, group: 'none' });
  };
  const drop = (e: DragEvent) => {
    e.stopPropagation();
    last(null, none)(takeRow());
  };
  return (
    <DropArea accepts={() => inScope(ws.key)} onOver={over} onLeave={() => light(null)} onDrop={drop}>
      {children}
    </DropArea>
  );
}

function NameField({ start, onDone }: { start: string; onDone: (name: string | null) => void }) {
  const [name, setName] = useState(start);
  const keep = () => onDone(name.trim() || null);
  const key = (e: KeyboardEvent) => {
    if (e.nativeEvent.isComposing) return;
    if (e.key === 'Enter') keep();
    if (e.key === 'Escape') onDone(null);
  };
  return (
    <input
      autoFocus
      aria-label="Group name"
      // eslint-disable-next-line kept/use-kept -- saved or dropped on blur, so leaving the tab leaves nothing unsaved
      value={name}
      onChange={(e) => setName(e.target.value)}
      onKeyDown={key}
      onBlur={keep}
      className="mx-1 h-6 w-40 rounded-sm border border-accent bg-bg px-1.5 text-xs text-fg outline-none"
    />
  );
}

/** A group's grey name and its chevron; folded, the marks a folded workspace shows. It takes a row (last in the group) and another group's
 *  name (placed before or after it), and is dragged to reorder the groups. */
function GroupHeading({
  ws,
  group,
  agents,
  folded,
  onFold,
  onRow,
  onGroup,
  onRename,
  onRemove,
}: {
  ws: string;
  group: WorkspaceGroup;
  agents: Merged[];
  folded: boolean;
  onFold?: () => void;
  onRow: (name: string) => void;
  onGroup: (moved: number, after: boolean) => void;
  onRename: (name: string) => void;
  onRemove: () => void;
}) {
  const [renaming, setRenaming] = useState(false);
  const [line, setLine] = useState<'before' | 'after' | null>(null);
  const keep = useKeepPlace(folded);
  const groupIn = () => groupDrag.current?.ws === ws && groupDrag.current.group !== group.id;
  const over = (e: DragEvent<Element>) => {
    e.stopPropagation();
    if (groupIn()) {
      const r = e.currentTarget.getBoundingClientRect();
      setLine(e.clientY > r.top + r.height / 2 ? 'after' : 'before');
    } else light({ ws, group: group.id });
  };
  const start = (e: DragEvent) => {
    e.stopPropagation();
    groupDrag.current = { ws, group: group.id };
  };
  const leave = () => {
    setLine(null);
    light(null);
  };
  const drop = (e: DragEvent) => {
    e.stopPropagation();
    if (drag.current) onRow(takeRow());
    else if (groupDrag.current) onGroup(groupDrag.current.group, line === 'after');
    setLine(null);
  };
  const renamed = (name: string | null) => {
    setRenaming(false);
    if (name && name !== group.name) onRename(name);
  };
  const heading = (
    <DropArea
      draggable={group.id > 0 && !renaming}
      onDragStart={start}
      onDragEnd={() => (groupDrag.current = null)}
      accepts={() => inScope(ws) || groupIn()}
      onOver={over}
      onLeave={leave}
      onDrop={drop}
      className="relative flex h-8 items-center gap-1 px-2 pt-2 text-xs text-muted"
    >
      {line && (
        <span
          className={`pointer-events-none absolute inset-x-1 h-0.5 rounded-full bg-accent ${line === 'after' ? '-bottom-1' : '-top-1'}`}
        />
      )}
      {renaming ? <NameField start={group.name} onDone={renamed} /> : <span className="truncate">{group.name}</span>}
      {onFold && !renaming && (
        <button
          type="button"
          aria-label={folded ? `Unfold ${group.name}` : `Fold ${group.name}`}
          {...keep}
          aria-expanded={!folded}
          onClick={onFold}
          className="shrink-0 rounded outline-none hover:text-fg focus-visible:text-fg"
        >
          {folded ? <ChevronRight size={12} /> : <ChevronDown size={12} />}
        </button>
      )}
      <span className="flex-1" />
      {folded && onFold && <FoldMarks agents={agents} folded onFilter={onFold} />}
    </DropArea>
  );
  if (group.id < 0) return heading;
  return (
    <ContextMenu
      items={
        <>
          <MenuItem icon={<Pencil size={14} />} onClick={() => setRenaming(true)}>
            Rename group…
          </MenuItem>
          <MenuItem icon={<Trash2 size={14} />} onClick={onRemove}>
            Remove group
          </MenuItem>
        </>
      }
    >
      {heading}
    </ContextMenu>
  );
}

/** A dashed line at the end of the workspace's list while one of its rows is dragged: dropped there, the row starts a group. */
function NewGroupLine({ ws, onDrop }: { ws: string; onDrop: (name: string) => void }) {
  const drop = (e: DragEvent) => {
    e.stopPropagation();
    onDrop(takeRow());
  };
  return (
    <DropArea
      accepts={() => inScope(ws)}
      onOver={(e) => e.stopPropagation()}
      onDrop={drop}
      className="mx-1 mt-2 flex h-7 items-center gap-1.5 rounded-md border border-dashed border-border px-2 text-xs text-muted data-over:border-accent data-over:bg-selected"
    >
      <Plus size={12} />
      New group
    </DropArea>
  );
}

/** The rows of a workspace, by group. `onMove(names)` puts rows in the person's order, as the plain list does. */
export function GroupRows({
  ws,
  agents,
  pick,
  onMove,
}: {
  ws: Workspace;
  agents: Merged[];
  pick: Pick;
  onMove: (names: string[]) => void;
}) {
  const { nav, toggleFold } = useNav();
  const dragging = useDragging() === ws.key;
  const on = useLit(ws.key);
  const naming = useNaming(ws.key);
  const setNaming = (agent: string | null) => askGroupName(ws.key, agent);
  const { send, move, last } = useGroupMoves(ws.key, onMove);
  const groups = byGroup(
    ws,
    agents.filter((a) => a.key !== naming),
  );
  const reorder = (moved: number, to: number, after: boolean) => {
    const ids = (ws.groups ?? []).map((t) => t.id).filter((id) => id !== moved);
    const i = ids.indexOf(to) + (after ? 1 : 0);
    send({ op: 'reorder', groups: [...ids.slice(0, i), moved, ...ids.slice(i)] });
  };
  const made = (name: string | null) => {
    if (name && naming) send({ op: 'make', name, agents: [naming] });
    setNaming(null);
  };
  const tint = (group: number | 'none') => (on === group ? 'rounded-md bg-selected' : '');
  return (
    <>
      {groups.map(({ group, agents: inIt }) => {
        if (!group)
          return (
            <div key="none" className={`flex flex-col gap-1 ${tint('none')}`}>
              <AgentRows agents={inIt} pick={pick} onMove={onMove} here={ws.key} scope={ws.key} onTake={move(null)} />
            </div>
          );
        const folded = nav.folded.includes(groupFold(group.id));
        return (
          <div key={group.id} className={`flex flex-col gap-1 ${tint(group.id)}`}>
            <GroupHeading
              ws={ws.key}
              group={group}
              agents={inIt}
              folded={folded}
              onFold={group.id > 0 ? () => toggleFold(groupFold(group.id)) : undefined}
              onRow={last(group.id, inIt)}
              onGroup={(moved, after) => reorder(moved, group.id, after)}
              onRename={(name) => send({ op: 'rename', group: group.id, name })}
              onRemove={() => send({ op: 'remove', group: group.id })}
            />
            {!folded && <AgentRows agents={inIt} pick={pick} onMove={onMove} here={ws.key} scope={ws.key} onTake={move(group.id)} />}
          </div>
        );
      })}
      {naming ? (
        <div className="flex flex-col gap-1">
          <div className="mt-2 flex h-6 items-center">
            <NameField start="" onDone={made} />
          </div>
          <AgentRows agents={agents.filter((a) => a.key === naming)} pick={pick} onMove={() => {}} here={ws.key} />
        </div>
      ) : (
        dragging && <NewGroupLine ws={ws.key} onDrop={setNaming} />
      )}
    </>
  );
}
