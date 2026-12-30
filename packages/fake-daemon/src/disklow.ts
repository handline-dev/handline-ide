// The machine's needs on the fake (a low disk, slowness): admin.machineNeeds says them, as the daemon does, and the health, the warning and the for-you
// item are read from it.
import type { MachineNeed } from '@handline/contract';
import type { Pending } from '#src/taskcomments.ts';
import { SELF_NODE } from '#src/usage.ts';

/** The warnings in requests.view that the machine's needs make. */
export const needWarnings = (needs: readonly MachineNeed[]): Pending[] =>
  needs.map((n) => ({
    task: null,
    title: n.text,
    kind: 'warning',
    source: 'machine',
    id: n.kind,
    agent: null,
    ask: null,
    warning: { kind: n.kind, machine: SELF_NODE, ...(n.slow ? { slow: n.slow } : {}) },
    items: [],
    unread: 0,
    first_unread: null,
    last_at: n.since,
  }));

/** DaemonStatus.health: a need holds after a pause and a machine's CPU limit, and before an account's wait. Its line leaves out the
 * free space, which moves. */
export function healthWith(health: object | null, needs: readonly MachineNeed[]): object | null {
  const need = needs[0];
  if (!need || (health && 'kind' in health && (health.kind === 'pause' || health.kind === 'machine'))) return health;
  return { level: 'held', text: need.text.replace(/, [^,]*$/, ''), since: need.since, kind: 'need', machine: SELF_NODE };
}

/** The for_you.opened data of a need's item. */
export const needItem = (n: MachineNeed) => ({
  item: { kind: 'machine', id: n.kind, task: null, agent: null, title: n.text, need: 'alert', since: n.since, machine: SELF_NODE },
});
