import type { Methods, Node } from '@handline/contract';
import type { FakeAccounts } from '#src/accounts.ts';
import { invalidParams } from '#src/errors.ts';
import { MASTER_NODE } from '#src/lentnode.ts';
import { OWNER } from '#src/names.ts';
import { sharedPick, type MoveCall } from '#src/taskmove.ts';

/** The same source and machine rules as task.move, presented for its menu. */
export function taskPlaces(call: MoveCall, accounts: FakeAccounts): Methods['task.places']['result'] {
  const { tasks, admin, sessions, caller, now } = call;
  if (!Number.isInteger(call.p.task) || Number(call.p.task) <= 0) throw invalidParams('task is a task number', 'task');
  const task = tasks.find(call.p.task);
  const agent = task.acting ?? task.to;
  const isAgent = tasks.isAgent(agent);
  const session = sessions.get(agent);
  const source = task.device;
  const side = source ? admin.moveSide(source) : undefined;
  const person = caller.key;
  const owner = task.run_as ?? session?.fx.view?.owner ?? OWNER;
  const held = task.state !== 'done' && task.state !== 'discarded' && isAgent && session?.fx.task?.id === task.id;
  const allowed = !!source && (!side || side.offline || owner === person);
  const canMove = held && allowed && tasks.deviceMoves.last(task.id)?.state !== 'running';
  const nodes = [MASTER_NODE, ...(admin.lentNodes(now) as unknown as Node[]).map((node) => node.id)];
  if (source && !nodes.includes(source)) nodes.push(source);
  const vendor = session?.settings.vendor ?? 'claude';
  const places = nodes
    .filter((node) => {
      if (node === source) return true;
      const machine = admin.moveSide(node);
      return !!machine && !machine.down && !machine.runs && admin.shares.allows(node, person);
    })
    .map((node) => ({
      node,
      unavailable_reason: null,
      shared: !admin.shares.off(node) && admin.shares.allows(node, person),
      logged_in:
        isAgent &&
        accounts
          .list()
          .accounts.some(
            (account) => (account.person?.key ?? OWNER) === person && account.vendor === vendor && account.machines.includes(node),
          ),
    }));
  return { can_move: canMove, wait_reason: null, shared: isAgent ? sharedPick(call) || null : null, places };
}
