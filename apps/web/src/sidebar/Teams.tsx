// A workspace's rows by team: those in no team first, then each team under its grey name. A row is dragged between teams, onto a
// team's name, onto the workspace's own heading (no team) or onto New team, which shows at the list's end while a row is dragged.
import { byTeam } from '@handline/app-core/shared';
import { teamFold, useNav, useTeamChange } from '@handline/app-data';
import type { Workspace, WorkspaceTeam } from '@handline/client';
import { ChevronDown, ChevronRight, Pencil, Plus, Trash2 } from 'lucide-react';
import { useState, useSyncExternalStore, type DragEvent, type KeyboardEvent, type ReactNode } from 'react';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { AgentRows, type Pick } from '#src/sidebar/AgentRows.tsx';
import type { Merged } from '#src/sidebar/Beside.tsx';
import { drag, takeRow, useDragging } from '#src/sidebar/Section.tsx';
import { FoldMarks } from '#src/sidebar/Unread.tsx';
import { DropArea } from '#src/ui/dropTarget.tsx';
import { ContextMenu, MenuItem } from '#src/ui/Menu.tsx';

/** Which team of which workspace a dragged row would land last in: a team's id, or 'none'. One at a time, so a store. */
type Lit = { ws: string; team: number | 'none' } | null;
let lit: Lit = null;
const heard = new Set<() => void>();
const light = (next: Lit) => {
  if (next?.ws === lit?.ws && next?.team === lit?.team) return;
  lit = next;
  for (const f of heard) f();
};
const useLit = (ws: string): number | 'none' | null =>
  useSyncExternalStore(
    (f) => {
      heard.add(f);
      return () => heard.delete(f);
    },
    () => (lit?.ws === ws ? lit.team : null),
  );

/** The team heading being dragged to reorder the teams. */
const teamDrag: { current: { ws: string; team: number } | null } = { current: null };

