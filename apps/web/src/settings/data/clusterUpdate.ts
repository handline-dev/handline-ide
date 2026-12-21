// The whole update across the cluster, from the rows Devices reads: the machines updating now and those done since it began. The Devices
// page's Update all and the status bar show it the same way.
import { usePending } from '@handline/app-data';
import { useEffect, useSyncExternalStore } from 'react';
import { hasUpdate, useDevices, type DeviceRow } from '#src/settings/data/devices.ts';
import { ownerRunStep, useOwnerRun } from '#src/settings/data/ownerUpdate.ts';
import { ownShare, useShellUpdate } from '#src/sidebar/UpdateButton.tsx';

/** One machine of the update: done, waiting (`wait`), or updating with its share (0-1) when known. */
export interface UpdateMachine {
  id: string;
  name: string;
  here: boolean;
  done: boolean;
  share: number | undefined;
  /** The main computer. */
  main?: boolean;
  kind?: DeviceRow['kind'];
  /** What it waits for: the main computer's update, its agents' turns, or being online again. */
  wait?: 'main' | 'idle' | 'offline';
}

/** The machines done of all and the whole's fill (0-1), each machine's share added up. */
export interface ClusterUpdateStep {
  done: number;
  total: number;
  fraction: number;
  machines: UpdateMachine[];
  /** Of an update pressed here (ownerUpdate.ts). `moved`: the main computer runs another version than at the press; `moving`: a machine
   * updates now; `over`: every machine counted is there, or waits for its agents. */
  run?: { moved: boolean; moving: boolean; over: boolean };
}

/** The machines seen updating since the update began, kept across the page and the status bar; emptied once none updates. */
let seen: readonly string[] = [];
const subscribers = new Set<() => void>();
const subscribe = (f: () => void) => {
  subscribers.add(f);
  return () => subscribers.delete(f);
};
const getSeen = () => seen;
function remember(updating: string[]) {
  const next = updating.length === 0 ? [] : [...seen, ...updating.filter((id) => !seen.includes(id))];
  if (next.length === seen.length) return;
  seen = next;
  subscribers.forEach((f) => f());
}

/** The update over `rows` (a machine done is one seen updating that has no update left): `updating` each row updating now with its share, `seen` the ones seen since it began. Undefined when none
 * updates. */
export function clusterUpdateStep(
  rows: DeviceRow[],
  updating: Map<string, number | undefined>,
  seenIds: readonly string[],
): ClusterUpdateStep | undefined {
  if (updating.size === 0) return undefined;
  const machines = rows.flatMap((r): UpdateMachine[] => {
    const now = updating.has(r.id);
    // One that left the update still behind (refused, or it gave up) did not get there: it is not counted.
    if (!now && (!seenIds.includes(r.id) || hasUpdate(r))) return [];
    return [{ id: r.id, name: r.name, here: r.here, done: !now, share: now ? updating.get(r.id) : 1 }];
  });
  const done = machines.filter((m) => m.done).length;
  const fraction = machines.reduce((sum, m) => sum + (m.share ?? 0), 0) / machines.length;
  return { done, total: machines.length, fraction, machines };
}

/** The cluster's update under way, undefined while no machine updates and none was pressed for here (ownerUpdate.ts). A row updates while its Update is on its way, node.status says so,
 * or it is this Mac and its own app is at its update. */
export function useClusterUpdate(): ClusterUpdateStep | undefined {
  const { rows } = useDevices();
  const sent = usePending('device.update');
  const shellUpdate = useShellUpdate();
  const updating = new Map<string, number | undefined>();
  for (const r of rows) {
    const own = r.here && shellUpdate?.phase === 'preparing';
    if (own) updating.set(r.id, ownShare(shellUpdate));
    else if (r.node?.updating) updating.set(r.id, r.node.updating.fraction);
    else if (sent.some((p) => p.device === r.id)) updating.set(r.id, undefined);
  }
  const ids = [...updating.keys()];
  const key = ids.join(' ');
  useEffect(() => remember(key ? key.split(' ') : []), [key]);
  const seenIds = useSyncExternalStore(subscribe, getSeen);
  const run = useOwnerRun(rows);
  return run ? ownerRunStep(run, rows, updating) : clusterUpdateStep(rows, updating, seenIds);
}
