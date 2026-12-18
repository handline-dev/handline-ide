// Settings > Devices: one list of every device, the master's own Mac first. A Mac's or a server's row joins its paired device (devices.list)
// with its node (node.status: On or Off, online, what stops it).
import { useSetOne } from '#src/settings/data/setOne.ts';
import { read, write } from '#src/persist/kv.ts';
import type { Device, Node, SettingValue } from '@handline/client';
import { useAgents, usePending, useRead, useWrite, why } from '@handline/app-data';
import { passesByItself } from '@handline/app-core/devices';
import { useHello, useThisDevice } from '@handline/app-react';
import { useCluster } from '#src/connection/clusters.tsx';
import { useOnMaster } from '#src/connection/PlaceWord.tsx';
import { promoteHere } from '#src/connection/master.tsx';
import { toast } from '#src/ui/toast.tsx';
import { useEffect } from 'react';

export const STALE_DAYS = 30;
export const isStale = (d: Pick<Device, 'last_seen' | 'connected'>, now = Date.now()): boolean =>
  !d.connected && d.last_seen !== null && now - Date.parse(d.last_seen) > STALE_DAYS * 86_400_000;

/** Opens the master's own Mac in Devices, whatever its node id. */
export const MASTER = 'master';

/** One word per row: offline beats off beats on. A runner switched On that the master has not heard yet is starting. */
export type State = 'on' | 'off' | 'offline' | 'starting' | 'connected' | 'seen';

export type CpuLimit = 25 | 50 | 75 | null;

export type DeviceRow = {
  /** The paired device's id; the master's node id while devices.list names no device for it (isPaired). */
  id: string;
  name: string;
  kind: NonNullable<Device['kind']> | null;
  /** A Mac or a server: it can run agents, so it has an On/Off switch. */
  runner: boolean;
  master: boolean;
  /** The device this app runs on. */
  here: boolean;
  /** Its person is the caller: only they switch it. */
  mine: boolean;
  /** Its switch; null for a device that runs nothing. */
  on: boolean | null;
  /** What stops it taking work (node.status blockers). */
  blockers: Node['blockers'];
  state: State;
  /** When it was last heard: offline since, or last seen. */
  since: string | null;
  /** Its machine: its load, agents and version; null for a device that runs nothing, or one not listed yet. */
  node: Node | null;
  /** The master hears from it now. */
  online: boolean;
  stale: boolean;
  /** A lent machine online on another Handline build than the master's: its Update has it take the master's. */
  behind: boolean;
  /** Behind and taking the master's build by itself: one of the owner's machines (another person's waits for its Update). */
  updating: boolean;
  /** The newer version its Mac app has downloaded, '' for none: its Update installs it (one of the owner's machines does by itself once no window is open there). */
  appReady: string;
};

/** Whether a write that names a device (its update, its name) can name this one: not a master whose device the caller does not see. */
export const isPaired = (r: DeviceRow): boolean => r.node?.id !== r.id;

/** Whether an Update of it, pressed here, has a version to install. */
export const hasUpdate = (r: DeviceRow): boolean => isPaired(r) && !!r.node?.update_to && r.node.update_to !== r.node.version;

/** The first thing a person must fix before agents start there. */
export const toFix = (r: DeviceRow) => r.blockers.find((b) => !passesByItself(b));

/** Its own person updates a Mac on another build that does not take the master's by itself, or whose app has a newer version ready. */
export const canUpdate = (r: DeviceRow): boolean => r.mine && ((r.behind && !r.updating) || !!r.appReady);

type Named = { name?: string };
export type UpdateSaid = { text: string; tone: 'info' | 'warning' };

/** What an Update press came to, one toast each: the devices updating, each refusal with its reason, or that none had an update. */
export function updateSaid({ updated = [], refused = [] }: { updated?: Named[]; refused?: (Named & { reason?: string })[] }): UpdateSaid[] {
  const said: UpdateSaid[] = [];
  if (updated.length) said.push({ text: `Updating ${updated.map((u) => u.name ?? 'a device').join(', ')}`, tone: 'info' });
  for (const r of refused)
    said.push({ text: `${r.name ?? 'A device'} was not updated: ${r.reason ?? 'no reason given'}`, tone: 'warning' });
  if (!said.length) said.push({ text: 'Nothing to update', tone: 'info' });
  return said;
}

const RUNNER_KINDS: ReadonlySet<string> = new Set(['mac', 'server']);

function stateOf(on: boolean, { online, heard }: { online: boolean; heard: boolean }): State {
  if (!online) return on && !heard ? 'starting' : 'offline';
  return on ? 'on' : 'off';
}

