// task.move as the daemon runs it: a person's move of an assigned task to another machine, kept as one task_move action on the task
// (wait, draining, reading, done). The task changes machine only when the action ends well; refusals before it begins are the daemon's.
import type { LastAction, Node, TaskDetail } from '@handline/contract';
import type { FakeAccounts } from '#src/accounts.ts';
import { FakeActions } from '#src/actions.ts';
import type { FoundAction } from '#src/actioncancel.ts';
import type { FakeAdmin } from '#src/admin.ts';
import { badRequest, refused } from '#src/errors.ts';
import { MASTER_NODE } from '#src/lentnode.ts';
import { OWNER, identOf } from '#src/names.ts';
import type { ModuleHost } from '#src/modules.ts';
import { checkMoveTarget, commitWaiting, moveSource, pickable, unavailableReason, type MovePlan } from '#src/taskwaiting.ts';
import { newSession, view, type Session } from '#src/session.ts';
import { hiredFrom } from '#src/tempview.ts';
import type { FakeTasks } from '#src/tasks.ts';
import type { Row } from '#src/taskrow.ts';

export const ownerOf = (sessions: Map<string, Session>, agent: string): string => sessions.get(agent)?.fx.view?.owner ?? OWNER;
const holderOf = (t: Row): string => t.acting ?? t.to;

/** The moves of every task, by task number. */
export class FakeTaskMoves {
  /** How long each stage of a move is held. */
  stepMs = 500;
  /** A test or seed puts the reason the next move fails with while draining, as "it is still working". */
  failNext: string | null = null;
  /** What a running task's move finds uncommitted on an online source: whether any edits come along, and the files left behind.
   * A test or seed puts null for edits that could not be taken. */
  edits: MoveEdits | null = { carried: true, left: [] };
  private actions = new FakeActions();
  private tasks = new Map<number, number>(); // action id -> task
  private agents = new Set<number>(); // ids of agent_device_move actions
  private holders = new Map<number, string>();
  /** The device a person picked for each agent, the tasks a person chose a device for, and those set to Automatic. */
  picks = new Map<string, string>();
  chosen = new Set<number>();
  auto = new Set<number>();

  beginAgent(agent: string, to: string): LastAction {
    const row = this.actions.begin('agent_device_move', agent, 'wait');
    row.target = to;
    row.cancellable = false;
    this.agents.add(row.id);
    return { ...row };
  }

  endAgent(agent: string, outcome: { state: 'done' | 'failed'; said: string }): void {
    this.actions.end('agent_device_move', agent, outcome);
  }

  /** The newest move of the agent's device: its own, or that of the task it holds. */
  agentLast(agent: string, task?: number): LastAction | undefined {
    const own = this.actions.last(agent, 'agent_device_move');
    const held = task === undefined ? undefined : this.visible(task, agent);
    return held && (!own || held.id > own.id) ? held : own;
  }

  /** action.dismiss of an agent's move: 'none' for another kind's id. */
  dismissAgent(id: number): 'done' | 'running' | 'none' {
    return this.agents.has(id) ? this.actions.dismiss(id) : 'none';
  }

  last(task: number): LastAction | undefined {
    return this.actions.last(`t${task}`, 'task_move');
  }

  /** Begins the move's action; null when one runs for the task already. */
  begin(task: number, to: string, holder: string): LastAction | null {
    if (this.actions.running('task_move', `t${task}`)) return null;
    const row = this.actions.begin('task_move', `t${task}`, 'wait');
    row.target = to;
    row.cancellable = false;
    this.tasks.set(row.id, task);
    this.holders.set(row.id, holder);
    return { ...row };
  }

  visible(task: number, holder: string): LastAction | undefined {
    const action = this.last(task);
    return action && (action.state !== 'failed' || this.holders.get(action.id) === holder) ? action : undefined;
  }

  stage(task: number, stage: string): void {
    this.actions.stage('task_move', `t${task}`, stage);
  }

  /** What a pick does when the move of this task ends well: it runs before the action reads done, so no read sees a done move without it. */
  readonly whenDone = new Map<number, () => void>();

  end(task: number, outcome: { state: 'done' | 'failed'; said: string }): void {
    const follow = this.whenDone.get(task);
    this.whenDone.delete(task);
    if (outcome.state === 'done') follow?.();
    this.actions.end('task_move', `t${task}`, outcome);
  }

