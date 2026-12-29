// A person's one Update: it is pressed on one of their devices, the main computer first when it is theirs, and the daemon carries the press
// to their others. The run is kept from the press until nothing moves any more.
import { usePending } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { useEffect, useSyncExternalStore } from 'react';
import { useLost } from '#src/connection/lost.ts';
import type { ClusterUpdateStep, UpdateMachine } from '#src/settings/data/clusterUpdate.ts';
import { hasUpdate, type DeviceRow, useDevices } from '#src/settings/data/devices.ts';
import { toast } from '#src/ui/toast.tsx';

/** An update pressed here: the machines it was pressed for, the pressed one first, and the version that one ran then. */
export interface OwnerRun {
  first: string;
  from: string;
  ids: readonly string[];
  /** Those online at the press: the total, which stays as it was. */
  counted: readonly string[];
  /** The furthest share each was seen at: checking and restarting say none, and the percent never goes back. */
  reached: Readonly<Record<string, number>>;
}

/** How long nothing may move before a run ends: a machine takes the press at its next heartbeat after the first one's restart. */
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
  return now && rows.some((r) => r.id === now.first) ? now : null;
}

export interface OwnerOffer {
  version: string;
  first: DeviceRow;
  /** The pressed one, this machine, then the person's others, the offline ones last. */
  machines: DeviceRow[];
}

const theirs = (r: DeviceRow, me: string | null) => !r.stale && r.node?.person === me && (r.kind === 'mac' || r.kind === 'server');

/** What a press would update; null when none of the person's devices has a version to take, or when the one there is is this Mac, the
 * main computer, whose own app offers it. */
export function ownerOffer(rows: DeviceRow[], me: string | null): OwnerOffer | null {
  const mine = rows.filter((r) => theirs(r, me));
  const can = mine.filter((r) => r.online && r.mayUpdate && hasUpdate(r) && !r.node?.updating);
  const first = can.find((r) => r.master) ?? can.find((r) => r.here) ?? can[0];
  if (!first || (first.master && first.here && mine.length === 1)) return null;
  const rank = (r: DeviceRow) => (!r.online ? 2 : r.here ? 0 : 1);
  const target = plain(first.node?.update_to ?? '');
  // With the main computer pressed, every device behind the target follows it; one offline now takes it once it is back.
  const behind = (r: DeviceRow) => !!r.node?.version && plain(r.node.version) !== target;
  const comes = (r: DeviceRow) => hasUpdate(r) || ((first.master || !r.online) && behind(r));
  const others = mine.filter((r) => r !== first && comes(r)).sort((a, b) => rank(a) - rank(b));
  return { version: target, first, machines: [first, ...others] };
}

/** The newer version that waits for another person's main computer to update, when the person has a device it would come to. */
export function heldBack(rows: DeviceRow[], me: string | null): { version: string; name: string } | null {
  const row = rows.find((r) => r.master);
  const main = row?.node;
  const newer = !!main?.update_to && main.update_to !== main.version;
  if (!row || !main?.update_to || !newer || main.person === me) return null;
  return rows.some((r) => !r.master && theirs(r, me)) ? { version: plain(main.update_to), name: row.name } : null;
}

const plain = (version: string) => version.split('+')[0] ?? version;

/** The run over `rows`, `updating` each row updating now with its share. */
export function ownerRunStep(
  at: OwnerRun,
  rows: DeviceRow[],
  updating: Map<string, number | undefined>,
): ClusterUpdateStep & Required<Pick<ClusterUpdateStep, 'run'>> {
  const version = rows.find((r) => r.id === at.first)?.node?.version;
  const moved = !!version && version !== at.from;
  const machines = at.ids.flatMap((id): UpdateMachine[] => {
    const r = rows.find((x) => x.id === id);
    if (!r) return [];
    const share = updating.get(id) === undefined ? at.reached[id] : Math.max(updating.get(id) ?? 0, at.reached[id] ?? 0);
    const base = { id, name: r.name, here: r.here, first: id === at.first, kind: r.kind, done: false, share };
    if (id === at.first) return [moved ? { ...base, done: true, share: 1 } : base];
    if (updating.has(id)) return [base];
    if (!at.counted.includes(id) && !r.online) return [{ ...base, wait: 'offline' }];
    if (moved && r.online && !!r.node?.version && plain(r.node.version) === plain(version)) return [{ ...base, done: true, share: 1 }];
    return [{ ...base, wait: 'next' }];
  });
  const counted = machines.filter((m) => at.counted.includes(m.id));
  const moving = machines.some((m) => updating.has(m.id));
  return {
    machines,
    done: counted.filter((m) => m.done).length,
    total: counted.length,
    fraction: counted.reduce((sum, m) => sum + (m.share ?? 0), 0) / Math.max(counted.length, 1),
    run: { moved, moving, over: moved && !moving && counted.every((m) => m.done) },
  };
}

/** The offer and its press, for the status bar, which also ends the run. `step` is the run as it stands (useClusterUpdate). */
export function useOwnerUpdate(step: ClusterUpdateStep | undefined): { offer: OwnerOffer | null; press: () => void } {
  const q = useDevices();
  const hello = useHello();
  const lost = useLost();
  const at = useOwnerRun(q.rows);
  const sent = usePending('device.update');
  const offer = ownerOffer(q.rows, hello?.caller.key ?? null);
  const { moved, moving, over } = step?.run ?? {};
  const name = q.rows.find((r) => r.id === at?.first)?.name ?? '';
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
      first: offer.first.id,
      from: offer.first.node?.version ?? '',
      ids: offer.machines.map((r) => r.id),
      counted: offer.machines.filter((r) => r.online).map((r) => r.id),
      reached: {},
    });
    q.update(offer.first).catch(() => setRun(null)); // the write's own notice says why, with Try again
  };
  const free = !at && !lost && !sent.some((p) => p.device === offer?.first.id);
  return { offer: free ? offer : null, press };
}
