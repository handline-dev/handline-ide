// agent.places and agent.device.move as the daemon runs them: the device a person picked for an agent, which stays until they change it.
import type { LastAction, Methods } from '@handline/contract';
import { badRequest, refused } from '#src/errors.ts';
import { MASTER_NODE } from '#src/lentnode.ts';
import { ownerOf, sharedPick, checkTarget, moveTask, type MoveCall } from '#src/taskmove.ts';
import { loggedIn, unavailableReason } from '#src/taskwaiting.ts';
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

/** Where a pick takes the agent: Automatic leaves it where it is unless that device is offline. */
function targetOf(call: MoveCall, to: string, current: string): string {
  if (to !== 'automatic') return to;
  return offline(call, current) ? sharedPick(call) || MASTER_NODE : current;
}

export function agentDeviceMove(call: MoveCall): { accepted: boolean; action: LastAction } {
  const { p, caller, tasks } = call;
  const agent = agentOf(call);
  const { key, session, task, person } = agent;
  const moves = tasks.deviceMoves;
  const human = caller.kind === 'person' || caller.kind === 'device';
  if (!human || caller.key !== person) throw refused({ gate: 'role', reason: 'Only the person this agent works for can pick its device.' });
  const to = String(p.to);
  if (!to.trim()) throw badRequest('to names the machine or automatic', 'to');
  const current = currentOf(call, agent);
  if (String(p.from) !== current) throw refused({ gate: 'state', reason: 'The agent moved already.' });
  if (moves.agentLast(key, task?.id)?.state === 'running') throw refused({ gate: 'state', reason: 'the task is moving already' });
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
      moves.begin(task.id, current, key);
      moves.end(task.id, { state: 'done', said: '' });
      tasks.touch(task.id);
    } else {
      moves.beginAgent(key, current);
      moves.endAgent(key, { state: 'done', said: '' });
    }
    call.agentChanged(session);
    return { accepted: true, action: moves.agentLast(key, task?.id)! };
  }
  if (task) {
    // An agent holding a task moves that task: one task_move on it, and the pick follows when the move ends well.
    const { action } = moveTask({ ...call, p: { task: task.id, from: current, to, request_id: p.request_id } });
    moves.whenDone.set(task.id, keep);
    const follow = () => {
      const last = moves.last(task.id);
      if (last?.id === action.id && last.state === 'done' && moves.whenDone.delete(task.id)) keep(); // it ended before the pick was kept
      if (last?.id === action.id && last.state === 'running') return void setTimeout(follow, moves.stepMs).unref();
      call.agentChanged(session);
    };
    follow();
    return { accepted: true, action };
  }
  const target = targetOf(call, to, current);
  if (target !== current) checkTarget(call, target);
  const action = moves.beginAgent(key, target);
  const finish = () => {
    keep();
    if (target !== current) session.node = target;
    moves.endAgent(key, { state: 'done', said: '' });
    call.agentChanged(session);
  };
  if (target === current) {
    finish();
    return { accepted: true, action: moves.agentLast(key)! };
  }
  setTimeout(() => {
    const failed = moves.failNext;
    moves.failNext = null;
    if (!failed) return finish();
    moves.endAgent(key, { state: 'failed', said: failed });
    call.agentChanged(session);
  }, moves.stepMs).unref();
  call.agentChanged(session);
  return { accepted: true, action };
}