  /** action.cancel finds a move too, which it never cancels. */
  findAction(id: number): FoundAction | undefined {
    const task = this.tasks.get(id);
    const action = task === undefined ? undefined : this.last(task);
    return action?.id === id ? { action, cancel: () => undefined } : undefined;
  }

  /** action.dismiss of a move: the task it was on, 'running' while it runs, undefined for another kind's id. */
  dismiss(id: number): number | 'running' | undefined {
    const task = this.tasks.get(id);
    if (task === undefined) return undefined;
    return this.actions.dismiss(id) === 'running' ? 'running' : task;
  }
}

export type MoveEdits = { carried: boolean; left: string[] };

/** The daemon's words for what became of the source's uncommitted edits; null when they could not be taken. */
function editsNote(edits: MoveEdits | null, source: string): string {
  if (!edits) return `Uncommitted edits stay on ${source}.`;
  const { carried, left } = edits;
  if (!left.length) return carried ? `Uncommitted edits came along from ${source}.` : 'There were no uncommitted edits to carry.';
  const named = left.slice(0, 5).map((file) => JSON.stringify(file));
  const names = named.join(', ') + (left.length > 5 ? ` and ${left.length - 5} more` : '');
  return carried
    ? `Uncommitted edits came along from ${source} except ${names}, which stay there.`
    : `Uncommitted edits ${names} stay on ${source}.`;
}

/** A task's runs_on and last_action, on its list row, change notice and detail, as the daemon puts them on all three. */
export function moveFields(t: Row, sessions: Map<string, Session>, moves: FakeTaskMoves): Pick<TaskDetail, 'runs_on' | 'last_action'> {
  const holder = holderOf(t);
  const person = t.run_as ?? ownerOf(sessions, /^p\d+$|^human$/.test(holder) ? t.to : holder);
  const last = moves.visible(t.id, holder);
  return { runs_on: t.device ? { person, device: t.device } : null, ...(last && { last_action: last }) };
}

export type MoveCall = {
  tasks: FakeTasks;
  admin: Pick<FakeAdmin, 'moveSide' | 'lentNodes' | 'shares'>;
  sessions: Map<string, Session>;
  accounts: FakeAccounts;
  p: Record<string, unknown>;
  caller: { key: string; kind: string };
  /** The caller's own machine; throws when it runs no work. */
  callerNode: () => string;
  now: string;
  /** Whether agent is its workspace's land_by agent, which keeps one seat for everyone. */
  lands: (agent: string) => boolean;
  /** Why node can get no copy of agent's workspace, or null when it has one or one can be made. */
  uncopyable: (agent: string, node: string) => string | null;
  /** Tells that an agent's row changed. */
  agentChanged: (s: Session) => void;
};

/** A new helper of origin for person, idle. */
export function hireHelper({ sessions, agentChanged, now }: MoveCall, origin: string, person: string): string {
  let n = 1;
  while (sessions.has(`a${n}`)) n++;
  const key = `a${n}`;
  const { name, workspace } = identOf(origin);
  const { fx } = sessions.get(origin)!;
  const view = { hired_from: origin, name: `${name}-${n}`, workspace, owner: person };
  const seat = newSession({ ...fx, name: key, state: 'idle', wall: undefined, task: null, view }, now);
  sessions.set(key, seat);
  agentChanged(seat);
  return key;
}

/** The agent that holds the task once person takes it: agent itself for its owner or a land_by agent, else person's own seat of it,
 * made on first use (the daemon's team.SeatFor). */
function seatFor(call: MoveCall, agent: string, person: string): string {
  const { sessions, lands } = call;
  if (ownerOf(sessions, agent) === person || lands(agent)) return agent;
  const origin = hiredFrom(sessions, agent) || agent;
  if (ownerOf(sessions, origin) === person) return origin;
  const kept = [...sessions].find(([key]) => hiredFrom(sessions, key) === origin && ownerOf(sessions, key) === person);
  if (kept) return kept[0];
  return hireHelper(call, origin, person);
}

/** As the daemon's placement picks: of every machine, the main one and the caller's own included, that shares, lets the person in and
 * takes a session now, the least busy; '' when none does. */
export function sharedPick({ admin, caller, now }: MoveCall, can: (node: string) => boolean = () => true): string {
  const cpu = new Map((admin.lentNodes(now) as unknown as Node[]).map((n) => [n.id as string, n.cpu_hour_pct ?? 0]));
  const takes = (node: string) => {
    const side = admin.moveSide(node);
    const shared = !admin.shares.off(node) && admin.shares.allows(node, caller.key);
    const up = !!side && !side.down && !side.runs;
    return shared && up && can(node);
  };
  const nodes = [MASTER_NODE, ...cpu.keys()].filter(takes);
  return nodes.sort((a, b) => (cpu.get(a) ?? 0) - (cpu.get(b) ?? 0) || a.localeCompare(b))[0] ?? '';
}

