// A seeded lent machine's node.status row: what a seed says of it, and what stops agents on it.
import type { Node, Timestamp } from '@handline/contract';

/** The fake master's Handline version, on its own node.status row. */
export const MASTER_VERSION = '0.43.0';
/** The fake master's node id, on its own node.status row. */
export const MASTER_NODE = 'm-fake';

type Blocker = Node['blockers'][number];

/** What a seeded lent machine's node row says beyond the defaults. */
export type Lent = Partial<{
  online: boolean;
  last_seen: Timestamp;
  battery: boolean;
  /** Its memory in use in percent, null with no heartbeat. */
  mem_pct: number | null;
  blockers: (Pick<Blocker, 'kind' | 'text'> & Partial<Blocker>)[];
  /** Its Handline version, the master's (MASTER_VERSION) when left out. */
  version: string;
  /** The Mac app around it: its version and the newer one ready ('' for none). */
  app: { version: string; ready: string } | null;
  /** The Move offer marks it: it runs full while another machine has room. */
  move_offer: boolean;
}>;

/** What a machine on another Handline version runs, and what ends that; '' on the master's. auto: it takes the master's build by itself. */
export function otherVersion(version: string, { auto }: { auto: boolean }): string {
  if (version === MASTER_VERSION) return '';
  return `Handline ${version}, not the master's ${MASTER_VERSION}: ${auto ? "it is starting again on the master's build" : 'update to take work'}`;
}

/** node.status blockers of a lent machine: another build stops every agent whose workspace is on it, then what its seed says. */
export function blockersOf(row: Lent, { auto, agents }: { auto: boolean; agents: string[] }): Blocker[] {
  const seeded = (row.blockers ?? []).map((b) => ({ agents: [], all: false, ...b }));
  const runs = otherVersion(row.version ?? MASTER_VERSION, { auto });
  if (!runs) return seeded;
  return [{ kind: 'version', text: 'Other version', detail: `Runs ${runs}`, agents, all: true }, ...seeded];
}
