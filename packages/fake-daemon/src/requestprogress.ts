// requests.view's in_progress on the fake: each of a person's requests with work still given to agents, read through every task that
// serves it, as the daemon reads it (go/internal/reads/requestprogress.go).
import type { InProgressRequest, RequestStoppedWork, RequestWork, Task, WorkspaceRef } from '@handline/contract';
import type { ModuleHost } from '#src/modules.ts';
import type { Session } from '#src/session.ts';

type State = InProgressRequest['state'];
type Reason = RequestStoppedWork['reason'];
type Next = NonNullable<InProgressRequest['next']>;

const RANK: Record<State, number> = { running: 0, your_turn: 1, stopped: 2, up_next: 3 };

/** The request a task serves: its own number for a request's own task. */
const rootOf = (t: Task) => t.request ?? (t.my_request ? t.id : null);
const openTask = (t: Task) => t.state !== 'done' && t.state !== 'discarded';

/** Who acts on a task: the turn on top, else its acting, else its owner. */
const actingOf = (t: Task): string => t.turns?.at(-1)?.agent ?? t.acting ?? t.to;

/** The agent a task is given to: whoever acts on it, else its owner; none for a person's. */
function agentOf(d: ModuleHost, t: Task): string | null {
  return [actingOf(t), t.to].find((a) => d.sessions.has(a)) ?? null;
}

/** Why the agent cannot work on the task, and since when (null when unknown); null when nothing stops it. */
function stopOf(d: ModuleHost, s: Session, task: number): { reason: Reason; since: string | null } | null {
  const view = s.fx.view;
  const silent = view?.held_on?.silent_since;
  if (silent) return { reason: 'device_offline', since: new Date(silent * 1000).toISOString() };
  if (s.state === 'stalled') return { reason: 'stopped', since: view?.status?.since ?? s.since };
  if (view?.limit_wait) return { reason: 'usage_limit', since: view.limit_wait.since };
  if (s.fx.wall) return { reason: 'usage_limit', since: s.since };
  const paused = d.admin.paused;
  if (paused && view?.status?.reason === 'paused' && view.status.tasks.includes(task)) return { reason: 'paused', since: paused.since };
  return null;
}

interface Timed<T> {
  item: T;
  since: string | null;
}

interface Progress {
  root: Task;
  state: State;
  since: string | null;
  running: Timed<RequestWork>[];
  stopped: Timed<RequestStoppedWork>[];
  next: { item: Next; since: string | null; ownBlocked: boolean } | null;
}

/** The request takes the state of its work that ranks first, with the earliest time any work has stood in it. */
function set(p: Progress, state: State, since: string | null): void {
  const rank = RANK[state] - RANK[p.state];
  if (rank < 0 || (rank === 0 && (since === null || (p.since !== null && since < p.since)))) {
    p.state = state;
    p.since = since;
  }
}

/** One open task of a request, with the agent it is given to. */
interface Work {
  t: Task;
  agent: string;
  open: Map<number, Task>;
  person: string;
}

/** The first task in line, with what is ahead of it: another request's task it waits on, else its agent's current work. */
function lineUp(d: ModuleHost, p: Progress, { t, agent, open }: Work): void {
  const blockers = (t.blocked_by ?? []).flatMap((id) => open.get(id) ?? []);
  const ownBlocked = blockers.some((b) => rootOf(b) === p.root.id);
  if (p.next && !(p.next.ownBlocked && !ownBlocked)) return;
  const other = blockers.find((b) => rootOf(b) !== p.root.id && d.sessions.has(actingOf(b)));
  const current = d.sessions.get(agent)?.fx.task?.id;
  const busy = current !== undefined && current !== t.id;
  const ahead = other
    ? { agent: actingOf(other), behind: 'other_request' as const }
    : { agent: busy ? agent : null, behind: busy ? ('other_work' as const) : null };
  p.next = { item: { task: t.id, title: t.title, ...ahead }, since: t.waiting?.since ?? t.created, ownBlocked };
}

function add(d: ModuleHost, p: Progress, work: Work): void {
  const { t, agent, person } = work;
  const s = d.sessions.get(agent)!;
  const item = { task: t.id, title: t.title, agent };
  const stop = stopOf(d, s, t.id);
  if (stop) p.stopped.push({ item: { ...item, reason: stop.reason }, since: stop.since });
  const top = t.turns?.at(-1);
  if (top?.agent === person) set(p, 'your_turn', top.since);
  else if (stop) set(p, 'stopped', stop.since);
  else if (!t.waiting && actingOf(t) === agent && s.fx.task?.id === t.id && s.open) {
    p.running.push({ item, since: t.delivered });
    set(p, 'running', t.delivered);
  } else lineUp(d, p, work);
}

/** The earliest first, one with no time last. */
const byTime = <T>(list: Timed<T>[]): T[] =>
  list
    .sort((a, b) => Number(a.since === null) - Number(b.since === null) || (a.since ?? '').localeCompare(b.since ?? ''))
    .map((x) => x.item);

interface Read {
  person: string;
  /** Every task on the board. */
  tasks: Task[];
  /** Whether the person has the request put off for later. */
  later: (root: Task) => boolean;
  workspace: (root: Task) => WorkspaceRef | null;
}

/** How many sub-tasks the request's own task has, drafts too and discarded ones not, and how many are done. */
function subtasksOf(root: Task, tasks: Task[]): { total: number; done: number } {
  const live = tasks.filter((t) => t.parent === root.id && t.state !== 'discarded');
  return { total: live.length, done: live.filter((t) => t.state === 'done').length };
}

export function inProgress(d: ModuleHost, { person, tasks, later, workspace }: Read): InProgressRequest[] {
  const open = new Map(tasks.filter(openTask).map((t) => [t.id, t]));
  const alone = d.people.list().people.filter((x) => !x.removed && x.invited_until === null).length <= 1;
  const found = new Map<number, Progress>();
  for (const t of [...open.values()].sort((a, b) => (a.priority ?? 2) - (b.priority ?? 2) || a.id - b.id)) {
    const root = tasks.find((x) => x.id === rootOf(t));
    const agent = agentOf(d, t);
    if (!root || !agent || t.state === 'draft' || (!alone && root.requested_by !== person)) continue;
    const p = found.get(root.id) ?? { root, state: 'up_next' as const, since: null, running: [], stopped: [], next: null };
    found.set(root.id, p);
    add(d, p, { t, agent, open, person });
  }
  return [...found.values()]
    .sort((a, b) => a.root.id - b.root.id)
    .map((p) => ({
      task: p.root.id,
      title: p.root.title,
      workspace: workspace(p.root),
      state: p.state,
      since: p.state === 'up_next' ? (p.next?.since ?? null) : p.since,
      later: later(p.root),
      running: byTime(p.running),
      stopped: byTime(p.stopped),
      next: p.state === 'up_next' ? (p.next?.item ?? null) : null,
      subtasks: subtasksOf(p.root, tasks),
    }));
}
