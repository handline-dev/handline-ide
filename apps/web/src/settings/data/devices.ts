// Settings > Devices: one list of every device, the master's own Mac first. A Mac's or a server's row joins its paired device (devices.list)
// with its node (node.status: Run or Pause, online, what it lacks; no node is Off) and the agents that stay on it (agents.list node).
// The master's own Mac has no paired device: its Pause is the daemon's pause, and it is never Off.
import { useSetOne } from '#src/settings/data/setOne.ts';
import { read, write } from '#src/persist/kv.ts';
import { createStore } from '#src/persist/store.ts';
import type { Device, Node } from '@handline/client';
import { useAgents, useRead, useWrite } from '@handline/app-data';
import { useHello, useThisDevice } from '@handline/app-react';
import { useKeyed } from '#src/settings/data/keyed.ts';
import { useCluster } from '#src/connection/clusters.tsx';
import { promoteHere } from '#src/connection/master.tsx';

export const STALE_DAYS = 30;
export const isStale = (d: Pick<Device, 'last_seen' | 'connected'>, now = Date.now()): boolean =>
  !d.connected && d.last_seen !== null && now - Date.parse(d.last_seen) > STALE_DAYS * 86_400_000;

/** Opens the master's own Mac in Devices, whatever its node id. */
export const MASTER = 'master';

export type Mode = 'run' | 'pause' | 'off';
export const MODES: readonly Mode[] = ['run', 'pause', 'off'];
/** One word per row: offline beats off beats paused beats running. A runner set to Run that the master has not heard yet is starting. */
export type State = 'running' | 'paused' | 'off' | 'offline' | 'starting' | 'connected' | 'seen';

export type DeviceRow = {
  /** The paired device's id; the node id for the master's own Mac. */
  id: string;
  name: string;
  kind: NonNullable<Device['kind']> | null;
  /** A Mac or a server: it can run agents, so it has Run · Pause · Off. */
  runner: boolean;
  master: boolean;
  /** The device this app runs on. */
  here: boolean;
  /** Its person is the caller: only they set its Run · Pause · Off. */
  mine: boolean;
  mode: Mode | null;
  state: State;
  /** When it was last heard: offline since, or last seen. */
  since: string | null;
  agents: string[];
  lacks: { agent: string; why: string }[];
  node: Node | null;
  stale: boolean;
  /** A lent machine online on another Handline build than the master's: its Update has it take the master's. */
  behind: boolean;
  /** Behind and taking the master's build by itself: Auto, on one of the owner's machines (another person's waits for its Update). */
  updating: boolean;
  /** The newer version its Mac app has downloaded, '' for none: its Update installs it (on Auto, also once no window is open there). */
  appReady: string;
  /** Its load and version from devices.list; null when the daemon does not list it. */
  load: Load | null;
};

/** A machine's agents, CPU and memory, and its version with the one its Update installs (devices.list). */
export type Load = {
  /** The id device.update takes. */
  device: string;
  online: boolean;
  agents: { working: number; total: number } | null;
  cpu: number | null;
  mem: number | null;
  version: string | null;
  updateTo: string | null;
};

const loadOf = (d: Device | undefined): Load | null =>
  d
    ? {
        device: d.id,
        online: d.online ?? d.connected,
        agents: d.agents ?? null,
        cpu: d.cpu_pct ?? null,
        mem: d.mem_pct ?? null,
        version: d.version ?? null,
        updateTo: d.update_to ?? null,
      }
    : null;

/** Its own person updates a Mac on another build that does not take the master's by itself, or whose app has a newer version ready. */
export const canUpdate = (r: DeviceRow): boolean => r.mine && ((r.behind && !r.updating) || !!r.appReady);

const RUNNER_KINDS: ReadonlySet<string> = new Set(['mac', 'server']);

function stateOf(mode: Mode, { online, heard }: { online: boolean; heard: boolean }): State {
  if (!online) return mode !== 'off' && !heard ? 'starting' : 'offline';
  return mode === 'off' ? 'off' : mode === 'pause' ? 'paused' : 'running';
}

