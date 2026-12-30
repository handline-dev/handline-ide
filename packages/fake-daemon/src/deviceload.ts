// The load and agents of the fake daemon's node.status rows, its newest release, and the master's own device.
import type { Device } from '@handline/contract';
import { AGENTS } from '#src/fixtures.ts';

const GB = 2 ** 30;

const nums = (v: string) => (v.split('+')[0] ?? '').split('.').map(Number);
export const newer = (a: string, b: string) => {
  const [x, y] = [nums(a), nums(b)];
  for (let i = 0; i < Math.max(x.length, y.length); i++) if ((x[i] ?? 0) !== (y[i] ?? 0)) return (x[i] ?? 0) > (y[i] ?? 0);
  return false;
};

/** node.status newest: the highest version a lent row's app runs or has ready when newer than the master's, '' otherwise. */
export function newestOf(nodes: object[], master: string): string {
  const known = nodes.flatMap((n) => {
    const { app } = n as { app?: { version: string; ready: string } | null };
    return app ? [app.version, app.ready].filter((v) => /^\d+(\.\d+)+$/.test(v)) : [];
  });
  return known.reduce((top, v) => (newer(v, top || master) ? v : top), '');
}

/** The i-th machine's agents: a few of the fixtures, each machine its own. */
const agentsOn = (i: number) => {
  const keys = Array.from({ length: [4, 3, 1, 2][i % 4] ?? 1 }, (_, k) => AGENTS[(i + k) % AGENTS.length]?.name ?? '').filter(
    (n, k, all) => n && all.indexOf(n) === k,
  );
  return { working: Math.min(keys.length, [2, 1, 0, 1][i % 4]), total: keys.length, keys };
};

/** The load and agents of the i-th machine's node.status row: none of them while it is offline. */
export function loadOf(i: number, { online }: { online: boolean }) {
  if (!online) return { agents: null, cpu_pct: null, mem_pct: null, cores: null, ram_total: null };
  return {
    agents: agentsOn(i),
    cpu_pct: [44, 92, 18, 35][i % 4],
    mem_pct: [58, 71, 35, 40][i % 4],
    cores: [10, 12, 32, 8][i % 4],
    ram_total: ([32, 64, 128, 16][i % 4] ?? 0) * GB,
  };
}

/** The master's own machine's device, which no one paired. */
export const masterDevice = (at: string): Device => ({
  id: 'd-master',
  name: 'mac',
  role: 'owner',
  person: null,
  created: at,
  last_seen: null,
  connected: true,
  push: false,
  kind: 'mac',
  master: true,
});

/** The devices paired with the fake from the start: the desktop app and thirteen phones. */
export const pairedDevices = (): Device[] => [
  {
    id: 'd1',
    name: 'Handline desktop',
    role: 'owner' as const,
    created: '2026-10-01T09:00:00Z',
    last_seen: '2026-10-16T01:00:00Z',
    connected: true,
    push: false,
  },
  {
    id: 'd2',
    name: 'phone-3b54',
    role: 'owner' as const,
    created: '2026-10-05T09:00:00Z',
    last_seen: '2026-10-12T08:00:00Z',
    connected: false,
    push: true,
  },
  ...Array.from({ length: 12 }, (_, i) => ({
    id: `d${i + 3}`,
    name: `phone-${(0x3c10 + i * 37).toString(16)}`,
    role: 'owner' as const,
    created: '2026-08-01T09:00:00Z',
    last_seen: `2026-09-${String(1 + i).padStart(2, '0')}T08:00:00Z`,
    connected: false,
    push: i % 2 === 0,
  })),
];