/** The rows, the master's own Mac first, then the device this app runs on, then connected, then the most recently seen. */
export function deviceRows({
  devices,
  nodes,
  opts,
}: {
  devices: Device[];
  nodes: Node[];
  /** onMaster: the app runs on the master's machine, whatever device it paired as. */
  opts: { me: string | null; here: string | null; onMaster?: boolean; now?: number };
}): DeviceRow[] {
  const self = nodes.find((n) => n.self);
  const rows: DeviceRow[] = [];
  if (self) {
    const master = devices.find((d) => d.master);
    rows.push({
      id: master?.id ?? self.id,
      name: self.name,
      kind: 'mac',
      runner: true,
      master: true,
      here: opts.onMaster ?? !devices.some((d) => d.id === opts.here),
      mine: self.person === opts.me,
      on: self.on,
      blockers: self.blockers,
      state: stateOf(self.on, { online: true, heard: true }),
      since: self.last_seen,
      node: self,
      online: true,
      stale: false,
      behind: false,
      updating: false,
      appReady: '',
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
    const switched = runner ? !!node?.on : null;
    const online = node ? node.online : d.connected;
    const behind = !!node?.online && !!node.version && !!self?.version && node.version !== self.version;
    rows.push({
      id: d.id,
      name: d.name,
      kind: d.kind ?? null,
      runner,
      master: false,
      here: !opts.onMaster && d.id === opts.here,
      mine: !!d.person && d.person === opts.me,
      on: switched,
      blockers: node?.blockers ?? [],
      state:
        switched !== null ? stateOf(switched, { online, heard: !!node?.last_seen || d.connected }) : d.connected ? 'connected' : 'seen',
      since: node?.last_seen ?? d.last_seen,
      node,
      online,
      stale: isStale(d, opts.now),
      behind,
      updating: behind && !!node?.person && node.person === self?.person,
      appReady: (node?.online && node.app?.ready) || '',
    });
  }
  return rows;
}

/** daemon.status: why no new work starts anywhere (the hold, or no machine On), null when it can. */
export function useStartsHeld() {
  return useRead('daemon.status', {}).data?.starts_held ?? null;
}

/** The hold on all devices: Off is daemon.pause, On daemon.resume (which also switches one machine On when none is). */
export function useHold() {
  const pause = useWrite('daemon.pause');
  const resume = useWrite('daemon.resume');
  return (hold: boolean) => (hold ? pause : resume).mutateAsync({});
}

/** Makes a call whose refusal rejects as a sentence. */
const said = async <T>(call: () => Promise<T>): Promise<void> => {
  try {
    await call();
  } catch (e) {
    throw why(e);
  }
};

/** The write on its way to a device, as `<what>:<its row's id>`; null for none. */
function usePendingOf(rows: DeviceRow[]): string | null {
  const revoked = usePending('device.revoke').map((p) => `revoke:${p.device}`);
  const renamed = usePending('device.rename').map((p) => `rename:${p.device}`);
  const made = usePending('device.make_master').map((p) => `master:${p.device}`);
  const updated = usePending('device.update').map((p) => `update:${p.device}`);
  const set = usePending('setting.set').flatMap((p) => {
    if (p.device === undefined || (p.key !== 'on' && p.key !== 'cpu_limit_pct')) return [];
    const row = rows.find((r) => (p.device ? r.node?.id === p.device : r.master));
    return row ? `${p.key}:${row.id}` : [];
  });
  return [...revoked, ...renamed, ...made, ...updated, ...set].at(-1) ?? null;
}

export function useDevices() {
  const list = useRead('devices.list', {});
  const nodes = useRead('node.status', {});
  const status = useRead('daemon.status', {});
  const here = useThisDevice() ?? null;
  const me = useHello()?.caller.key ?? null;
  const revoke = useWrite('device.revoke');
  const update = useWrite('device.update');
  const makeMaster = useWrite('device.make_master');
  const rename = useWrite('device.rename');
  const cluster = useCluster();
  const setSettings = useSetOne();
  const rows = deviceRows({
    devices: list.data?.devices ?? [],
    nodes: nodes.data?.nodes ?? [],
    opts: { me, here, onMaster: useOnMaster() },
  });
  const pending = usePendingOf(rows);
  /** A machine's own setting (on, cpu_limit_pct) on its node; null puts it back to its default. */
  const setNode = <K extends 'on' | 'cpu_limit_pct'>(row: DeviceRow, key: K, value: SettingValue<K> | null) =>
    said(() => {
      const node = row.node?.id ?? (row.master ? '' : null);
      if (node === null) return Promise.reject(new Error(`${row.name} has not joined yet`));
      return setSettings.setAsync(key, value, { device: node });
    });
  const setOn = (row: DeviceRow, { on }: { on: boolean }) => setNode(row, 'on', on);
  return {
    loading: list.isPending || nodes.isPending || status.isPending,
    error: list.isError,
    failure: list.error,
    retry: list.refetch,
    retrying: list.isFetching,
    rows,
    /** The cluster's newest version when newer than the master's build, else ''. */
    newest: nodes.data?.newest ?? '',
    /** The cluster update an Update started: under way until ended, or the last that gave up; null for none. */
    clusterUpdate: nodes.data?.update ?? null,
    pushPlatforms: list.data?.push_platforms ?? [],
    setOn,
    /** The share of the machine's CPU new sessions may push it to; null for no limit. */
    setCpuLimit: (row: DeviceRow, pct: CpuLimit) => setNode(row, 'cpu_limit_pct', pct),
    /** How many machines are On: switching off the last one asks as All devices does. */
    onCount: rows.filter((r) => r.on).length,
    canRename: isPaired,
    rename: (row: DeviceRow, name: string) => said(() => rename.mutateAsync({ device: row.id, name })),
    revoke: (id: string) => said(() => revoke.mutateAsync({ device: id })),
    update: (row: DeviceRow) =>
      said(() => update.mutateAsync({ device: row.id })).then(() => {
        const [told] = updateSaid({ updated: [{ name: row.name }] });
        if (told) toast(told.text, { tone: told.tone });
      }),
    /** On the device itself (a joined cluster's engine on this Mac) it is node.promote there; anywhere else the master asks it to take
     * over (device.make_master). */
    makeMaster: (row: DeviceRow) =>
      said<unknown>(() => (row.here && cluster ? promoteHere(cluster) : makeMaster.mutateAsync({ device: row.id }))),
    pending,
  };
}

/** The device an agent stays on, by its name: online or not, and since when it was last heard. Null on a single Mac, where it says nothing. */
export function useAgentDevice(agent: string): { name: string; online: boolean; since: string | null; push: string | null } | null {
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const at = useAgents().data?.agents.find((a) => a.key === agent)?.node;
  const n = nodes.length > 1 ? nodes.find((x) => x.id === at) : undefined;
  if (!n) return null;
  const push = n.blockers.find((b) => b.kind === 'push');
  return { name: n.name, online: n.online, since: n.last_seen, push: push ? [push.text, push.detail].filter(Boolean).join(': ') : null };
}

const FAILED_SEEN = 'update-failed-seen';

/** Each machine a cluster update gave up on, said once as a toast: the update's start is kept once told. */
export function useUpdateFailures(u: { started: string; ended: boolean; failed: { name: string; reason: string }[] } | null): void {
  useEffect(() => {
    if (!u?.ended || read(FAILED_SEEN, '') === u.started) return;
    write(FAILED_SEEN, u.started);
    for (const f of u.failed) toast(`${f.name} was not updated: ${f.reason}`, { tone: 'warning' });
  }, [u]);
}

/** One machine of the cluster update under way: how much of it is done (0-1), and whether it got there, is on its way, or cannot
 * take the version (stuck). */
export interface UpdateMachine {
  id: string;
  name: string;
  here: boolean;
  share: number;
  state: 'arrived' | 'moving' | 'stuck';
  /** The main computer, which the update takes first. */
  main: boolean;
  /** It waits for the main computer, which has not got there yet. */
  afterMain: boolean;
}

/** How far a cluster update is: the machines it got to, all it takes, the whole's fill (0-1), and each machine (none from a daemon that
 * does not say). */
export interface ClusterUpdateStep {
  done: number;
  total: number;
  fraction: number;
  machines: UpdateMachine[];
}

/** Each device the update takes, in the rows' order. One no longer waited for got there only with its whole share. */
export function updateMachines(rows: DeviceRow[], told: { node: string; pct: number }[]): UpdateMachine[] {
  const machines = rows.flatMap((r) => {
    const m = told.find((x) => x.node === r.node?.id);
    if (!m) return [];
    const state: UpdateMachine['state'] = r.node?.updating ? 'moving' : m.pct === 100 ? 'arrived' : 'stuck';
    return [{ id: m.node, name: r.name, here: r.here, share: m.pct / 100, state, main: r.master, afterMain: false }];
  });
  const main = machines.find((m) => m.main);
  const waiting = !!main && main.state !== 'arrived';
  return machines.map((m) => ({ ...m, afterMain: waiting && !m.main && m.state !== 'arrived' }));
}

/** The cluster update under way as the daemon counts it, undefined for none. The Cluster page's Update all and the status bar's update
 * read it. */
export function useClusterUpdateStep(): ClusterUpdateStep | undefined {
  const { clusterUpdate: u, rows } = useDevices();
  if (!u || u.ended) return undefined;
  return { done: u.done, total: u.total, fraction: u.pct / 100, machines: updateMachines(rows, u.machines ?? []) };
}
