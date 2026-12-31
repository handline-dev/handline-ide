import type { Methods, Node } from '@handline/contract';
import { Failure, invalidParams } from '#src/errors.ts';
import { MASTER_NODE } from '#src/lentnode.ts';
import { sharedPick, type MoveCall } from '#src/taskmove.ts';
import { PERSON_SEAT_SERIAL, loggedIn, moveSource, pickable, unavailableReason } from '#src/taskwaiting.ts';
import type { Row } from '#src/taskrow.ts';

/** Whether the caller may move the task now, and why it waits. */
function standing(call: MoveCall, task: Row): { canMove: boolean; waiting: boolean; waitReason: string | null } {
  try {
    const { waiting } = moveSource(call, task, call.tasks.deviceOn(task) ?? '');
    const canMove = call.tasks.deviceMoves.last(task.id)?.state !== 'running';
    return { canMove, waiting, waitReason: waiting ? (task.hold_reason ?? 'Waiting for its agent or a helper') : null };
  } catch (e) {
    if (!(e instanceof Failure) || e.code !== 'refused') throw e;
    return { canMove: false, waiting: false, waitReason: e.message === PERSON_SEAT_SERIAL ? PERSON_SEAT_SERIAL : null };
  }
}

/** The same source and machine rules as task.move, presented for its menu. */
export function taskPlaces(call: MoveCall): Methods['task.places']['result'] {
  const { tasks, admin, caller, now } = call;
  if (!Number.isInteger(call.p.task) || Number(call.p.task) <= 0) throw invalidParams('task is a task number', 'task');
  const task = tasks.find(call.p.task);
  const agent = task.acting ?? task.to;
  const isAgent = tasks.isAgent(agent);
  const source = tasks.deviceOn(task);
  const person = caller.key;
  const { canMove, waiting, waitReason } = standing(call, task);
  const nodes = [MASTER_NODE, ...(admin.lentNodes(now) as unknown as Node[]).map((node) => node.id)];
  if (source && !nodes.includes(source)) nodes.push(source);
  const places = nodes
    .filter((node) => node === source || admin.shares.allows(node, person))
    .map((node) => ({
      node,
      shared: !admin.shares.off(node) && admin.shares.allows(node, person),
      logged_in: isAgent && loggedIn(call, agent, node),
      unavailable_reason: unavailableReason(call, node, { agent, waiting }),
    }));
  const picked = isAgent ? sharedPick(call, pickable(call, { agent, waiting })) : '';
  return { can_move: canMove, wait_reason: waitReason, shared: picked || null, places };
}