/** Refuses a target that does not permit the person, or takes no session now; repeated after draining. */
export function checkTarget({ admin, caller }: MoveCall, to: string): void {
  const person = caller.key;
  const side = admin.moveSide(to);
  if (side && !admin.shares.allows(to, person)) throw refused({ gate: 'device', reason: 'That machine is not shared with you.' });
  if (!side) throw refused({ gate: 'device', reason: 'it is not a machine of this main computer' });
  if (side.down) throw refused({ gate: 'device', reason: side.down });
  if (side.runs) throw refused({ gate: 'device', reason: `${side.name} runs ${side.runs}` });
}

export function destination(call: MoveCall, to: string, can?: (node: string) => boolean): string {
  if (to === 'shared' || to === 'automatic') return sharedPick(call, can);
  if (to !== 'this') return to;
  try {
    return call.callerNode();
  } catch {
    throw refused({ gate: 'device', reason: 'This device cannot run work.' });
  }
}

/** The checks before the action begins, in the daemon's order; the machine to move to and what kind of move it is. */
function prepare(call: MoveCall, t: Row, from: string): MovePlan {
  const source = moveSource(call, t, from);
  const { waiting, waitingCurrent } = source;
  const to = destination(call, String(call.p.to), pickable(call, source));
  if (!to) throw refused({ gate: 'device', reason: 'No machine shared with you can take it now.' });
  if (to === from && (!waiting || waitingCurrent) && call.tasks.deviceMoves.chosen.has(t.id))
    throw refused({ gate: 'state', reason: 'The task is already on that machine.' });
  checkMoveTarget(call, to, source);
  return { ...source, to, from, fromSession: !t.device };
}

/** The end of a move: the checks again, then the task's machine and the daemon's note of it. */
function commit(call: MoveCall, id: number, plan: MovePlan) {
  if (plan.waiting) return commitWaiting(call, id, plan);
  const { from, to, agent, offline } = plan;
  const { tasks, admin, sessions } = call;
  const person = call.caller.key;
  const t = tasks.find(id);
  checkMoveTarget(call, to, { agent, waiting: false });
  if (t.state === 'done' || t.state === 'discarded') throw new Error('the task is not held by a working agent');
  if (holderOf(t) !== agent) throw new Error('the task holder changed while it was moving');
  if (sessions.get(agent)?.fx.task?.id !== id) throw new Error("the task is not the agent's current task");
  // A move from the session's machine holds though the session closed meanwhile: the daemon closes it itself before this.
  const still = plan.fromSession ? !t.device && sessions.get(agent)?.node === from : t.device === from;
  if (!still) throw new Error('the task moved already');
  const name = (node: string) => admin.moveSide(node)?.name ?? node;
  const note =
    `Moved from ${name(from)} to ${name(to)} to run on ${person}. ` +
    editsNote(offline ? null : tasks.deviceMoves.edits, name(from)) +
    (offline ? ` Its commits stay on ${name(from)}.` : '');
  tasks.deviceMoves.stage(id, 'done');
  tasks.deviceMoves.end(id, { state: 'done', said: note });
  keepChoice(tasks, id, call.p.to);
  const holder = seatFor(call, agent, person);
  const runAs = holder === agent && ownerOf(sessions, agent) !== person ? person : undefined;
  if (holder !== agent) handOver(call, { from: agent, to: holder });
  tasks.movedDevice(id, { device: to, runAs, note, ...(holder !== agent && { seat: { from: agent, to: holder } }) });
  const seat = sessions.get(holder)!;
  if (seat.open) seat.node = to; // live closes the source session: the agent's next one runs on the target
  call.agentChanged(seat);
}

/** The task leaves the old agent's desk for the seat's. */
function handOver({ sessions, agentChanged }: MoveCall, { from, to }: { from: string; to: string }): void {
  const [was, seat] = [sessions.get(from)!, sessions.get(to)!];
  seat.fx = { ...seat.fx, task: was.fx.task };
  was.fx = { ...was.fx, task: null };
  agentChanged(was);
  agentChanged(seat);
}

