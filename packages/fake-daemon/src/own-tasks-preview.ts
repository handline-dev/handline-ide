import type { Methods } from '@handline/contract';
import type { FakeAdmin } from '#src/admin.ts';
import { Failure, invalidParams, refused } from '#src/errors.ts';
import { MASTER_NODE } from '#src/lentnode.ts';
import { loadOf } from '#src/deviceload.ts';
import { ownerOf, seatPorts, type MoveCall } from '#src/taskmove.ts';
import { placeNodes } from '#src/taskplaces.ts';
import { unavailableReason } from '#src/taskwaiting.ts';
import { callerNodeOf } from '#src/callernode.ts';
import type { Call } from '#src/modules.ts';

export function ownTasksPreviewCall({ d, c, method, p }: Call): { value: unknown } | null {
  if (method !== 'node.own_tasks_preview') return null;
  const callerNode = () => callerNodeOf(c.caller, (id) => d.admin.lent.get(id)?.node);
  const { admin, sessions, tasks, accounts } = d;
  const call = { tasks, admin, sessions, accounts, p, caller: c.caller, callerNode, now: d.iso(), ...seatPorts(d) };
  return { value: ownTasksPreview(call, c.role) };
}

export function ownTasksPreview(call: MoveCall & { admin: FakeAdmin }, role: string): Methods['node.own_tasks_preview']['result'] {
  const { node, value } = call.p;
  if (typeof node !== 'string' || !node) throw invalidParams("node is a machine's node id", 'node');
  if (value !== 'standby' && value !== 'together' && value !== 'solo') throw invalidParams('value is standby, together or solo', 'value');
  const person = call.admin.personOfNode(node);
  if (role !== 'owner' && (!person || call.caller.key !== person))
    throw refused({ gate: 'person', reason: 'only the person whose machine it is, or the owner, takes sessions back from it' });
  if (!person) throw new Failure('not_found', 'no person owns that machine');
  const deviceOf = (machine: string) =>
    machine === MASTER_NODE ? 'd-master' : [...call.admin.lent].find(([, n]) => n.node === machine)?.[0];
  const choice = (machine: string) => {
    if (machine === node) return value;
    const old = call.admin.limits.ownOf(deviceOf(machine) ?? '');
    return value === 'solo' && call.admin.personOfNode(machine) === person && old === 'solo' ? 'together' : old;
  };
  const all = placeNodes({ ...call, caller: { ...call.caller, key: person } }, undefined);
  const solo = all.find((machine) => call.admin.personOfNode(machine) === person && choice(machine) === 'solo');
  const list = solo
    ? [solo]
    : all.filter(
        (machine) =>
          call.admin.shares.allows(machine, person) &&
          (!call.admin.shares.off(machine) || (call.admin.personOfNode(machine) === person && choice(machine) !== 'standby')),
      );
  const moves: Methods['node.own_tasks_preview']['result']['moves'] = [];
  const busy = (machine: string) => {
    const row = machine === MASTER_NODE ? loadOf(0, { online: true }) : call.admin.lentNodes(call.now).find((item) => item.id === machine);
    const cpu = row?.cpu_pct;
    const agents = row?.agents as { working?: number } | null | undefined;
    return typeof cpu === 'number' && !!agents?.working && cpu >= call.admin.limits.cpuOf(deviceOf(machine) ?? '');
  };
  for (const [agent, session] of call.sessions) {
    if (!session.open || ownerOf(call.sessions, agent) !== person || call.tasks.deviceMoves.picks.has(agent)) continue;
    const current = session.node ?? MASTER_NODE;
    const available = list.filter((machine) => !unavailableReason(call, machine, { agent, waiting: true }) && !busy(machine));
    const shared = available.find((machine) => !call.admin.shares.off(machine));
    const to = shared ?? (available.includes(MASTER_NODE) ? MASTER_NODE : available[0]) ?? null;
    if (to === null && list.includes(current)) continue;
    if (to !== current) moves.push({ agent, to });
  }
  return { moves };
}
