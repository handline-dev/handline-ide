// The node a task.new this_device caller gives work from.
import { refused } from '#src/errors.ts';
import { MASTER_NODE } from '#src/lentnode.ts';

/** The local socket's and an agent's is the master's; a device's is its own, and one that is no Mac or server of the team runs no work. */
export function callerNodeOf(caller: { kind: string; device?: string }, lentNode: (device: string) => string | undefined): string {
  if (caller.kind !== 'device' || caller.device === 'd-master') return MASTER_NODE;
  const node = caller.device === undefined ? undefined : lentNode(caller.device);
  if (node === undefined) throw refused({ gate: 'device', reason: 'this device runs no work: it is not a Mac or a server of the team' });
  return node;
}