/** action.dismiss of a task's or an agent's move: false for another kind's id; a running one is refused. */
export function dismissMove(tasks: FakeTasks, id: number): boolean {
  const agents = tasks.deviceMoves.dismissAgent(id);
  if (agents === 'running') throw refused({ gate: 'state', reason: 'The action is still running: it can be hidden once it has ended.' });
  if (agents === 'done') return true;
  const moved = tasks.deviceMoves.dismiss(id);
  if (moved === 'running') throw refused({ gate: 'state', reason: 'The action is still running: it can be hidden once it has ended.' });
  if (moved === undefined) return false;
  tasks.touch(moved);
  return true;
}

/** What a move's hand over to a person's seat reads and tells. */
export function seatPorts(d: ModuleHost): Pick<MoveCall, 'lands' | 'uncopyable' | 'agentChanged'> {
  const lands = (agent: string): boolean => {
    const workspace = identOf(agent, hiredFrom(d.sessions, agent)).workspace;
    if (!d.spaces.list().some((w) => w.key === workspace)) return false;
    const { rules } = d.rules.rules({ workspace }) as { rules: { key: string; value: unknown }[] };
    return rules.some((r) => r.key === 'land_by' && r.value === agent);
  };
  const uncopyable = (agent: string, node: string): string | null => {
    const workspace = identOf(agent, hiredFrom(d.sessions, agent)).workspace;
    const ws = d.spaces.list().find((w) => w.key === workspace);
    if (!ws || node === d.spaces.machineOf(agent) || d.spaces.moves.copied.has(ws.name)) return null;
    const remote = ws.folders.every((f) => d.admin.worktrees.repos.some((r) => r.path === f.path));
    return remote ? null : `${ws.name} has no remote to copy`;
  };
  const agentChanged = (s: Session) =>
    d.emit('agents', 'agent.changed', { agent: s.fx.name, data: view(s, d.tasks) as unknown as Record<string, unknown> });
  return { lands, uncopyable, agentChanged };
}

/** The choice a move of a task leaves: the person's device, or Automatic. */
function keepChoice(tasks: FakeTasks, id: number, to: unknown): void {
  const { chosen, auto } = tasks.deviceMoves;
  chosen[to === 'automatic' ? 'delete' : 'add'](id);
  auto[to === 'automatic' ? 'add' : 'delete'](id);
}

/** A press that moves nothing: Automatic with the task's device online, or the device it is on. */
function settle(call: MoveCall, t: Row, from: string): { action: LastAction } | null {
  const to = String(call.p.to);
  const kept = call.tasks.deviceMoves.chosen.has(t.id);
  const online = unavailableReason(call, from, { agent: t.acting ?? t.to, waiting: false }) !== 'Offline';
  if (!(to === 'automatic' ? online : to === from && !kept)) return null;
  moveSource(call, t, from);
  const moves = call.tasks.deviceMoves;
  moves.begin(t.id, from, holderOf(t));
  moves.end(t.id, { state: 'done', said: '' });
  keepChoice(call.tasks, t.id, to);
  call.tasks.touch(t.id);
  return { action: moves.last(t.id)! };
}

/** task.move: answers the action it began; the stages run behind, each telling the task's change. */
export function moveTask(call: MoveCall): { action: LastAction } {
  const { tasks, p, caller } = call;
  if (caller.kind !== 'person' && caller.kind !== 'device') throw refused({ gate: 'role', reason: 'Only a person can move a task.' });
  const moves = tasks.deviceMoves;
  const from = String(p.from);
  if (!String(p.to).trim()) throw badRequest('from and to name the machines', 'to');
  const t = tasks.find(p.task);
  const settled = settle(call, t, from);
  if (settled) return settled;
  const plan = prepare(call, t, from);
  const action = moves.begin(t.id, plan.to, holderOf(t));
  if (!action) throw refused({ gate: 'state', reason: 'the task is moving already' });
  const step = (run: () => void) =>
    setTimeout(() => {
      try {
        run();
      } catch (e) {
        moves.end(t.id, { state: 'failed', said: (e as Error).message });
        tasks.touch(t.id);
      }
    }, moves.stepMs).unref();
  const stage = (name: string, next: () => void) => {
    moves.stage(t.id, name);
    tasks.touch(t.id);
    step(next);
  };
  tasks.touch(t.id);
  step(() =>
    stage('draining', () => {
      const failed = moves.failNext;
      moves.failNext = null;
      if (failed) throw new Error(failed);
      stage('reading', () => commit(call, t.id, plan));
    }),
  );
  return { action };
}
