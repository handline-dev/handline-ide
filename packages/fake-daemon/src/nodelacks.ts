// A lent machine's node.status lacks: one per agent whose workspace is on it, worded with the machine's name first, as placement says it.
import type { Device } from '@handline/contract';

/** The fake master's Handline version, on its own node.status row. */
export const MASTER_VERSION = '5d6e7f8';

type Lack = { agent: string; why: string };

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