/** The rows, the master's own Mac first, then the device this app runs on, then connected, then the most recently seen. */
export function deviceRows({
  devices,
  nodes,
  agents,
  opts,
}: {
  devices: Device[];
  nodes: Node[];
  agents: { key: string; node?: string | null }[];
  opts: { me: string | null; here: string | null; paused: boolean; buildAuto?: boolean; now?: number };
}): DeviceRow[] {
  const on = (node: string) => agents.filter((a) => a.node === node).map((a) => a.key);
  const self = nodes.find((n) => n.self);
  const rows: DeviceRow[] = [];
  if (self) {
    const mode: Mode = opts.paused ? 'pause' : 'run';
    rows.push({
      id: self.id,
      name: self.name,
      kind: 'mac',
      runner: true,
      master: true,
      here: !devices.some((d) => d.id === opts.here),
      mine: self.person === opts.me,
      mode,
      state: stateOf(mode, { online: true, heard: true }),
      since: self.last_seen,
      agents: on(self.id),
      lacks: [],
      node: self,
      stale: false,
      behind: false,
      updating: false,
      appReady: '',
      load: loadOf(devices.find((d) => d.master)),
    });
  }
  // The master's own device is the node row above, and no row before node.status has it.
  const sorted = devices
    .filter((d) => !d.master)
    .sort(
      (a, b) =>
        Number(b.id === opts.here) - Number(a.id === opts.here) ||
        Number(b.connected) - Number(a.connected) ||
        Date.parse(b.last_seen ?? b.created) - Date.parse(a.last_seen ?? a.created),
    );
  for (const d of sorted) {
    const runner = RUNNER_KINDS.has(d.kind ?? '');
    const node = runner ? (nodes.find((n) => !n.self && n.device === d.id) ?? null) : null;
    // node.status lists every machine, On or Off; its feed is live, devices.list's is not (useOwnMac).
    const switched: Mode = node?.on ? 'run' : 'off';
    const mode: Mode | null = runner ? switched : null;
    const online = node ? node.online : d.connected;
    const behind = !!node?.online && !!node.version && !!self?.version && node.version !== self.version;
    rows.push({
      id: d.id,
      name: d.name,
      kind: d.kind ?? null,
      runner,
      master: false,
      here: d.id === opts.here,
      mine: !!d.person && d.person === opts.me,
      mode,
      state: mode ? stateOf(mode, { online, heard: !!node?.last_seen || d.connected }) : d.connected ? 'connected' : 'seen',
      since: node?.last_seen ?? d.last_seen,
      agents: node ? on(node.id) : [],
      lacks: node?.lacks ?? [],
      node,
      stale: isStale(d, opts.now),
      behind,
      updating: behind && opts.buildAuto !== false && !!node?.person && node.person === self?.person,
      appReady: (node?.online && node.app?.ready) || '',
      load: loadOf(d),
    });
  }
  return rows;
}

/** The master's own Mac is paused and resumed by the daemon's pause. */
function useMasterPause() {
  const pause = useWrite('daemon.pause');
  const resume = useWrite('daemon.resume');
  return (on: boolean) => (on ? pause : resume).mutateAsync({});
}

/** The Mac this app's daemon runs on, for the status bar: node.status and the pause only, not devices.list, whose live topic the daemon
 * serves only on a stream of its own. */
export function useOwnMac() {
  const nodes = useRead('node.status', {});
  const status = useRead('daemon.status', {});
  const me = useHello()?.caller.key ?? null;
  const pauseMaster = useMasterPause();
  const { pending, run } = useKeyed();
  const row = deviceRows({
    devices: [],
    nodes: nodes.data?.nodes ?? [],
    agents: [],
    opts: { me, here: null, paused: !!status.data?.paused },
  }).find((r) => r.master);
  const setMode = (mode: Mode) =>
    mode === 'off' ? Promise.reject(new Error('The master always runs.')) : run('mode', () => pauseMaster(mode === 'pause')).then(() => {});
  return { row: status.isPending ? undefined : row, setMode, pending };
}

