// Settings > Devices: one list of every device, the master's own Mac first. A Mac's or a server's row joins its paired device (devices.list)
// with its node (node.status: On or Off, online, what stops it).
import { useSetOne } from '#src/settings/data/setOne.ts';
import type { Device, Node, SettingValue } from '@handline/client';
import { useAgents, usePending, useRead, isSettled, useWrite, why } from '@handline/app-data';
import { passesByItself } from '@handline/app-core/devices';
import { useHello, useThisDevice } from '@handline/app-react';
import { useCluster, useJoined, useOwnJoined } from '#src/connection/clusters.tsx';
import { useOnMaster } from '#src/connection/PlaceWord.tsx';
import { promoteHere } from '#src/connection/master.tsx';

export const STALE_DAYS = 30;
export const isStale = (d: Pick<Device, 'last_seen' | 'connected'>, now = Date.now()): boolean =>
  !d.connected && d.last_seen !== null && now - Date.parse(d.last_seen) > STALE_DAYS * 86_400_000;

/** Opens the master's own Mac in Devices, whatever its node id. */
export const MASTER = 'master';

/** One word per row: offline beats off beats on. A runner switched On that the master has not heard yet is starting. */
export type State = 'on' | 'off' | 'offline' | 'starting' | 'connected' | 'seen';

/** A CPU limit in percent, one of the values settings.list allows; null for none. */
export type CpuLimit = number | null;

export type Control = NonNullable<Device['may']>[number];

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
  /** The controls the caller may use on it, as devices.list says. */
  may: readonly Control[];
  /** The caller may switch and set it: it is their own machine. */
  mine: boolean;
  /** The key of the person whose device it is; null for one paired before people had keys. */
  person: string | null;
  /** The caller may update it, as devices.list says. */
  mayUpdate: boolean;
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

/** A machine other than the master with no workspace on it: no agent starts there. */
export const isSpare = (r: DeviceRow): boolean => !r.master && r.node?.workspaces === 0;

/** Whether a write that names a device (its update, its name) can name this one: not a master whose device the caller does not see. */
export const isPaired = (r: DeviceRow): boolean => r.node?.id !== r.id;

/** Whether an Update of it, pressed here, has a version to install. */
export const hasUpdate = (r: DeviceRow): boolean => isPaired(r) && !!r.node?.update_to && r.node.update_to !== r.node.version;

/** A machine level with the main while the main has a newer version to take: what it takes once the main has, else null. */
export function afterMain(r: DeviceRow, rows: DeviceRow[]): { version: string; main: string } | null {
  const main = rows.find((m) => m.master)?.node;
  const next = main?.update_to || main?.app?.ready;
  const mainMoves = !!main?.version && !!next && next !== main.version;
  if (r.master || !r.online || !mainMoves || r.node?.version !== main.version) return null;
  return { version: next.split('+')[0] ?? next, main: main.name };
}

/** The rows Update all updates: online, with an update, the caller's to update, not updating already and not one that follows the main
 * by itself (After main). */
export function updatableRows(rows: DeviceRow[]): DeviceRow[] {
  const takesUpdate = (r: DeviceRow) => r.online && r.mayUpdate && hasUpdate(r);
  const underWay = (r: DeviceRow) => !!r.node?.updating || !!afterMain(r, rows);
  return rows.filter((r) => takesUpdate(r) && !underWay(r));
}

/** Another person's device: the daemon lets the caller rename it no more than any other control of theirs. */
export const othersDevice = (r: DeviceRow): boolean => !!r.person && !r.may.includes('rename');

/** The first thing a person must fix before agents start there. */
export const toFix = (r: DeviceRow) => r.blockers.find((b) => !passesByItself(b));

