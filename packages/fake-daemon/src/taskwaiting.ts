// Who may send a task where, as the daemon decides it. A waiting task is one its holder is not on (or a helper's that has not started):
// only the person it runs for sends it, to a helper on a machine that can run it. The fake keeps no commits.
import { refused } from '#src/errors.ts';
import { checkTarget, hireHelper, ownerOf, type MoveCall } from '#src/taskmove.ts';
import { hiredFrom } from '#src/tempview.ts';
import type { Row } from '#src/taskrow.ts';

export const PERSON_SEAT_SERIAL = 'This agent does one task at a time for you, so the task starts when the current one ends.';

const state = (reason: string) => refused({ gate: 'state', reason });

export interface MoveSource {
  agent: string;
  waiting: boolean;
  /** A helper's own task that it has not started: the send keeps the holder. */
  waitingCurrent: boolean;
  offline: boolean;
}

function checkWaiting({ tasks, sessions, lands }: MoveCall, t: Row, agent: string): void {
  if (t.state === 'draft') throw state('The task is a draft.');
  if (t.blockers.some((b) => tasks.find(b.task).state !== 'done')) throw state('The task waits on another task.');
  // A person's own seat of an agent has another owner than the agent; a helper has the same one.
  const origin = hiredFrom(sessions, agent);
  if (origin && ownerOf(sessions, origin) !== ownerOf(sessions, agent)) throw state(PERSON_SEAT_SERIAL);
  if (lands(agent)) throw state('Landing tasks run one at a time.');
}

/** Whether the caller may move the task off `from`, and as what. */
export function moveSource(call: MoveCall, t: Row, from: string): MoveSource {
  const { tasks, sessions, admin, caller } = call;
  const agent = t.acting ?? t.to;
  if (t.state === 'done' || t.state === 'discarded' || !tasks.isAgent(agent)) throw state('The task is not held by a working agent.');
  const session = sessions.get(agent);
  const own = (t.run_as ?? ownerOf(sessions, agent)) === caller.key;
  const current = session?.fx.task?.id === t.id;
  const idleHelper = !session?.hasTerminal && (!!hiredFrom(sessions, agent) || !from);
  const unstarted = current && own && idleHelper && t.state === 'queued';
  const waiting = !current || unstarted;
  if (waiting) {
    if (!own) throw refused({ gate: 'role', reason: 'Only the person this agent works for can send a task that is still waiting.' });
    checkWaiting(call, t, agent);
  }
  if ((tasks.deviceOn(t) ?? '') !== from || (!waiting && !from)) throw state('The task moved already.');
  const side = from ? admin.moveSide(from) : undefined;
  const offline = !!from && (!side || side.offline);
  if (!offline && !own) throw state('Take over is for a task whose device is offline.');
  return { agent, waiting, waitingCurrent: waiting && current, offline };
}

export type MovePlan = MoveSource & { to: string; from: string; fromSession: boolean };

/** An account of the caller's for the agent's tool is logged in there. */
export function loggedIn({ accounts, sessions, caller }: MoveCall, agent: string, node: string): boolean {
  const vendor = sessions.get(agent)?.settings.vendor ?? 'claude';
  return accounts
    .list()
    .accounts.some(
      (account) => (account.person?.key ?? caller.key) === caller.key && account.vendor === vendor && account.machines.includes(node),
    );
}

/** Which machines "shared" may pick: one that can get the workspace, and for a waiting task has a login. */
export const pickable =
  (call: MoveCall, { agent, waiting }: { agent: string; waiting: boolean }) =>
  (node: string): boolean =>
    !call.uncopyable(agent, node) && (!waiting || loggedIn(call, agent, node));

/** The few words a menu shows beside a machine that cannot run the task, or null. Only a waiting task needs a login there. */
export function unavailableReason(call: MoveCall, node: string, { agent, waiting }: { agent: string; waiting: boolean }): string | null {
  const side = call.admin.moveSide(node);
  if (!side || side.down) return 'Offline';
  if (side.runs) return 'Too old for new tasks';
  if (call.uncopyable(agent, node)) return 'No copy of the workspace';
  return waiting && !loggedIn(call, agent, node) ? 'Not logged in' : null;
}

/** The target checks of a move; a waiting task also needs a login there. */
export function checkMoveTarget(call: MoveCall, to: string, { agent, waiting }: { agent: string; waiting: boolean }): void {
  checkTarget(call, to);
  const why = call.uncopyable(agent, to);
  if (why) throw refused({ gate: 'device', reason: why });
  if (waiting && !loggedIn(call, agent, to)) throw refused({ gate: 'device', reason: 'Not logged in' });
}

/** The end of a waiting task's send: a new helper takes it there and the agent keeps its own task; an unstarted helper keeps it. */
export function commitWaiting(call: MoveCall, id: number, plan: MovePlan) {
  const { tasks, sessions, caller } = call;
  const { agent, to, from, waitingCurrent } = plan;
  const t = tasks.find(id);
  const now = moveSource(call, t, from);
  if (!now.waiting || now.agent !== agent || now.waitingCurrent !== waitingCurrent)
    throw new Error('the waiting task changed while it was moving');
  checkMoveTarget(call, to, now);
  tasks.deviceMoves.stage(id, 'done');
  tasks.deviceMoves.end(id, { state: 'done', said: '' });
  if (waitingCurrent) return tasks.movedDevice(id, { device: to, runAs: undefined, note: '' });
  const helper = hireHelper(call, hiredFrom(sessions, agent) || agent, caller.key);
  const seat = sessions.get(helper)!;
  seat.fx = { ...seat.fx, task: { id, title: t.title } };
  tasks.movedDevice(id, { device: to, runAs: undefined, note: '', state: 'doing', seat: { from: agent, to: helper } });
  call.agentChanged(seat);
  call.agentChanged(sessions.get(agent)!);
}
