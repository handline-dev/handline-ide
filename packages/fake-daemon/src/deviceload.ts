// The fake daemon's devices.list rows with the load and version a real daemon fills in.
import { AGENTS } from '#src/fixtures.ts';

const GB = 2 ** 30;

/** The fake master's release, on its own devices.list row. */
export const MASTER_RELEASE = '0.43.0';

const nums = (v: string) => (v.split('+')[0] ?? '').split('.').map(Number);
const newer = (a: string, b: string) => {
  const [x, y] = [nums(a), nums(b)];
  for (let i = 0; i < Math.max(x.length, y.length); i++) if ((x[i] ?? 0) !== (y[i] ?? 0)) return (x[i] ?? 0) > (y[i] ?? 0);
  return false;
};

/** node.status newest: the highest version a lent row's app runs or has ready when newer than the master's release, '' otherwise. */
export function newestOf(nodes: Record<string, unknown>[]): string {
  const known = nodes.flatMap((n) => {
    const app = n.app as { version: string; ready: string } | null | undefined;
    return app ? [app.version, app.ready].filter((v) => /^\d+(\.\d+)+$/.test(v)) : [];
  });
  return known.reduce((top, v) => (newer(v, top || MASTER_RELEASE) ? v : top), '');
}

/** The i-th machine's agents: a few of the fixtures, each machine its own. */
const agentsOn = (i: number) => {
  const keys = Array.from({ length: [4, 3, 1, 2][i % 4] ?? 1 }, (_, k) => AGENTS[(i + k) % AGENTS.length]?.name ?? '').filter(
    (n, k, all) => n && all.indexOf(n) === k,
  );
  return { working: Math.min(keys.length, [2, 1, 0, 1][i % 4]), total: keys.length, keys };
};

/** What an offline machine's row says: no agents and nothing measured. */
const OFFLINE = { online: false, agents: null, cpu_pct: null, mem_pct: null, cores: null, ram_total: null };

/** devices.list: the master's own machine first, and each machine's agents, load and version as the daemon fills them in; the master's
 * Update installs newest. */
export function listed(devices: Record<string, unknown>[], newest = ''): Record<string, unknown>[] {
  const load = (i: number, version: string, update_to: string | null) => ({
    online: true,
    agents: agentsOn(i),
    cpu_pct: [44, 92, 18, 35][i % 4],
    mem_pct: [58, 71, 35, 40][i % 4],
    cores: [10, 12, 32, 8][i % 4],
    ram_total: ([32, 64, 128, 16][i % 4] ?? 0) * GB,
    version,
    update_to,
  });
  const master = {
    id: 'd-master',
    name: 'mac',
    role: 'owner',
    person: null,
    created: new Date().toISOString(),
    last_seen: null,
    connected: true,
    kind: 'mac',
    master: true,
    ...load(0, MASTER_RELEASE, newest || null),
  };
  return [
    master,
    ...devices.map((d, i) =>
      d.kind === 'mac' || d.kind === 'server'
        ? { ...d, ...load(i + 1, i % 2 ? '0.43.0' : '0.42.1', i % 2 ? null : '0.43.0'), ...(d.connected === false && OFFLINE) }
        : { ...d },
    ),
  ];
}

/** devices.update_all's answer: update each lent machine (never the fake master), a refusal kept with its name and reason. */
export function updateEach(devices: { id: string; name: string }[], update: (id: string) => unknown) {
  const updated: unknown[] = [];
  const refused: unknown[] = [];
  for (const d of devices) {
    try {
      update(d.id);
      updated.push({ device: d.id, name: d.name, master: false });
    } catch (e) {
      refused.push({ device: d.id, name: d.name, reason: e instanceof Error ? e.message : String(e) });
    }
  }
  return { updated, refused };
}
