// The fake daemon's devices.list rows with the load and version a real daemon fills in.

/** devices.list: the master's own machine first, and each machine's agents, load and version as the daemon fills them in. */
export function listed(devices: Record<string, unknown>[]): Record<string, unknown>[] {
  const load = (i: number, version: string, update_to: string | null) => ({
    online: true,
    agents: { working: [5, 2, 0, 1][i % 4], total: [12, 6, 3, 4][i % 4] },
    cpu_pct: [44, 92, 18, 35][i % 4],
    mem_pct: [58, 71, 35, 40][i % 4],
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
    ...load(0, '0.43.0', null),
  };
  return [
    master,
    ...devices.map((d, i) =>
      d.kind === 'mac' || d.kind === 'server'
        ? { ...d, ...load(i + 1, i % 2 ? '0.43.0' : '0.42.1', i % 2 ? null : '0.43.0'), ...(d.connected === false && { online: false }) }
        : { ...d },
    ),
  ];
}
