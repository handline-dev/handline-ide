// A seeded lent machine's node.status row: what a seed says of it, and what stops agents on it.
import type { Node, Timestamp } from '@handline/contract';

/** The fake master's Handline version, on its own node.status row. */
export const MASTER_VERSION = '0.43.0';
/** The fake master's node id, on its own node.status row. */
export const MASTER_NODE = 'm-fake';
/** The oldest Handline the fake master still gives work to: an older one is below the floor of its wire. */
export const FLOOR_VERSION = '0.42.0';

type Blocker = Node['blockers'][number];

/** What a seeded lent machine's node row says beyond the defaults. */
export type Lent = Partial<{
  online: boolean;
  last_seen: Timestamp;
  /** Its link to the main computer is the relay. */
  relayed: boolean;
  /** The mark on its network: cellular data or Low Data Mode. */
  metered: Node['metered'];
  battery: boolean;
  /** Its memory in use in percent, null with no heartbeat. */
  mem_pct: number | null;
  blockers: (Pick<Blocker, 'kind' | 'text'> & Partial<Blocker>)[];
  /** Its Handline version, the master's (MASTER_VERSION) when left out. */
  version: string;
  /** The Mac app around it: its version and the newer one ready ('' for none). */
  app: { version: string; ready: string } | null;
  /** The heavy runs of the main Mac's it took over the last week and their minutes, null for none. */
  lent_week: { runs: number; minutes: number } | null;
  /** Its agents, some of the fixtures when left out. */
  agents: Node['agents'];
}>;

const nums = (v: string) => (v.split('+')[0] ?? '').split('.').map(Number);
const older = (a: string, b: string) => {
  const [x, y] = [nums(a), nums(b)];
  for (let i = 0; i < Math.max(x.length, y.length); i++) if ((x[i] ?? 0) !== (y[i] ?? 0)) return (x[i] ?? 0) < (y[i] ?? 0);
  return false;
};

/** What a machine too old for the master runs, and what ends that; '' on any version the master still gives work to. */
export function otherVersion(version: string): string {
  if (!older(version, FLOOR_VERSION)) return '';
  return `Handline ${version}, too old for this main computer: update it to take work`;
}

/** node.status blockers of a lent machine: a build too old stops every agent whose workspace is on it, then what its seed says. */
export function blockersOf(row: Lent, agents: string[]): Blocker[] {
  const seeded = (row.blockers ?? []).map((b) => ({ agents: [], all: false, ...b }));
  const runs = otherVersion(row.version ?? MASTER_VERSION);
  if (!runs) return seeded;
  return [{ kind: 'version', text: 'Other version', detail: `Runs ${runs}`, agents, all: true }, ...seeded];
}
