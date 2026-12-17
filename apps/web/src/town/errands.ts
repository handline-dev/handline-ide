// Work one agent gives another, as the daemon reports it: a task heard for the first time, just opened, by one agent for another. The
// office (Inside.tsx) shows each as an errand: the giver takes a paper to the teammate's desk and walks back (crowd.ts).
import type { Task } from '@handline/client';
import { useStore } from '@handline/app-react';
import { useEffect, useEffectEvent, useMemo, useSyncExternalStore } from 'react';
import { toGo, type Crowd, type Movers } from '#src/town/crowd.ts';
import type { House } from '#src/town/model.ts';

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
  // The lead is one of the people, the same object, or it would sit twice (room.ts crew).
  return { ...house, people, lead: people.find((p) => p.key === house.lead?.key) ?? null };
};

/** `house` with the papers `movers` still walk with not on their desks yet. */
export const undelivered = (house: House, movers: Movers): House => heldBack(house, pilesOf(movers));

/** Shows the work given in `crowd`'s office as errands; gives `house` with what is still on its way not on its desk yet. */
export function useErrands(crowd: Crowd, house: House): House {
  useGivenWork(crowd.errand);
  const piles = useSyncExternalStore(crowd.subscribe, () => pilesOf(crowd.get()));
  return useMemo(() => heldBack(house, piles), [house, piles]);
}