/** The caller may update a Mac on another build that does not take the master's by itself, or whose app has a newer version ready. */
export const canUpdate = (r: DeviceRow): boolean => r.may.includes('update') && ((r.behind && !r.updating) || !!r.appReady);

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
  opts: { me: string | null; here: string | null; onMaster?: boolean; now?: number; owner?: boolean };
}): DeviceRow[] {
  const self = nodes.find((n) => n.self);
  const rows: DeviceRow[] = [];
  if (self) {
    const master = devices.find((d) => d.master);
    const may = master?.may ?? [];
    rows.push({
      id: master?.id ?? self.id,
      name: self.name,
      kind: 'mac',
      runner: true,
      master: true,
      here: opts.onMaster ?? !devices.some((d) => d.id === opts.here),
      may,
      mine: may.includes('switch'),
      person: self.person,
      mayUpdate: may.includes('update'),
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
    const may = d.may ?? [];
    const behind = !!node?.online && !!node.version && !!self?.version && node.version !== self.version;
    rows.push({
      id: d.id,
      name: d.name,
      kind: d.kind ?? null,
      runner,
      master: false,
      here: !opts.onMaster && d.id === opts.here,
      may,
      mine: runner && may.includes('switch'),
      person: d.person ?? null,
      mayUpdate: may.includes('update'),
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
    throw isSettled(e) ? e : why(e); // an end that already holds keeps its shape, so a bulk press can count it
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
  const hello = useHello();
  const me = hello?.caller.key ?? null;
  const owner = hello?.role === 'owner';
  const revoke = useWrite('device.revoke');
  const update = useWrite('device.update');
  const makeMaster = useWrite('device.make_master');
  const rename = useWrite('device.rename');
  const cluster = useCluster();
  const setSettings = useSetOne();
  const rows = deviceRows({
    devices: list.data?.devices ?? [],
    nodes: nodes.data?.nodes ?? [],
    opts: { me, here, onMaster: useOnMaster(), owner },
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
    pushPlatforms: list.data?.push_platforms ?? [],
    setOn,
    /** The share of the machine's CPU new sessions may push it to; null for no limit. */
    setCpuLimit: (row: DeviceRow, pct: CpuLimit) => setNode(row, 'cpu_limit_pct', pct),
    /** How many machines are On: switching off the last one asks as All devices does. */
    onCount: rows.filter((r) => r.on).length,
    canRename: (row: DeviceRow) => row.may.includes('rename'),
    rename: (row: DeviceRow, name: string) => said(() => rename.mutateAsync({ device: row.id, name })),
    revoke: (id: string) => said(() => revoke.mutateAsync({ device: id })),
    update: (row: DeviceRow) => said(() => update.mutateAsync({ device: row.id })),
    updatable: updatableRows(rows),
    /** On the device itself (a joined cluster's engine on this Mac) it is node.promote there; anywhere else the master asks it to take
     * over (device.make_master). */
    makeMaster: (row: DeviceRow) =>
      said<unknown>(() => (row.here && cluster ? promoteHere(cluster) : makeMaster.mutateAsync({ device: row.id }))),
    pending,
  };
}

/** The device an agent stays on, by its name: online or not, and since when it was last heard. Null on a single Mac, where it says nothing. */
export function useAgentDevice(agent: string): { name: string; online: boolean; since: string | null; uncopied: string | null } | null {
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const at = useAgents().data?.agents.find((a) => a.key === agent)?.node;
  const n = nodes.length > 1 ? nodes.find((x) => x.id === at) : undefined;
  if (!n) return null;
  const copy = n.blockers.find((b) => b.kind === 'copy');
  return {
    name: n.name,
    online: n.online,
    since: n.last_seen,
    uncopied: copy ? [copy.text, copy.detail].filter(Boolean).join(' · ') : null,
  };
}

/** A person with one Mac and nobody else: one device row (a paired iPhone makes a second), no cluster joined, not the board of one, and starts not held.
 * The device, team and sign-in screens show only what that person needs until they add a device or a person. */
export function useAlone(): boolean {
  const { rows, loading } = useDevices();
  const joined = useJoined();
  const inOwn = useOwnJoined();
  const held = useStartsHeld();
  const single = rows.length === 1 && joined.length === 0;
  return !loading && single && !inOwn && !held;
}
