// Where an office shows each person, held steady: a state that lasts a moment (an idle blink between two turns, a session starting
// again for a second) would turn a chair or get someone up and back down. A move to another place waits until the new state has lasted
// SETTLE_MS; a change that keeps the place shows at once.
import { useLayoutEffect, useMemo, useState, useSyncExternalStore } from 'react';
import type { Activity } from '#src/layout/agentList.ts';
import type { House, Person } from '#src/town/model.ts';

/** Who sits at its desk: at work, waiting for the founder, on hold or stopped. */
const AT_DESK: Activity[] = ['working', 'you', 'held', 'error'];

/** Where an office puts a person: at its desk facing the screen, at its desk turned to the camera while resting with its prompt cache
 *  live, on a sofa once the cache is gone, beside the founder's desk while it starts; `away`, nowhere. */
export type Placing = 'desk' | 'turned' | 'sofa' | 'door' | 'away';

export function placeOf(p: Pick<Person, 'activity' | 'cached'>): Placing {
  if (AT_DESK.includes(p.activity)) return 'desk';
  if (p.activity === 'waking') return 'door';
  if (p.activity === 'resting') return p.cached ? 'turned' : 'sofa';
  return 'away';
}

/** Longer than a start or the gap between two turns takes. */
export const SETTLE_MS = 3000;

/** What a person is shown as; `since`, when a state with another place was first seen, and `to` that place. */
export type Held = Pick<Person, 'activity' | 'cached'> & { since?: number; to?: Placing };
const SAME = ['activity', 'cached', 'since', 'to'] as const;

/** The people held at `now`, and when the next held move is due (null for none). The same map comes back when nothing changed. */
export function steadied(
  was: ReadonlyMap<string, Held>,
  people: readonly Person[],
  now: number,
): { held: ReadonlyMap<string, Held>; next: number | null } {
  const held = new Map<string, Held>();
  let next: number | null = null;
  for (const p of people) {
    const h = was.get(p.key);
    const to = placeOf(p);
    if (!h || to === placeOf(h)) {
      held.set(p.key, { activity: p.activity, cached: p.cached });
      continue;
    }
    const since = h.to === to && h.since !== undefined ? h.since : now;
    if (now - since >= SETTLE_MS) {
      held.set(p.key, { activity: p.activity, cached: p.cached });
      continue;
    }
    held.set(p.key, { activity: h.activity, cached: h.cached, since, to });
    next = Math.min(next ?? Infinity, since + SETTLE_MS);
  }
  const same =
    held.size === was.size &&
    [...held].every(([k, h]) => {
      const w = was.get(k);
      return w && SAME.every((k) => w[k] === h[k]);
    });
  return { held: same ? was : held, next };
}

/** The held people of an office, kept outside React as the crowd is: `see` takes the newest people, and a held move comes due by itself. */
export function steadyOf() {
  const all = new Set<() => void>();
  let [held, people, timer]: [ReadonlyMap<string, Held>, readonly Person[], ReturnType<typeof setTimeout> | undefined] = [
    new Map(),
    [],
    undefined,
  ];
  const see = (now: readonly Person[]) => {
    people = now;
    clearTimeout(timer);
    const r = steadied(held, people, performance.now());
    if (r.next !== null) timer = setTimeout(() => see(people), Math.max(0, r.next - performance.now()));
    if (r.held === held) return;
    held = r.held;
    all.forEach((l) => l());
  };
  const stop = () => clearTimeout(timer);
  return {
    get: () => held,
    subscribe: (l: () => void) => {
      all.add(l);
      return () => void all.delete(l);
    },
    see,
    stop,
  };
}

/** `house` with each person shown as held: a move waits SETTLE_MS, so a moment's state moves nobody. */
export function useSteady(house: House): House {
  const [steady] = useState(steadyOf);
  useLayoutEffect(() => steady.see(house.people), [steady, house.people]);
  useLayoutEffect(() => steady.stop, [steady]);
  const held = useSyncExternalStore(steady.subscribe, steady.get);
  return useMemo(() => {
    const shown = (p: Person): Person => {
      const h = held.get(p.key);
      return h && (h.activity !== p.activity || h.cached !== p.cached) ? { ...p, activity: h.activity, cached: h.cached } : p;
    };
    const people = house.people.map(shown);
    return { ...house, people, lead: house.lead && (people.find((p) => p.key === house.lead?.key) ?? null) };
  }, [house, held]);
}