/** The row being given a new team's name, in the workspace it is in: started from a drop on New team or from the row's menu. */
let naming: { ws: string; agent: string } | null = null;
const nameHeard = new Set<() => void>();
export const askTeamName = (ws: string, agent: string | null) => {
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

/** Sends changes to `ws`'s teams; a row moved to a team goes where `names` says in the person's order. */
function useTeamMoves(ws: string, onMove: (names: string[]) => void) {
  const change = useTeamChange(ws);
  const send = (op: Parameters<typeof change.mutate>[0]['op']) => change.mutate({ workspace: ws, op });
  const move = (team: number | null) => (name: string, names: string[]) => {
    send({ op: 'move', agent: name, team });
    onMove(names);
  };
  /** A row put last in a team (or in none), unless it is there already. */
  const last = (team: number | null, inIt: Merged[]) => (name: string) => {
    if (inIt.some((a) => a.key === name)) return;
    move(team)(name, [...inIt.map((a) => a.key), name]);
  };
  return { send, move, last };
}

/** The workspace's heading takes a row of a team back to no team, last there; the rows in no team tint meanwhile. */
export function NoTeamDrop({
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
  const { last } = useTeamMoves(ws.key, onMove);
  const none = byTeam(ws, agents).find((g) => !g.team)?.agents ?? [];
  const over = (e: DragEvent) => {
    e.stopPropagation();
    light({ ws: ws.key, team: 'none' });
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
      aria-label="Team name"
      // eslint-disable-next-line kept/use-kept -- saved or dropped on blur, so leaving the tab leaves nothing unsaved
      value={name}
      onChange={(e) => setName(e.target.value)}
      onKeyDown={key}
      onBlur={keep}
      className="mx-1 h-6 w-40 rounded-sm border border-accent bg-bg px-1.5 text-xs text-fg outline-none"
    />
  );
}

/** A team's grey name and its chevron; folded, the marks a folded workspace shows. It takes a row (last in the team) and another team's
 *  name (placed before or after it), and is dragged to reorder the teams. */
function TeamHeading({
  ws,
  team,
  agents,
  folded,
  onFold,
  onRow,
  onTeam,
  onRename,
  onRemove,
}: {
  ws: string;
  team: WorkspaceTeam;
  agents: Merged[];
  folded: boolean;
  onFold?: () => void;
  onRow: (name: string) => void;
  onTeam: (moved: number, after: boolean) => void;
  onRename: (name: string) => void;
  onRemove: () => void;
}) {
  const [renaming, setRenaming] = useState(false);
  const [line, setLine] = useState<'before' | 'after' | null>(null);
  const keep = useKeepPlace(folded);
  const teamIn = () => teamDrag.current?.ws === ws && teamDrag.current.team !== team.id;
  const over = (e: DragEvent<Element>) => {
    e.stopPropagation();
    if (teamIn()) {
      const r = e.currentTarget.getBoundingClientRect();
      setLine(e.clientY > r.top + r.height / 2 ? 'after' : 'before');
    } else light({ ws, team: team.id });
  };
  const start = (e: DragEvent) => {
    e.stopPropagation();
    teamDrag.current = { ws, team: team.id };
  };
  const leave = () => {
    setLine(null);
    light(null);
  };
  const drop = (e: DragEvent) => {
    e.stopPropagation();
    if (drag.current) onRow(takeRow());
    else if (teamDrag.current) onTeam(teamDrag.current.team, line === 'after');
    setLine(null);
  };
  const renamed = (name: string | null) => {
    setRenaming(false);
    if (name && name !== team.name) onRename(name);
  };
  const heading = (
    <DropArea
      draggable={team.id > 0 && !renaming}
      onDragStart={start}
      onDragEnd={() => (teamDrag.current = null)}
      accepts={() => inScope(ws) || teamIn()}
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
      {renaming ? <NameField start={team.name} onDone={renamed} /> : <span className="truncate">{team.name}</span>}
      {onFold && !renaming && (
        <button
          type="button"
          aria-label={folded ? `Unfold ${team.name}` : `Fold ${team.name}`}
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
  if (team.id < 0) return heading;
  return (
    <ContextMenu
      items={
        <>
          <MenuItem icon={<Pencil size={14} />} onClick={() => setRenaming(true)}>
            Rename team…
          </MenuItem>
          <MenuItem icon={<Trash2 size={14} />} onClick={onRemove}>
            Remove team
          </MenuItem>
        </>
      }
    >
      {heading}
    </ContextMenu>
  );
}

/** A dashed line at the end of the workspace's list while one of its rows is dragged: dropped there, the row starts a team. */
function NewTeamLine({ ws, onDrop }: { ws: string; onDrop: (name: string) => void }) {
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
      New team
    </DropArea>
  );
}

/** The rows of a workspace, by team. `onMove(names)` puts rows in the person's order, as the plain list does. */
export function TeamRows({ ws, agents, pick, onMove }: { ws: Workspace; agents: Merged[]; pick: Pick; onMove: (names: string[]) => void }) {
  const { nav, toggleFold } = useNav();
  const dragging = useDragging() === ws.key;
  const on = useLit(ws.key);
  const naming = useNaming(ws.key);
  const setNaming = (agent: string | null) => askTeamName(ws.key, agent);
  const { send, move, last } = useTeamMoves(ws.key, onMove);
  const groups = byTeam(
    ws,
    agents.filter((a) => a.key !== naming),
  );
  const reorder = (moved: number, to: number, after: boolean) => {
    const ids = (ws.teams ?? []).map((t) => t.id).filter((id) => id !== moved);
    const i = ids.indexOf(to) + (after ? 1 : 0);
    send({ op: 'reorder', teams: [...ids.slice(0, i), moved, ...ids.slice(i)] });
  };
  const made = (name: string | null) => {
    if (name && naming) send({ op: 'make', name, agents: [naming] });
    setNaming(null);
  };
  const tint = (team: number | 'none') => (on === team ? 'rounded-md bg-selected' : '');
  return (
    <>
      {groups.map(({ team, agents: inIt }) => {
        if (!team)
          return (
            <div key="none" className={`flex flex-col gap-1 ${tint('none')}`}>
              <AgentRows agents={inIt} pick={pick} onMove={onMove} here={ws.key} scope={ws.key} onTake={move(null)} />
            </div>
          );
        const folded = nav.folded.includes(teamFold(team.id));
        return (
          <div key={team.id} className={`flex flex-col gap-1 ${tint(team.id)}`}>
            <TeamHeading
              ws={ws.key}
              team={team}
              agents={inIt}
              folded={folded}
              onFold={team.id > 0 ? () => toggleFold(teamFold(team.id)) : undefined}
              onRow={last(team.id, inIt)}
              onTeam={(moved, after) => reorder(moved, team.id, after)}
              onRename={(name) => send({ op: 'rename', team: team.id, name })}
              onRemove={() => send({ op: 'remove', team: team.id })}
            />
            {!folded && <AgentRows agents={inIt} pick={pick} onMove={onMove} here={ws.key} scope={ws.key} onTake={move(team.id)} />}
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
        dragging && <NewTeamLine ws={ws.key} onDrop={setNaming} />
      )}
    </>
  );
}
