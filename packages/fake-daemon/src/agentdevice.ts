// agent.places and agent.device.move as the daemon runs them: the device a person picked for an agent, which stays until they change it.
import type { LastAction, Methods } from '@handline/contract';
import { badRequest, refused } from '#src/errors.ts';
import { MASTER_NODE } from '#src/lentnode.ts';
import { ownerOf, sharedPick, moveTask, placeHeld, turnRunsOn, type MoveCall } from '#src/taskmove.ts';
import { walkMove, type Walk } from '#src/taskmovewalk.ts';
import type { Session } from '#src/session.ts';
import { checkMoveTarget, loggedIn, pickable, unavailableReason } from '#src/taskwaiting.ts';
import { placeNodes } from '#src/taskplaces.ts';
import type { Row } from '#src/taskrow.ts';

const agentOf = (call: MoveCall) => {
  const key = String(call.p.agent);
  const session = call.sessions.get(key);
  if (!session) throw refused({ gate: 'state', reason: `no agent ${key}` });
  const id = session.fx.task?.id;
  const task: Row | null = id === undefined ? null : call.tasks.find(id);
  return { key, session, task, person: ownerOf(call.sessions, key) };
};

type Agent = ReturnType<typeof agentOf>;

/** Where edits not committed are: an open session with a worktree. */
const openInFolder = (session: Agent['session']): boolean => session.open && !!session.fx.worktree;

function currentOf({ tasks }: MoveCall, { key, session, task }: Agent): string {
  const kept = task ? tasks.deviceOn(task) : undefined;
  const running = session.open ? session.node : undefined;
  const here = kept || running;
  return here || tasks.deviceMoves.picks.get(key) || session.node || MASTER_NODE;
}

const offline = (call: MoveCall, node: string): boolean => unavailableReason(call, node, { agent: '', waiting: false }) === 'Offline';

export function agentPlaces(call: MoveCall): Methods['agent.places']['result'] {
  const { tasks, admin, caller } = call;
  const agent = agentOf(call);
  const { key, session, task, person } = agent;
  const moves = tasks.deviceMoves;
  const current = currentOf(call, agent);
  const picked = moves.picks.get(key) ?? null;
  const started = session.open && !offline(call, current);
  const last = moves.agentLast(key, task?.id);
  return {
    current,
    picked,
    chosen: (picked === current && !(task && moves.auto.has(task.id))) || (!!task && moves.chosen.has(task.id)),
    automatic: started ? current : sharedPick(call) || MASTER_NODE,
    can_move: caller.key === person && last?.state !== 'running',
    edits_may_stay: task ? task.state !== 'queued' && !!session.fx.worktree : openInFolder(session),
    places: placeNodes(call, current).map((node) => ({
      node,
      shared: !admin.shares.off(node) && admin.shares.allows(node, person),
      logged_in: loggedIn(call, key, node),
      unavailable_reason: unavailableReason(call, node, { agent: key, waiting: !task }),
    })),
    ...(last && { last_action: last }),
  };
}

/** Where a pick takes the agent: Automatic leaves it where it is unless that device is offline, then takes one that can start it. */
function targetOf(call: MoveCall, to: string, { key, current }: { key: string; current: string }): string {
  if (to !== 'automatic') return to;
  if (!offline(call, current)) return current;
  const picked = sharedPick(call, pickable(call, { agent: key, waiting: true }));
  if (!picked) throw refused({ gate: 'device', reason: 'No device can take it now.' });
  return picked;
}

