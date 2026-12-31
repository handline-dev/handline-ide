// The whole update of the person's devices, from the rows Devices reads: the machines updating now and those done since it began. The Devices
// page's Update and the status bar show it the same way.
import { usePending } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { useCluster } from '#src/connection/clusters.tsx';
import { useEffect, useSyncExternalStore } from 'react';
import { hasUpdate, useDevices, type DeviceRow } from '#src/settings/data/devices.ts';
import { failedOn } from '#src/settings/DeviceResult.tsx';
import { ownerRunStep, useOwnerRun } from '#src/settings/data/ownerUpdate.ts';
import { useShellUpdateValue } from '#src/shell-values.ts';
import { ASKED, further, nodeStage, shellStage, type Stage } from '#src/settings/data/updateStep.ts';
import { useShellUpdate } from '#src/sidebar/UpdateButton.tsx';

/** One machine of the update: done, waiting (`wait`), or updating with its share (0-1) when known. */
export interface UpdateMachine {
  id: string;
  name: string;
  here: boolean;
  done: boolean;
  share: number | undefined;
  /** Which step it is at, while it updates or once it was seen to. */
  phase?: Stage['phase'];
  /** The one the press was made on, which goes first. */
  first?: boolean;
  kind?: DeviceRow['kind'];
  /** What it waits for: its turn after the first one, or being online again. */
  wait?: 'next' | 'offline';
}

/** The machines done of all and the whole's fill (0-1), each machine's share added up. */
export interface ClusterUpdateStep {
  done: number;
  total: number;
  fraction: number;
  machines: UpdateMachine[];
  /** The version they update to, kept from the first machine that said it. */
  version?: string;
  /** Of an update pressed here (ownerUpdate.ts). `moved`: the first machine runs another version than at the press; `moving`: a machine
   * updates now; `over`: every machine counted is there. */
  run?: { moved: boolean; moving: boolean; over: boolean };
}

/** What the page keeps of the update under way, across the Devices page and the status bar: the machines seen updating, the furthest
 * step of each and the version. Emptied once none updates and no run is pressed. */
interface Kept {
  seen: readonly string[];
  stages: Readonly<Record<string, Stage>>;
  version?: string;
}
const NONE: Kept = { seen: [], stages: {} };
/** By cluster ('' this Mac's): the status bar and Devices may read different ones, and one must not write over the other's. */
const kept = new Map<string, Kept>();
const subscribers = new Set<() => void>();
const subscribe = (f: () => void) => {
  subscribers.add(f);
  return () => subscribers.delete(f);
};
function useKept(cluster: string): Kept {
  return useSyncExternalStore(subscribe, () => kept.get(cluster) ?? NONE);
}
function keep(cluster: string, next: Kept) {
  if (JSON.stringify(next) === JSON.stringify(kept.get(cluster) ?? NONE)) return;
  kept.set(cluster, next);
  subscribers.forEach((f) => f());
}

/** The latest of the versions said. */
const latest = (...versions: (string | undefined)[]): string | undefined =>
  versions.filter((v): v is string => !!v).sort((a, b) => b.localeCompare(a, undefined, { numeric: true }))[0];

/** The furthest step this page showed of the machine. */
export function useKeptStage(id: string): Stage | undefined {
  const cluster = useCluster();
  return useKept(cluster).stages[id];
}

/** The update over `rows` (a machine done is one seen updating that has no update left): `updating` each row updating now with its step, `seen` the ones seen since it began. Undefined when none
 * updates. */
export function clusterUpdateStep(
  rows: DeviceRow[],
  updating: Map<string, Stage>,
  seenIds: readonly string[],
): ClusterUpdateStep | undefined {
  if (updating.size === 0) return undefined;
  const machines = rows.flatMap((r): UpdateMachine[] => {
    const now = updating.get(r.id);
    // One that left the update still behind (refused, or it gave up) did not get there: it is not counted.
    if (!now && (!seenIds.includes(r.id) || hasUpdate(r))) return [];
    return [{ id: r.id, name: r.name, here: r.here, kind: r.kind, done: !now, share: now ? now.share : 1, phase: now?.phase }];
  });
  const done = machines.filter((m) => m.done).length;
  const fraction = machines.reduce((sum, m) => sum + (m.share ?? 0), 0) / machines.length;
  return { done, total: machines.length, fraction, machines };
}

/** The update of the person's own devices under way, undefined while none updates and none was pressed for here (ownerUpdate.ts). A row
 * updates while its Update is on its way, node.status says so, or it is this Mac and its own app is at its update. */
export function useClusterUpdate(): ClusterUpdateStep | undefined {
  const { rows } = useDevices();
  const me = useHello()?.caller.key ?? null;
  const mine = rows.filter((r) => r.here || !r.person || r.person === me);
  const sent = usePending('device.update');
  const shellUpdate = useShellUpdate();
  // Once this Mac's app runs the new version, node.status's last word of it is old.
  const arrived = !!useShellUpdateValue()?.updated;
  const cluster = useCluster();
  const last = useKept(cluster);
  const run = useOwnerRun(rows);
  const updating = new Map<string, Stage>();
  let ownVersion: string | undefined;
  for (const r of mine) {
    const own = r.here ? shellStage(shellUpdate) : undefined;
    if (own) ownVersion = shellUpdate?.version;
    const node = r.here && arrived ? undefined : nodeStage(r.node?.updating);
    const now = own ?? node ?? (sent.some((p) => p.device === r.id) ? ASKED : undefined);
    if (now) updating.set(r.id, further(last.stages[r.id], now));
  }
  const said = mine.find((r) => updating.has(r.id) && hasUpdate(r))?.node?.update_to?.split('+')[0];
  const version = latest(ownVersion, said, last.version ?? run?.version);
  // A machine that failed starts over when it is tried again; one only unheard for a moment in a run keeps its step.
  const failed = new Set(mine.filter((r) => failedOn(r)?.kind === 'update').map((r) => r.id));
  const held = Object.entries(last.stages).filter(([id]) => run && !failed.has(id));
  const active = updating.size > 0 || !!run;
  const next: Kept = active
    ? {
        seen: [...last.seen, ...[...updating.keys()].filter((id) => !last.seen.includes(id))],
        stages: { ...Object.fromEntries(held), ...Object.fromEntries(updating) },
        version,
      }
    : NONE;
  useEffect(() => keep(cluster, next));
  const step = run ? ownerRunStep(run, rows, { updating, kept: next.stages }) : clusterUpdateStep(mine, updating, last.seen);
  return step && { ...step, version };
}
