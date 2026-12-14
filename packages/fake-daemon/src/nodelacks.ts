// A seeded lent machine's node row, and its node.status lacks: one per agent whose workspace is on it, worded with the machine's name first, as placement says it.
import type { Device, Timestamp } from '@handline/contract';

/** The fake master's Handline version, on its own node.status row. */
export const MASTER_VERSION = '5d6e7f8';

type Lack = { agent: string; why: string };

/** What a seeded lent machine's node row says beyond the defaults. */
export type Lent = Partial<{
  online: boolean;
  last_seen: Timestamp;
  battery: boolean;
  /** Its memory in use in percent, null with no heartbeat. */
  mem_pct: number | null;
  /** Why an agent of a workspace on it cannot start there, beyond the machine's own reasons. */
  lacks: { agent: string; why: string }[];
  blockers: { kind: 'login' | 'cli' | 'version' | 'push'; text: string }[];
  /** Its Handline version, the master's (MASTER_VERSION) when left out. */
  version: string;
  /** The Mac app around it: its version and the newer one ready ('' for none). */
  app: { version: string; ready: string } | null;
  /** The Move offer marks it: it runs full while another machine has room. */
  move_offer: boolean;
  /** The last time the master put back the board it kept aside: when, the count of each kind, and the tasks they became. */
  put_back: { at: Timestamp; tasks: number; comments: number; dones: number; messages: number; task_ids: number[] } | null;
}>;

/** The machine's own reason first (offline, another build, Off), else the seed's for that agent. */
export function lacksOn({
  device,
  row,
  auto,
  agents,
}: {
  device: Pick<Device, 'name' | 'on' | 'connected'>;
  row: { online?: boolean; version?: string; lacks?: Lack[] };
  auto: boolean;
  agents: string[];
}): Lack[] {
  const version = row.version ?? MASTER_VERSION;
  const own = machineWhy({
    name: device.name,
    offline: row.online === false || device.connected === false,
    behind: version === MASTER_VERSION ? null : version,
    auto,
    on: device.on === true,
  });
  return agents.flatMap((agent) => {
    const why = own || row.lacks?.find((l) => l.agent === agent)?.why;
    return why ? [{ agent, why }] : [];
  });
}

function machineWhy({
  name,
  offline,
  behind,
  auto,
  on,
}: {
  name: string;
  offline: boolean;
  behind: string | null;
  auto: boolean;
  on: boolean;
}) {
  if (offline) return `${name} is offline`;
  if (behind !== null) {
    const runs = `${name} runs Handline ${behind}, not the master's ${MASTER_VERSION}`;
    return auto ? `${runs}: it is starting again on the master's build` : `${runs}: update to take work`;
  }
  return on ? '' : `${name} is set to Off`;
}
