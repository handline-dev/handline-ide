import type { Methods, Node } from '@handline/contract';
import { Failure, invalidParams } from '#src/errors.ts';
import { MASTER_NODE } from '#src/lentnode.ts';
import { sharedPick, type MoveCall } from '#src/taskmove.ts';
import { PERSON_SEAT_SERIAL, loggedIn, moveSource, pickable, unavailableReason } from '#src/taskwaiting.ts';
import type { Row } from '#src/taskrow.ts';

/** Whether the caller may move the task now, and why it waits. */
function standing(call: MoveCall, task: Row) {
  // As the daemon: the cause is read before the move's rules, so a refused move still says what holds the task.
  const held = call.tasks.waitingOf(task);
  const waitCause = held?.cause;
  try {
    const { waiting, waitingCurrent } = moveSource(call, task, call.tasks.deviceOn(task) ?? '');
    const canMove = call.tasks.deviceMoves.last(task.id)?.state !== 'running';
    const status = call.sessions.get(task.acting ?? task.to)?.fx.view?.status;
    const deviceReason =
      waitingCurrent &&
      !call.tasks.deviceOn(task) &&
      status &&
      ['devices_busy', 'devices_standby', 'devices_closed'].includes(status.reason)
        ? status.text
        : null;
    const why = deviceReason ?? held?.text ?? task.hold_reason ?? 'Waiting for its agent or a helper';
    // A begun task has no wait_reason, and still says what holds it.
    return { canMove, waiting, waitReason: waiting ? why : null, waitCause };
  } catch (e) {
    if (!(e instanceof Failure) || e.code !== 'refused') throw e;
    return { canMove: false, waiting: false, waitReason: e.message === PERSON_SEAT_SERIAL ? PERSON_SEAT_SERIAL : null, waitCause };
  }
}

/** The master, every lent machine and current, those person may use and current itself. */
export function placeNodes({ admin, now, caller }: MoveCall, current: string | undefined): string[] {
  const nodes = [MASTER_NODE, ...(admin.lentNodes(now) as unknown as Node[]).map((node) => node.id)];
  if (current && !nodes.includes(current)) nodes.push(current);
  return nodes.filter((node) => node === current || admin.shares.allows(node, caller.key));
}

/** The same source and machine rules as task.move, presented for its menu. */
export function taskPlaces(call: MoveCall): Methods['task.places']['result'] {
  const { tasks, admin, caller } = call;
  if (!Number.isInteger(call.p.task) || Number(call.p.task) <= 0) throw invalidParams('task is a task number', 'task');
  const task = tasks.find(call.p.task);
  const agent = task.acting ?? task.to;
  const isAgent = tasks.isAgent(agent);
  const source = tasks.deviceOn(task);
  const person = caller.key;
  const { canMove, waiting, waitReason, waitCause } = standing(call, task);
  const places = placeNodes(call, source ?? undefined).map((node) => ({
    node,
    shared: !admin.shares.off(node) && admin.shares.allows(node, person),
    logged_in: isAgent && loggedIn(call, agent, node),
    unavailable_reason: unavailableReason(call, node, { agent, waiting }),
  }));
  const picked = isAgent ? sharedPick(call, pickable(call, { agent, waiting })) : '';
  const moves = tasks.deviceMoves;
  const started = !waiting && !!source;
  const chosen = !!source && (moves.chosen.has(task.id) || (isAgent && moves.picks.get(agent) === source && !moves.auto.has(task.id)));
  const automatic = started ? source : sharedPick(call, pickable(call, { agent, waiting }));
  return {
    can_move: canMove,
    wait_reason: waitReason,
    ...(waitCause && { wait_cause: waitCause }),
    shared: picked || null,
    chosen,
    automatic: automatic || null,
    edits_may_stay: started,
    places,
  };
}
