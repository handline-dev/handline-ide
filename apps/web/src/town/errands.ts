// Work one agent gives another, as the daemon reports it: a task heard for the first time, just opened, by one agent for another; and
// work an agent hands the founder: a new item on the founder's turn. The office (Inside.tsx) shows each as an errand: the giver takes a
// paper to the teammate's desk, or the founder's, and walks back (crowd.ts).
import type { RequestsViewRow, Task } from '@handline/client';
import { useRequests } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import { useEffect, useEffectEvent, useMemo, useState, useSyncExternalStore } from 'react';
import { toGo, type Crowd, type Movers } from '#src/town/crowd.ts';
import type { House } from '#src/town/model.ts';
import { MY_DESK } from '#src/town/room.ts';

/** How new a task must be to count as just given: an older one is only being changed. */
const FRESH_MS = 60_000;
/** Some slack for the daemon's clock against this screen's. */
const SLACK_MS = 5_000;

/** Whether a task heard is work just given by one agent to another: made since `since` and in the last minute, waiting or being done. */
export const givenWork = (t: Pick<Task, 'from' | 'to' | 'state' | 'created'>, now: number, since = 0) => {
  const made = Date.parse(t.created);
  const another = !!t.from && !!t.to && t.from !== t.to;
  const fresh = now - made < FRESH_MS && made >= since - SLACK_MS;
  return another && fresh && (t.state === 'queued' || t.state === 'doing');
};

/** A row of the founder's turn, and the row as it waits now: a newer item in it waits from a later time. */
const keysOf = (r: RequestsViewRow) => {
  const row = `${r.source ?? ''} ${r.id ?? ''} ${r.task ?? ''}`;
  return { row, wait: `${row} ${r.last_at}` };
};
/** What an agent puts on the founder's turn: `row` when the row is new there, not a newer item on one already counted. */
export type Handed = { agent: string; row: boolean; at: string };

/** What the founder's turn `rows` holds in workspace `ws`, asked by an agent, that is not in `known` as it waits now. */
export function handedUp(rows: readonly RequestsViewRow[], ws: string, known: ReadonlySet<string>): Handed[] {
  return rows.flatMap((r) => {
    const { row, wait } = keysOf(r);
    if (!r.agent || r.workspace !== ws || known.has(wait)) return [];
    return [{ agent: r.agent, row: !known.has(row), at: r.last_at }];
  });
}

/** The founder's turn rows and waits seen since the screen opened, outside React as the crowd is; null before the turn is first read. */
function knownOf() {
  const all = new Set<() => void>();
  let known: ReadonlySet<string> | null = null;
  return {
    get: () => known,
    subscribe: (l: () => void) => {
      all.add(l);
      return () => void all.delete(l);
    },
    see: (rows: readonly RequestsViewRow[]) => {
      known = new Set(rows.flatMap((r) => Object.values(keysOf(r))));
      all.forEach((l) => l());
    },
  };
}

/** Each item an agent of `house` puts on the founder's turn while the screen is open, in the last minute, walked to their desk in
 *  `crowd`; gives how many new rows, not on their way yet, to keep off the desk till they are. */
function useHandedUp(house: House, crowd: Crowd): number {
  const { loaded, turn, workspaces } = useRequests();
  // The turn as first read was there before the screen opened.
  const [seen] = useState(knownOf);
  const known = useSyncExternalStore(seen.subscribe, seen.get);
  const handed = useMemo(() => (known ? handedUp(turn, house.key, known) : []), [known, turn, house.key]);
  const keyOf = useEffectEvent((who: string) => house.people.find((p) => p.key === who || p.name === who)?.key ?? who);
  const walk = useEffectEvent((all: Handed[]) => {
    if (document.hidden) return;
    const now = Date.now();
    const fresh = all.filter((h) => now - Date.parse(h.at) < FRESH_MS);
    // A paper for a new row lies under the ones that came after it; one refused leaves its place to the next.
    const count = workspaces[house.key] ?? 0;
    let pile = count;
    for (const h of [...fresh].reverse()) {
      if (!h.row) crowd.errand(keyOf(h.agent), MY_DESK, count);
      else if (crowd.errand(keyOf(h.agent), MY_DESK, Math.max(0, pile - 1))) pile--;
    }
  });
  useEffect(() => {
    if (!loaded || (known && !handed.length)) return;
    if (known) walk(handed);
    seen.see(turn);
  }, [loaded, known, handed, turn, seen]);
  return handed.filter((h) => h.row).length;
}

/** Calls `take(from, to)` once for each task given while the screen is open. */
function useGivenWork(take: (from: string, to: string) => void): void {
  const { client } = useStore();
  const took = useEffectEvent(take);
  useEffect(() => {
    const [seen, since] = [new Set<number>(), Date.now()];
    return client.onEvent((e) => {
      // Nobody walks while the page is hidden, and none of it is acted out later.
      if (e.type !== 'task.changed' || document.hidden) return;
      const t = e.data as unknown as Task;
      if (seen.has(t.id) || !givenWork(t, Date.now(), since)) return;
      seen.add(t.id);
      took(t.from, t.to);
    });
  }, [client]);
}

/** How many papers show on each desk one is on its way to, as `key:pile` joined by spaces. */
const pilesOf = (movers: Movers): string => {
  const piles = new Map<string, number>();
  for (const { errand } of movers.values())
    for (const { to, pile } of errand ? toGo(errand) : []) piles.set(to, Math.min(pile, piles.get(to) ?? pile));
  return [...piles].map(([to, pile]) => `${to}:${pile}`).join(' ');
};

/** `house` with no more papers on a desk than `piles` says. */
const heldBack = (house: House, piles: string): House => {
  if (!piles) return house;
  const shown = new Map(piles.split(' ').map((p) => [p.slice(0, p.lastIndexOf(':')), Number(p.slice(p.lastIndexOf(':') + 1))]));
  const people = house.people.map((p) => ({ ...p, queue: Math.min(p.queue, shown.get(p.key) ?? p.queue) }));
  const turn = Math.min(house.turn, shown.get(MY_DESK) ?? house.turn);
  // The lead is one of the people, the same object, or it would sit twice (room.ts crew).
  return { ...house, people, turn, lead: people.find((p) => p.key === house.lead?.key) ?? null };
};

/** `house` with the papers `movers` still walk with not on their desks yet. */
export const undelivered = (house: House, movers: Movers): House => heldBack(house, pilesOf(movers));

/** Shows the work given in `crowd`'s office, and handed to the founder, as errands; gives `house` with what is still on its way not on its desk yet. */
export function useErrands(crowd: Crowd, house: House): House {
  useGivenWork(crowd.errand);
  const coming = useHandedUp(house, crowd);
  const piles = useSyncExternalStore(crowd.subscribe, () => pilesOf(crowd.get()));
  return useMemo(() => {
    const held = heldBack(house, piles);
    return coming ? { ...held, turn: Math.max(0, held.turn - coming) } : held;
  }, [house, piles, coming]);
}
