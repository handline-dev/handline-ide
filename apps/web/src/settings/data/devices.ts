// Settings > Devices: one list of every device, the master's own Mac first. A Mac's or a server's row joins its paired device (devices.list)
// with its node (node.status: On or Off, online, what stops it).
import { useSetOne } from '#src/settings/data/setOne.ts';
import { read, write } from '#src/persist/kv.ts';
import type { Device, Node, SettingValue } from '@handline/client';
import { useAgents, usePending, useRead, useWrite, why } from '@handline/app-data';
import { useHello, useThisDevice } from '@handline/app-react';
import { useCluster } from '#src/connection/clusters.tsx';
import { useOnMaster } from '#src/connection/PlaceWord.tsx';
import { promoteHere } from '#src/connection/master.tsx';
import { toast } from '#src/ui/toast.tsx';
import { openSettings } from '#src/settings/open.ts';
import { ListTodo } from 'lucide-react';
import { createElement, useEffect, useState } from 'react';

export const STALE_DAYS = 30;
export const isStale = (d: Pick<Device, 'last_seen' | 'connected'>, now = Date.now()): boolean =>
  !d.connected && d.last_seen !== null && now - Date.parse(d.last_seen) > STALE_DAYS * 86_400_000;

/** Opens the master's own Mac in Devices, whatever its node id. */
export const MASTER = 'master';

/** One word per row: offline beats off beats on. A runner switched On that the master has not heard yet is starting. */
export type State = 'on' | 'off' | 'offline' | 'starting' | 'connected' | 'seen';

export type CpuLimit = 25 | 50 | 75 | null;

export type DeviceRow = {
  /** The paired device's id; the node id for the master's own Mac. */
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
  /** Its agents with a session there (keys), and how many work. */
  agents: { working: number; total: number; keys: string[] } | null;
  cpu: number | null;
  mem: number | null;
  cores: number | null;
  /** Its memory in bytes. */
  ramTotal: number | null;
  version: string | null;
  updateTo: string | null;
};

const loadOf = (d: Device | undefined): Load | null =>
  d
    ? {
        device: d.id,
        online: d.online ?? d.connected,
        agents: d.agents ? { working: d.agents.working, total: d.agents.total, keys: d.agents.keys ?? [] } : null,
        cpu: d.cpu_pct ?? null,
        mem: d.mem_pct ?? null,
        cores: d.cores ?? null,
        ramTotal: d.ram_total ?? null,
        version: d.version ?? null,
        updateTo: d.update_to ?? null,
      }
    : null;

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
  opts: { me: string | null; here: string | null; onMaster?: boolean; buildAuto?: boolean; now?: number };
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
      lacks: [],
      node: self,
      stale: false,
      behind: false,
      updating: false,
      appReady: '',
      load: loadOf(master),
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

/** The write on its way to a device, as `<what>:<its row's id>`, or to all of them ('battery', 'build'); null for none. */
function usePendingOf(rows: DeviceRow[]): string | null {
  const revoked = usePending('device.revoke').map((p) => `revoke:${p.device}`);
  const renamed = usePending('device.rename').map((p) => `rename:${p.device}`);
  const made = usePending('device.make_master').map((p) => `master:${p.device}`);
  const updated = usePending('device.update').map((p) => `update:${rows.find((r) => r.load?.device === p.device)?.id ?? p.device}`);
  const set = usePending('setting.set').flatMap((p) => {
    if (p.key === 'node_battery_switch') return 'battery';
    if (p.key === 'node_build_auto') return 'build';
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
  const settings = useRead('settings.get', {});
  const setSettings = useSetOne();
  const values = settings.data?.values;
  const rows = deviceRows({
    devices: list.data?.devices ?? [],
    nodes: nodes.data?.nodes ?? [],
    opts: { me, here, onMaster: useOnMaster(), buildAuto: values?.node_build_auto },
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
    /** Only a row with a device of its own: the master's is keyed by its node until it has one. */
    canRename: (row: DeviceRow) => row.node?.id !== row.id,
    rename: (row: DeviceRow, name: string) => said(() => rename.mutateAsync({ device: row.id, name })),
    revoke: (id: string) => said(() => revoke.mutateAsync({ device: id })),
    /** On, a lent Mac that goes on battery is set to Off, and back to Run when plugged in. */
    battery: values?.node_battery_switch ?? false,
    setBattery: (on: boolean) => said(() => setSettings.setAsync('node_battery_switch', on)),
    /** Auto: a lent Mac of the owner's on another build takes the master's by itself; Manual leaves it to the row's Update. */
    buildAuto: values?.node_build_auto ?? true,
    setBuildAuto: (on: boolean) => said(() => setSettings.setAsync('node_build_auto', on)),
    update: (row: DeviceRow) =>
      said(() => update.mutateAsync({ device: row.load?.device ?? row.id })).then(() => {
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
  return n ? { name: n.name, online: n.online, since: n.last_seen, push: n.blockers.find((b) => b.kind === 'push')?.text ?? null } : null;
}

type PutBack = { name: string; line: string; ids: number[]; key: string };

const KINDS = [
  ['tasks', 'task'],
  ['comments', 'comment'],
  ['dones', 'done'],
  ['messages', 'message'],
] as const;

/** "3 tasks and 37 comments": each kind put back, none left out but those at zero. */
function counted(r: Record<(typeof KINDS)[number][0], number>): string {
  const parts = KINDS.filter(([k]) => r[k] > 0).map(([k, one]) => `${r[k]} ${r[k] === 1 ? one : k}`);
  return parts.length > 1 ? `${parts.slice(0, -1).join(', ')} and ${parts.at(-1)}` : (parts[0] ?? '');
}

/** The newest board the master put back from a machine that had been master: one line of what went back, and the tasks it became. */
export function usePutBack(): PutBack | null {
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  const n = nodes.filter((x) => x.put_back).sort((x, y) => (y.put_back?.at ?? '').localeCompare(x.put_back?.at ?? ''))[0];
  const r = n?.put_back;
  const what = r ? counted(r) : '';
  if (!n || !r || !what) return null;
  return { name: n.name, line: `Put back ${what} from ${n.name}`, ids: r.task_ids, key: `${n.id}@${r.at}` };
}

// Each put-back is told once as a toast, the first time this app sees it.
const SEEN = 'put-back-seen';
/** Says a new put-back once, as a toast. */
export function usePutBackToast(): void {
  const p = usePutBack();
  useEffect(() => {
    if (!p || read(SEEN, '') === p.key) return;
    write(SEEN, p.key);
    toast(p.line, { action: { label: 'Show', icon: createElement(ListTodo), run: () => openSettings({ section: 'devices' }) } });
  }, [p]);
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

/** How far the cluster update under way is: the machines it has waited for at most, and how many of them it no longer waits for. undefined
 * with none under way. The Cluster page's Update all and the status bar's update read it, so both count alike. */
export function useClusterUpdateStep(): { done: number; total: number } | undefined {
  const q = useDevices();
  const started = q.clusterUpdate && !q.clusterUpdate.ended ? q.clusterUpdate.started : '';
  const waiting = q.rows.filter((r) => r.node?.updating).length;
  const [most, setMost] = useState({ started: '', total: 0 });
  const total = most.started === started ? Math.max(most.total, waiting) : waiting;
  if (started && (most.started !== started || most.total !== total)) setMost({ started, total });
  return started && total > 0 ? { done: total - waiting, total } : undefined;
}
