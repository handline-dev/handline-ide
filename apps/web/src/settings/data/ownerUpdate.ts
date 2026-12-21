// The update offered to an owner away from the main computer: one press updates the main computer, and the owner's other machines follow
// by themselves once no agent turn runs there. The run is kept from the press until nothing moves any more.
import { usePending } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { useEffect, useSyncExternalStore } from 'react';
import { useLost } from '#src/connection/lost.ts';
import type { ClusterUpdateStep, UpdateMachine } from '#src/settings/data/clusterUpdate.ts';
import { hasUpdate, type DeviceRow, useDevices } from '#src/settings/data/devices.ts';
import { toast } from '#src/ui/toast.tsx';

/** An update pressed here: the machines it was pressed for, the main computer first, and the version that one ran then. */
export interface OwnerRun {
  main: string;
  from: string;
  ids: readonly string[];
  /** Those online at the press: the total, which stays as it was. */
  counted: readonly string[];
  /** The furthest share each was seen at: checking and restarting say none, and the percent never goes back. */
  reached: Readonly<Record<string, number>>;
}

/** How long nothing may move before a run ends: a machine takes the main computer's version at its next heartbeat after the restart. */
const QUIET_MS = 60_000;

let run: OwnerRun | null = null;
const subscribers = new Set<() => void>();
const subscribe = (f: () => void) => {
  subscribers.add(f);
  return () => subscribers.delete(f);
};
function setRun(next: OwnerRun | null) {
  run = next;
  subscribers.forEach((f) => f());
}
/** The run pressed here on the cluster whose machines are `rows`; null while the page shows another. */
export function useOwnerRun(rows: DeviceRow[]): OwnerRun | null {
  const now = useSyncExternalStore(subscribe, () => run);
  return now && rows.some((r) => r.id === now.main) ? now : null;
}

export interface OwnerOffer {
  version: string;
  main: DeviceRow;
  /** The main computer, this machine, then the person's others, the offline ones last. */
  machines: DeviceRow[];
}

/** What a press here would update; null when it is not the owner's to press from here, or the main computer has no version to take. */
export function ownerOffer(rows: DeviceRow[], who: { me: string | null; owner: boolean }): OwnerOffer | null {
  const main = rows.find((r) => r.master);
  if (!main || !who.owner || main.here) return null;
  if (!main.mayUpdate || !hasUpdate(main) || main.node?.updating) return null;
  const rank = (r: DeviceRow) => (!r.online ? 2 : r.here ? 0 : 1);
  // A server may be on another platform, which takes no build of the main computer's.
  const theirs = (r: DeviceRow) => r.kind === 'mac' && r.node?.person === who.me;
  const others = rows.filter((r) => !r.master && !r.stale && theirs(r));
  return {
    version: plain(main.node?.update_to ?? ''),
    main,
    machines: [main, ...others.sort((a, b) => rank(a) - rank(b))],
  };
}

const plain = (version: string) => version.split('+')[0] ?? version;

/** The run over `rows`, `updating` each row updating now with its share. */
export function ownerRunStep(
  at: OwnerRun,
  rows: DeviceRow[],
  updating: Map<string, number | undefined>,
): ClusterUpdateStep & Required<Pick<ClusterUpdateStep, 'run'>> {
  const main = rows.find((r) => r.id === at.main);
  const version = main?.node?.version;
  const moved = !!version && version !== at.from;
  const machines = at.ids.flatMap((id): UpdateMachine[] => {
    const r = rows.find((x) => x.id === id);
    if (!r) return [];
    const share = updating.get(id) === undefined ? at.reached[id] : Math.max(updating.get(id) ?? 0, at.reached[id] ?? 0);
    const base = { id, name: r.name, here: r.here, main: id === at.main, kind: r.kind, done: false, share };
    if (id === at.main) return [moved ? { ...base, done: true, share: 1 } : base];
    if (updating.has(id)) return [base];
    if (!at.counted.includes(id) && !r.online) return [{ ...base, wait: 'offline' }];
    if (!moved) return [{ ...base, wait: 'main' }];
    if (r.online && !!r.node?.version && !hasUpdate(r)) return [{ ...base, done: true, share: 1 }];
    return [r.online && r.node?.agents?.working ? { ...base, wait: 'idle' } : base];
  });
  const counted = machines.filter((m) => at.counted.includes(m.id));
  const moving = machines.some((m) => updating.has(m.id));
  return {
    machines,
    done: counted.filter((m) => m.done).length,
    total: counted.length,
    fraction: counted.reduce((sum, m) => sum + (m.share ?? 0), 0) / Math.max(counted.length, 1),
    run: { moved, moving, over: moved && !moving && counted.every((m) => m.done || m.wait === 'idle') },
  };
}

/** The offer and its press, for the status bar, which also ends the run. `step` is the run as it stands (useClusterUpdate). */
export function useOwnerUpdate(step: ClusterUpdateStep | undefined): { offer: OwnerOffer | null; press: () => void } {
  const q = useDevices();
  const hello = useHello();
  const lost = useLost();
  const at = useOwnerRun(q.rows);
  const sent = usePending('device.update');
  const offer = ownerOffer(q.rows, { me: hello?.caller.key ?? null, owner: hello?.role === 'owner' });
  const { moved, moving, over } = step?.run ?? {};
  const name = q.rows.find((r) => r.id === at?.main)?.name ?? '';
  const done = step?.done;
  useEffect(() => {
    if (!at) return;
    if (over) return setRun(null);
    if (moving) return;
    const quiet = setTimeout(() => {
      setRun(null);
      if (!moved) toast(`Update did not finish on ${name}`, { tone: 'warning' });
    }, QUIET_MS);
    return () => clearTimeout(quiet);
  }, [at, over, moving, moved, name, done]);
  const machines = step?.machines;
  useEffect(() => {
    if (!at) return;
    const further = (machines ?? []).filter((m) => !m.done && m.share !== undefined && m.share > (at.reached[m.id] ?? 0));
    if (further.length) setRun({ ...at, reached: { ...at.reached, ...Object.fromEntries(further.map((m) => [m.id, m.share ?? 0])) } });
  }, [at, machines]);
  const press = () => {
    if (!offer || at) return;
    setRun({
      main: offer.main.id,
      from: offer.main.node?.version ?? '',
      ids: offer.machines.map((r) => r.id),
      counted: offer.machines.filter((r) => r.online).map((r) => r.id),
      reached: {},
    });
    q.update(offer.main).catch(() => setRun(null)); // the write's own notice says why, with Try again
  };
  const free = !at && !lost && !sent.some((p) => p.device === offer?.main.id);
  return { offer: free ? offer : null, press };
}