export function agentDeviceMove(call: MoveCall, stopTurn: (s: Session) => void): { accepted: boolean; action: LastAction } {
  const { p, caller, tasks } = call;
  const agent = agentOf(call);
  const { key, session, task, person } = agent;
  const moves = tasks.deviceMoves;
  mustBeTheirs(caller, person);
  if (p.now !== undefined && typeof p.now !== 'boolean') throw badRequest('now is true or false', 'now');
  const to = String(p.to);
  if (!to.trim()) throw badRequest('to names the machine or automatic', 'to');
  const current = currentOf(call, agent);
  if (String(p.from) !== current) throw refused({ gate: 'state', reason: 'The agent moved already.' });
  if (task) moves.refuseBusy(key, task.id);
  else moves.refuseCrossed(moves.taskMoving(key) !== undefined);
  const same = task ? moves.last(task.id)?.state === 'running' : moves.ownMoving(key);
  if (same) throw refused({ gate: 'state', reason: 'the task is moving already' });
  const keep = () => {
    if (to === 'automatic') moves.picks.delete(key);
    else moves.picks.set(key, to);
  };
  // Automatic off a lost device moves only work that is there; with none the next start is placed anew.
  const work = task ? task.state !== 'queued' : openInFolder(session);
  if (to === 'automatic' && offline(call, current) && !work) {
    keep();
    moves.chosen.delete(task?.id ?? 0);
    if (task) task.device = null;
    session.open = false;
    session.node = undefined;
    if (task) {
      moves.begin(task.id, current, { holder: key, by: person });
      moves.end(task.id, { state: 'done', said: '' });
      tasks.touch(task.id);
    } else {
      moves.beginAgent(key, current, person);
      moves.endAgent(key, { state: 'done', said: '' });
    }
    call.agentChanged(session);
    return { accepted: true, action: moves.agentLast(key, task?.id)! };
  }
  if (task) {
    // An agent holding a task moves that task: one task_move on it, and the pick follows when the move ends well.
    const sent = { task: task.id, from: current, to, request_id: p.request_id, now: p.now };
    const { action } = moveTask({ ...call, p: sent }, stopTurn, keep);
    return { accepted: true, action };
  }
  const target = targetOf(call, to, { key, current });
  // The daemon checks a pick as a start there: shared, up, a copy of the workspace, and a login.
  if (target !== current || to !== 'automatic') checkMoveTarget(call, target, { agent: key, waiting: true });
  moves.beginAgent(key, target, person);
  if (target === current) {
    keep();
    moves.endAgent(key, { state: 'done', said: '' });
    call.agentChanged(session);
    return { accepted: true, action: moves.agentLast(key)! };
  }
  const end = (state: 'done' | 'failed', said: string) => {
    moves.endAgent(key, { state, said });
    call.agentChanged(session);
  };
  const walk: Walk = {
    pace: moves,
    stage: (name) => {
      moves.stageAgent(key, name);
      call.agentChanged(session);
    },
    fail: (reason) => end('failed', reason),
    done: (said) => {
      moves.stageAgent(key, 'done');
      end('done', said);
    },
    turnRuns: () => turnRunsOn(session),
    stopTurn: () => stopTurn(session),
    place: () => {
      const placed = placeHeld(call, { agent: key, to: target, hadTask: false }); // a task it took during the turn moves with it
      keep();
      return placed;
    },
  };
  moves.walkAgent(key, walkMove(walk, { now: p.now === true, waiting: false }), () => call.agentChanged(session));
  return { accepted: true, action: moves.agentLast(key)! };
}

/** agent.device.move_now and agent.device.move_cancel: the agent's running move, whether its task's or its own. */
export function controlAgentMove(call: MoveCall, method: string, owner: boolean): void {
  const { key, task } = agentOf(call);
  const { caller } = call;
  if (caller.kind !== 'person' && caller.kind !== 'device') throw refused({ gate: 'role', reason: 'Only a person can move a task.' });
  const who = { key: caller.key, owner };
  const moves = call.tasks.deviceMoves;
  const held = task && moves.last(task.id)?.state === 'running' ? task.id : moves.taskMoving(key);
  if (method === 'agent.device.move_now') {
    if (held === undefined) moves.moveNowAgent(key, who);
    else moves.moveNow(held, who);
  } else if (held === undefined) moves.cancelAgent(key, who);
  else moves.cancel(held, who);
}

function mustBeTheirs({ kind, key }: MoveCall['caller'], person: string): void {
  if ((kind !== 'person' && kind !== 'device') || key !== person)
    throw refused({ gate: 'role', reason: 'Only the person this agent works for can pick its device.' });
}
