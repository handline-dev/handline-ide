import type { Node, Timestamp } from '@handline/contract';

/** What a seeded lent machine's node row says beyond the defaults. */
export type Lent = Partial<{
  online: boolean;
  last_seen: Timestamp;
  load: { cores: number; cpu_pct: number; ram_total: number; ram_free: number; agents_rss: number };
  battery: boolean;
  /** Why an agent of a workspace on it cannot start there, beyond the machine's own reasons. */
  lacks: { agent: string; why: string }[];
  blockers: { kind: 'login' | 'cli' | 'version' | 'push'; text: string }[];
  /** Its Handline version, the master's (MASTER_VERSION) when left out. */
  version: string;
  /** The Mac app around it: its version and the newer one ready ('' for none). */
  app: { version: string; ready: string } | null;
  /** Memory in use now. */
  mem_pct: Node['mem_pct'];
}>;
