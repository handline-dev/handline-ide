// The card that opens while the pointer rests on a person or its desk in an office (Targets.tsx): who it is, its state, what it does and
// on what, and what the sidebar's agent card adds (tasks beside its own, device, jobs), with its branch's changes to open in a window.
import { useAgentStrip, useRead } from '@handline/app-data';
import type { AgentLook, AgentView, Worktree } from '@handline/client';
import { ChevronRight, Cpu, GitBranch } from 'lucide-react';
import type { ReactNode } from 'react';
import { JobList } from '#src/chat/agent/BackgroundItem.tsx';
import { withAgent } from '#src/layout/kinds.tsx';
import { DeviceLine } from '#src/settings/DeviceControls.tsx';
import { useAgentDevice } from '#src/settings/data/devices.ts';
import { BesideList, useWithSeats } from '#src/sidebar/Beside.tsx';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { DiffCount } from '#src/ui/DiffCount.tsx';
import { Linked } from '#src/ui/Markdown.tsx';
import { Face } from '#src/town/face.tsx';
import { asksOf, kindOf, markOf, stepsOf, waitingOf } from '#src/town/marks.ts';
import { AsksRows, WaitsRows } from '#src/ui/WaitsOn.tsx';
import { type Person } from '#src/town/model.ts';
import { ACTIVITY_WORD } from '@handline/app-core/shared';
import { useMe } from '@handline/app-react';
import { useTownShown } from '#src/town/Windows.tsx';
import { placeOf } from '#src/town/steady.ts';

/** How far along the person's task is, as the office bar counts it, and what waits behind it, in one quiet line; nothing when there is neither. */
function Progress({ person }: { person: Person }) {
  const steps = stepsOf(person.steps);
  const waiting = waitingOf(person);
  const parts = [steps && `${steps.text} steps`, waiting].filter(Boolean);
  return parts.length ? <p className="text-xs text-muted tabular-nums">{parts.join(' · ')}</p> : null;
}

/** The agent's own worktree while it has changed files, read only while `on` (the pointer rests on it). */
export function useChanged(agent: string, on: boolean): Worktree | undefined {
  const path = useRead('agent.get', { agent }, { enabled: on }).data?.worktree?.path;
  const list = useRead('worktrees.list', { owner: agent }, { enabled: on && !!path }).data;
  const row = list?.worktrees.find((w) => w.path === path);
  return row?.changed.length ? row : undefined;
}

/** Its branch and how much it changed; a click opens its Changes in a Town window. */
function ChangesLine({ person, row }: { person: Person; row: Worktree }) {
  const { show } = useTownShown();
  const added = row.changed.reduce((n, f) => n + f.added, 0);
  const deleted = row.changed.reduce((n, f) => n + f.deleted, 0);
  return (
    <button
      type="button"
      title="Open changes"
      onClick={() => show(withAgent('diff', person.key), `Changes · ${person.name}`)}
      className="-mx-1 flex min-w-0 items-center gap-1.5 rounded-sm px-1 py-0.5 text-xs text-muted outline-none hover:bg-hover hover:text-fg focus-visible:bg-hover"
    >
      <GitBranch size={12} className="shrink-0" />
      <span className="min-w-0 flex-1 truncate text-left">{row.branch}</span>
      <DiffCount added={added} deleted={deleted} />
      <ChevronRight size={14} className="shrink-0" aria-hidden />
    </button>
  );
}

/** `look`: what it is drawn as, for its face; `action`: what gets it going when it is stopped or on hold; `agent`: its
 *  row in agents.list, for its seats, device and jobs; `changed`: its worktree while it has changes. */
export function PersonCard({
  person: p,
  look,
  action,
  agent,
  changed,
}: {
  person: Person;
  look: AgentLook | undefined;
  action?: ReactNode;
  agent?: AgentView;
  changed?: Worktree;
}) {
  const doing = p.doing?.trim();
  // The reason only for one on hold or stopped, and only when it says more than the state's own word.
  const stuck = p.activity === 'held' || p.activity === 'error';
  const why = stuck && p.why?.trim() !== ACTIVITY_WORD[p.activity] ? p.why?.trim() : null;
  const me = useMe();
  const mark = markOf(p, me);
  const waits = mark === 'waits' || mark === 'you' ? p.waits : null;
  // What it asks the viewer, each task with its ask, its own first: named there, not again as what it does.
  const asks = asksOf(p, agent?.waits_on?.tasks, me).sort((x, y) => Number(y.task === p.task) - Number(x.task === p.task));
  const told = asks.some((t) => t.task === p.task);
  // On the sofa, its prompt cache gone: asleep, as the IDE says, and waking it starts a fresh session from its handoff note.
  const sofa = placeOf(p) === 'sofa';
  const act = sofa ? 'asleep' : p.activity;
  const kind = kindOf(p, useAgentStrip(p.key).data?.ctx_used);
  const [merged] = useWithSeats(agent ? [agent] : []);
  const device = useAgentDevice(p.key);
  const jobs = agent?.background ?? [];
  // With tasks beside its own, their list names its own too, in place of the line of what it does.
  const beside = !!merged?.beside?.length;
  const meta = changed || device || kind;
  return (
    <div className="flex w-72 flex-col gap-2 p-2 text-sm">
      <div className="flex items-center gap-2.5">
        {look && <Face look={look} size={40} whole />}
        <div className="flex min-w-0 flex-col">
          <span className="flex min-w-0 items-baseline gap-1.5">
            <span className="truncate font-medium">{p.name}</span>
            {p.team && p.team !== p.name && <span className="truncate text-xs text-muted">{p.team}</span>}
          </span>
          {p.role && <span className="line-clamp-2 text-xs text-muted">{p.role}</span>}
        </div>
      </div>
      {beside && merged ? (
        <div className="-mx-1 [&>div]:w-auto">
          <BesideList agent={merged} />
        </div>
      ) : (
        doing &&
        !told && (
          <p className="line-clamp-2">
            <Linked text={doing} />
          </p>
        )
      )}
      <Progress person={p} />
      {asks.length > 0 ? (
        <AsksRows tasks={asks} />
      ) : waits ? (
        <WaitsRows agent={p.key} tasks={waits} />
      ) : (
        <div className="flex items-start gap-1.5">
          <span className="flex h-5 shrink-0 items-center">
            <ActivityIcon act={act} />
          </span>
          <span className="min-w-0">
            {ACTIVITY_WORD[act]}
            {sofa && <span className="block text-muted">Wake: slower first reply</span>}
            {why && (
              <span className="text-muted">
                {' · '}
                <Linked text={why} />
              </span>
            )}
          </span>
        </div>
      )}
      {action && <div className="flex">{action}</div>}
      {jobs.length > 0 && (
        <div className="-mx-2">
          <JobList jobs={jobs} />
        </div>
      )}
      {meta && (
        <div className="flex flex-col gap-1 border-t border-border pt-2">
          {changed && <ChangesLine person={p} row={changed} />}
          {device && <DeviceLine device={device} />}
          {kind && (
            <span className="flex items-center gap-1.5 text-xs text-muted">
              <Cpu size={12} className="shrink-0" />
              {kind}
            </span>
          )}
        </div>
      )}
    </div>
  );
}
