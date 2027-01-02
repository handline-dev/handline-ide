// Why a task waits: the daemon's words cut to the cause itself, as the line they stand on says the rest, and its typed cause in one line.
import type { AgentView, Task } from '@handline/client';

const LEAD = /^(could not be woken - |waiting: )+/i;
/** The agent that has no time for it, before why no helper takes it. */
const BUSY = /^(?:<@[^>]+>|\S+) is busy · (.)/;
const STARTS_BY_ITSELF = / It starts by itself when it calms down\.$/;
/** How long it has waited, which hold_reason carries at its end. */
const HELD_FOR = / \(for [^()]+\)$/;

export const waitCause = (text: string): string =>
  text
    .replace(HELD_FOR, '')
    .replace(LEAD, '')
    .replace(BUSY, (_, first: string) => first.toUpperCase())
    .replace(STARTS_BY_ITSELF, '')
    .replace(/\.$/, '');

type Cause = NonNullable<NonNullable<Task['waiting']>['cause']>;

/** What holds a task that a person can get past, and its words. */
export type HeldBy = { kind: 'busy' | 'offline' | 'limit'; says: string };

/** Null for a cause that is only told: the task ahead, the pace, one with no kind known here. */
export function heldBy(cause: Cause | undefined, names: { device: (node: string) => string; account: (name: string) => string }) {
  const by = (kind: HeldBy['kind'], says: string): HeldBy => ({ kind, says });
  switch (cause?.kind) {
    case 'cpu_limit':
      return by('busy', `${names.device(cause.device ?? '')} is busy`);
    case 'devices_busy':
      return by('busy', 'Every device is busy');
    case 'device_offline':
      return by('offline', `${names.device(cause.device ?? '')} is offline`);
    case 'usage_wall':
      return by('limit', `${names.account(cause.account ?? '')} is at its limit`); // copy-ok: the agreed words
    default:
      return null;
  }
}

export type StandbyHold = NonNullable<NonNullable<AgentView['status']>['standby']>;

/** Work that waits because a Mac is on Standby, in the words of its bar. `here`: this is the Mac in front of the person, where its
 *  mode is changed. */
export function standbyOf(hold: StandbyHold, o: { here: string | null; device: (node: string) => string }) {
  const here = hold.device === o.here;
  const other = hold.other ? o.device(hold.other) : 'every other device';
  return {
    here,
    subject: `${here ? 'This Mac' : o.device(hold.device)} is on Standby`,
    reason: hold.others === 'none' ? 'no other device to work' : `${other} is ${hold.others}`,
    /** What gets past it: a start by hand elsewhere, where another device could be given it, and the mode, changed only here. */
    start: !here || hold.others !== 'none',
    change: here,
  };
}

export type StandbyWait = ReturnType<typeof standbyOf>;