export function useDevices() {
  const list = useRead('devices.list', {});
  const nodes = useRead('node.status', {});
  const agents = useAgents();
  const status = useRead('daemon.status', {});
  const here = useThisDevice() ?? null;
  const me = useHello()?.caller.key ?? null;
  const revoke = useWrite('device.revoke');
  const set = useWrite('device.set');
  const update = useWrite('device.update');
  const makeMaster = useWrite('device.make_master');
  const cluster = useCluster();
  const pauseMaster = useMasterPause();
  const settings = useRead('settings.get', {});
  const setSettings = useSetOne();
  const { pending, run } = useKeyed();
  const values = settings.data?.values;
  const rows = deviceRows({
    devices: list.data?.devices ?? [],
    nodes: nodes.data?.nodes ?? [],
    agents: agents.data?.agents ?? [],
    opts: {
      me,
      here,
      paused: !!status.data?.paused,
      buildAuto: values?.node_build_auto,
    },
  });
  /** The master's own Mac pauses and resumes the daemon; any other runner is device.set. */
  const setMode = (row: DeviceRow, mode: Mode) =>
    run(`mode:${row.id}`, () =>
      row.master && mode === 'off'
        ? Promise.reject(new Error('The master always runs.'))
        : row.master
          ? pauseMaster(mode === 'pause')
          : set.mutateAsync({ device: row.id, on: mode === 'run' }),
    ).then(() => {});
  return {
    loading: list.isPending || nodes.isPending || status.isPending,
    error: list.isError,
    rows,
    /** The cluster's newest version when newer than the master's build, else ''. */
    newest: nodes.data?.newest ?? '',
    pushPlatforms: list.data?.push_platforms ?? [],
    setMode,
    revoke: (id: string) => run(`revoke:${id}`, () => revoke.mutateAsync({ device: id })).then(() => {}),
    /** The master's cap on its agents' memory, in GB, 0 off; a lent machine without its own cap is held to it too. */
    memoryMax: values?.agents_memory_max_gb ?? 0,
    /** A lent machine's own cap; 0 puts it back on the master's. */
    setMemoryMax: (row: DeviceRow, gb: number) =>
      run(`memory:${row.id}`, () => set.mutateAsync({ device: row.id, memory_max_gb: gb || null })).then(() => {}),
    /** On, a lent Mac that goes on battery is set to Off, and back to Run when plugged in. */
    battery: values?.node_battery_switch ?? false,
    setBattery: (on: boolean) => run('battery', () => setSettings.setAsync('node_battery_switch', on)).then(() => {}),
    /** How long a device may be offline before its agents' work goes to another device, in seconds. */
    reclaimS: values?.node_reclaim_s ?? 1800,
    /** Auto: a lent Mac of the owner's on another build takes the master's by itself; Manual leaves it to the row's Update. */
    buildAuto: values?.node_build_auto ?? true,
    setBuildAuto: (on: boolean) => run('build', () => setSettings.setAsync('node_build_auto', on)).then(() => {}),
    update: (row: DeviceRow) => run(`update:${row.id}`, () => update.mutateAsync({ device: row.load?.device ?? row.id })).then(() => {}),
    /** On the device itself (a joined cluster's engine on this Mac) it is node.promote there; anywhere else the master asks it to take
     * over (device.make_master). */
    makeMaster: (row: DeviceRow) =>
      run<unknown>(`master:${row.id}`, () =>
        row.here && cluster ? promoteHere(cluster) : makeMaster.mutateAsync({ device: row.id }),
      ).then(() => {}),
    setReclaimS: (s: number) => run('reclaim', () => setSettings.setAsync('node_reclaim_s', s)).then(() => {}),
    pending,
  };
}

/** The device an agent stays on, by its name: online or not, and since when it was last heard. Null on a single Mac, where it says nothing. */
export function useAgentDevice(agent: string): { name: string; online: boolean; since: string | null } | null {
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const at = useAgents().data?.agents.find((a) => a.key === agent)?.node;
  const n = nodes.length > 1 ? nodes.find((x) => x.id === at) : undefined;
  return n ? { name: n.name, online: n.online, since: n.last_seen } : null;
}

/** A machine whose own board was set aside when a newer master outranked it, and the master now; null when none was. */
export function useSetAside(): { name: string; since: string; master: string; key: string } | null {
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const n = nodes.find((x) => x.set_aside);
  if (!n?.set_aside) return null;
  return { name: n.name, since: n.set_aside.since, master: nodes.find((x) => x.master)?.name ?? '', key: `${n.id}@${n.set_aside.since}` };
}

// The set-aside board is told once: the status row shows it until Settings > Devices has shown its note.
const SEEN = 'set-aside-seen';
const seen = createStore(read(SEEN, ''));
export function markSetAsideSeen(key: string): void {
  if (seen.get() === key) return;
  write(SEEN, key);
  seen.set(key);
}
/** The set-aside board, while the person has not seen its note. */
export function useSetAsideUnseen() {
  const a = useSetAside();
  const was = seen.useValue();
  return a && a.key !== was ? a : null;
}
