// task.move as the daemon runs it: a person's move of an assigned task to another machine, kept as one task_move action on the task
// (its stages are taskmovewalk's). The task changes machine before the new session starts; refusals before it begins are the daemon's.
import type { LastAction, Node, TaskDetail } from '@handline/contract';
import type { FakeAccounts } from '#src/accounts.ts';
import type { FakeAdmin } from '#src/admin.ts';
import { badRequest, refused } from '#src/errors.ts';
import { MASTER_NODE } from '#src/lentnode.ts';
import { OWNER, identOf } from '#src/names.ts';
import type { ModuleHost } from '#src/modules.ts';
import { checkMoveTarget, commitWaiting, moveSource, pickable, unavailableReason, type MovePlan } from '#src/taskwaiting.ts';
import { newSession, view, type Session } from '#src/session.ts';
import { hiredFrom } from '#src/tempview.ts';
import { walkMove } from '#src/taskmovewalk.ts';
import type { FakeTaskMoves, MoveEdits } from '#src/taskmovestore.ts';
import type { FakeTasks } from '#src/tasks.ts';
import type { Row } from '#src/taskrow.ts';

export const ownerOf = (sessions: Map<string, Session>, agent: string): string => sessions.get(agent)?.fx.view?.owner ?? OWNER;
const holderOf = (t: Row): string => t.acting ?? t.to;

export const turnRunsOn = (s: Session | undefined): boolean => !!s?.open && (s.state === 'running' || s.state === 'waiting');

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

/** Refuses a target that does not permit the person, or takes no session now; repeated once it has copied. */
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

/** The checks again, then the task's machine and the daemon's note of it; the note, and whether a session starts there. */
function commit(call: MoveCall, id: number, plan: MovePlan): { said: string; starts: boolean } {
  if (plan.waiting) {
    commitWaiting(call, id, plan);
    return { said: '', starts: false };
  }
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
  const holder = seatFor(call, agent, person);
  if (holder !== agent) tasks.deviceMoves.refuseBusy(holder, id); // a takeover gives no second move
  keepChoice(tasks, id, call.p.to);
  const runAs = holder === agent && ownerOf(sessions, agent) !== person ? person : undefined;
  if (holder !== agent) handOver(call, { from: agent, to: holder });
  tasks.movedDevice(id, { device: to, runAs, note, ...(holder !== agent && { seat: { from: agent, to: holder } }) });
  const seat = sessions.get(holder)!;
  if (seat.open) seat.node = to; // live closes the source session: the agent's next one runs on the target
  call.agentChanged(seat);
  return { said: note, starts: seat.open };
}

/** The task the agent holds, as the daemon's Holding reads it: not one that ended or that another acts on. */
function holding({ tasks, sessions }: MoveCall, agent: string): Row | undefined {
  const id = sessions.get(agent)?.fx.task?.id;
  const row = id === undefined ? undefined : tasks.find(id);
  return row && row.state !== 'done' && row.state !== 'discarded' && holderOf(row) === agent ? row : undefined;
}

/** Puts the agent, and whatever task it holds as its turn ends, on `to`. */
export function placeHeld(
  call: MoveCall,
  { agent, to, hadTask }: { agent: string; to: string; hadTask: boolean },
): { said: string; starts: boolean } {
  const session = call.sessions.get(agent)!;
  const held = holding(call, agent);
  // The target may have gone while the turn ran. An agent whose turn ended its task is picked anew, so it needs a login there.
  checkMoveTarget(call, to, { agent, waiting: hadTask && !held });
  if (held?.run_as && held.run_as !== call.caller.key) throw new Error('Only the person this agent works for can pick its device.');
  if (held) {
    keepChoice(call.tasks, held.id, call.p.to);
    call.tasks.movedDevice(held.id, { device: to, runAs: held.run_as ?? undefined, note: '' });
  }
  session.node = to;
  call.agentChanged(session);
  return { said: '', starts: session.open };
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
  if (!moves.begin(t.id, from, { holder: holderOf(t) })) throw refused({ gate: 'state', reason: 'the task is moving already' });
  moves.end(t.id, { state: 'done', said: '' });
  keepChoice(call.tasks, t.id, to);
  call.tasks.touch(t.id);
  return { action: moves.last(t.id)! };
}

/** task.move: answers the action it began; the stages run behind, each telling the task's change. */
export function moveTask(call: MoveCall, stopTurn: (s: Session) => void, chat?: () => void): { action: LastAction } {
  const { tasks, sessions, p, caller } = call;
  mustBePerson(caller);
  const moves = tasks.deviceMoves;
  const from = String(p.from);
  if (!String(p.to).trim()) throw badRequest('from and to name the machines', 'to');
  if (p.now !== undefined && typeof p.now !== 'boolean') throw badRequest('now is true or false', 'now');
  const t = tasks.find(p.task);
  moves.refuseBusy(holderOf(t), t.id);
  const settled = settle(call, t, from);
  if (settled) {
    chat?.();
    return settled;
  }
  const plan = prepare(call, t, from);
  if (!moves.begin(t.id, plan.to, { cancellable: !plan.waiting, holder: plan.agent, by: caller.key }))
    throw refused({ gate: 'state', reason: 'the task is moving already' });
  const holder = () => sessions.get(plan.agent);
  // The holder's row carries the same action, so each change of it sends both.
  const changed = () => {
    tasks.touch(t.id);
    const s = holder();
    if (s) call.agentChanged(s);
  };
  const end = (state: 'done' | 'failed', said: string) => {
    moves.end(t.id, { state, said });
    changed();
  };
  const walk = {
    pace: moves,
    stage: (name: string) => {
      moves.stage(t.id, name);
      changed();
    },
    fail: (reason: string) => end('failed', reason),
    done: (said: string) => {
      chat?.();
      moves.stage(t.id, 'done');
      end('done', said);
    },
    turnRuns: () => turnRunsOn(holder()),
    stopTurn: () => stopTurn(holder()!),
    // A chat move is the agent's: when its turn changed the task it holds, the daemon plans it again. The task page's fails in commit.
    place: () => {
      // A waiting task's send is never planned again: the daemon fails it at commit.
      const replan = chat && !plan.waiting && holding(call, plan.agent)?.id !== t.id;
      return replan ? placeHeld(call, { agent: plan.agent, to: plan.to, hadTask: true }) : commit(call, t.id, plan);
    },
  };
  moves.walk(t.id, walkMove(walk, { now: p.now === true, waiting: plan.waiting }), changed);
  return { action: moves.last(t.id)! };
}

function mustBePerson({ kind }: MoveCall['caller']): void {
  if (kind !== 'person' && kind !== 'device') throw refused({ gate: 'role', reason: 'Only a person can move a task.' });
}

type ControlCall = Pick<MoveCall, 'p' | 'caller'> & { owner: boolean };
/** task.move_now and task.move_cancel. */
export function controlMove(tasks: FakeTasks, method: string, { p, caller, owner }: ControlCall): void {
  mustBePerson(caller);
  const { id } = tasks.find(p.task);
  const who = { key: caller.key, owner };
  if (method === 'task.move_now') tasks.deviceMoves.moveNow(id, who);
  else tasks.deviceMoves.cancel(id, who);
}
