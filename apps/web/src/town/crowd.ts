// The people of an office on the move (moves.ts plans each walk): whoever's seat changes while the office is shown walks there, frame by
// frame, and sits once it arrives; its seated figure is not drawn meanwhile. The office first shown, or laid out anew at another width,
// puts everyone where they are with no walk. Lives outside React, as the founder's walk does: only what draws a mover follows it.
import { useLayoutEffect, useMemo, useState, useSyncExternalStore } from 'react';
import type { AgentLook } from '@handline/client';
import type { House, Person } from '#src/town/model.ts';
import { visitTag } from '#src/town/visitors.ts';
import { type Facing } from '#src/town/poses.ts';
import { lookOf, looksOf } from '@handline/app-core/look';
import { changesOf, routeOf, standingAt, type Door, type Seat } from '#src/town/moves.ts';
import { crew, LIT } from '#src/town/room.ts';
import type { Floor, Spot } from '#src/town/walk.ts';
import { cancelFrame, requestFrame } from '#src/town/frames.ts';

/** One walking: where it is, the turns ahead, which way it faces and how far it has walked; `leaving` while it goes out of the door. */
export type Mover = {
  at: Spot;
  path: Spot[];
  facing: Facing;
  walked: number;
  /** What it is drawn as (dress.ts). */
  look: AgentLook;
  name: string;
  leaving: boolean;
};
/** What the crowd needs of an office's drawing: its seats, door and floor, its people, and `layout`, which differs when it is laid out at
 *  another width or rolled into another arrangement, so nobody walks from where a seat stood before. */
export type Stage = {
  seats: ReadonlyMap<string, Seat>;
  door: Door;
  floor: Floor;
  people: Person[];
  /** An agent's temp drawn as its agent: the temp's key to the agent's. */
  looks?: ReadonlyMap<string, string>;
  layout: string;
};
/** What each person on `stage` is drawn as: its own look, a temp its agent's. */
export function stageLooks({ people, looks }: Pick<Stage, 'people' | 'looks'>): Map<string, AgentLook> {
  const all = looksOf(people);
  for (const [temp, agent] of looks ?? []) {
    const look = all.get(agent);
    if (look) all.set(temp, look);
  }
  return all;
}
export type Movers = ReadonlyMap<string, Mover>;
export type Crowd = {
  get: () => Movers;
  subscribe: (l: () => void) => () => void;
  place: (s: Stage | null) => void;
  stage: () => Stage | null;
};

/** Metres a second; a little slower than the founder. */
export const SPEED = 2;

/** What a walker's name tag says: its tag as a visitor or in the HQ, else its own name. */
const nameOf = (p: Person | undefined) => (p?.visit && visitTag(p.visit)) || p?.tag || p?.name;

const facingOf = ([dx, dz]: Spot, was: Facing): Facing => {
  if (Math.abs(dx) > Math.abs(dz)) return dx < 0 ? 'left' : 'right';
  return dz < 0 ? 'up' : dz > 0 ? 'down' : was;
};

/** A mover `dt` seconds on: along its turns, dropping each it reaches. */
export function stepped(m: Mover, dt: number): Mover {
  let [at, path, facing, left] = [m.at, m.path, m.facing, SPEED * dt];
  while (left > 0 && path.length) {
    const [tx, tz] = path[0];
    const [dx, dz] = [tx - at[0], tz - at[1]];
    const far = Math.hypot(dx, dz);
    if (far > 0) facing = facingOf([dx, dz], facing);
    if (far <= left) {
      [at, path, left] = [path[0], path.slice(1), left - far];
      continue;
    }
    at = [at[0] + (dx / far) * left, at[1] + (dz / far) * left];
    left = 0;
  }
  return { ...m, at, path, facing, walked: m.walked + SPEED * dt - left };
}

export function crowdOf(): Crowd {
  const all = new Set<() => void>();
  let movers: Movers = new Map();
  let stage: Stage | null = null;
  let [frame, last] = [0, 0];
  const emit = () => all.forEach((l) => l());
  const tick = (now: number) => {
    const dt = Math.min(0.1, Math.max(0, (now - last) / 1000));
    last = now;
    const next = new Map<string, Mover>();
    for (const [key, m] of movers) {
      const s = stepped(m, dt);
      if (s.path.length) next.set(key, s);
    }
    movers = next;
    emit();
    frame = movers.size ? requestFrame(tick) : 0;
  };
  const place = (s: Stage | null) => {
    const was = stage;
    stage = s;
    if (!s || !was || was.layout !== s.layout) {
      cancelFrame(frame);
      frame = 0;
      movers = new Map();
      emit();
      return;
    }
    // Whoever's seat changed walks there; whoever was walking walks on over the new floor, to where its seat is now.
    const changed = new Set(changesOf(was.seats, s.seats).map((c) => c.key));
    // With every seat where it was the floor is too (a screen lit or dark, a paper more): everyone walks on as they were.
    if (!changed.size) return;
    const moving = new Set([...changed, ...movers.keys()]);
    const next = new Map<string, Mover>();
    // One gone from the team walks out as it looked.
    const people = new Map([...was.people, ...s.people].map((p) => [p.key, p]));
    const [looks, looksWere] = [stageLooks(s), stageLooks(was)];
    for (const key of moving) {
      const now = movers.get(key);
      const to = s.seats.get(key) ?? null;
      const route = routeOf({ floor: s.floor, door: s.door, from: now ? standingAt(s.floor, now.at) : (was.seats.get(key) ?? null), to });
      const as = s.looks?.get(key) ?? was.looks?.get(key) ?? key;
      const look = looks.get(as) ?? looksWere.get(as) ?? now?.look ?? lookOf({ key });
      const m = { at: route[0], path: route.slice(1), look, name: nameOf(people.get(key)) ?? now?.name ?? key, leaving: !to };
      next.set(key, { facing: 'down', walked: 0, ...now, ...m });
    }
    movers = next;
    emit();
    go();
  };
  const go = () => {
    if (frame) return;
    last = performance.now();
    frame = requestFrame(tick);
  };
  return {
    get: () => movers,
    subscribe: (l) => {
      all.add(l);
      return () => void all.delete(l);
    },
    place,
    stage: () => stage,
  };
}

/** An office's crowd, kept while the office is shown. */
export const useCrowd = (): Crowd => useState(crowdOf)[0];

/** `crowd` placed on the office drawn as `stage` before the screen is painted, so a seated figure never shows at its new seat. */
export function usePlaced(crowd: Crowd, stage: Stage | null) {
  useLayoutEffect(() => crowd.place(stage), [crowd, stage]);
  useLayoutEffect(() => () => crowd.place(null), [crowd]);
}

/** Who is walking in `c`, by key: drawn again only when someone starts or stops, never at each step. */
export function useWalking(c: Crowd): ReadonlySet<string> {
  const keys = useSyncExternalStore(c.subscribe, () => [...c.get().keys()].join('\n'));
  return useMemo(() => new Set(keys ? keys.split('\n') : []), [keys]);
}

/** Who of `people`, an office's in the order of its desks, has a screen to light at its desk and does not sit at it yet on `stage`,
 *  comma-joined by key: walking to it, not at a desk, or at the one it had before someone ahead of it left. Nobody before the office is
 *  first drawn. */
export const toDesks = (people: readonly Person[], movers: Movers, stage: Stage | null): string => {
  const sits = (key: string, i: number) =>
    !movers.has(key) && stage?.people[i]?.key === key && !!stage.seats.get(key)?.id.startsWith('desk:');
  return people
    .filter((p, i) => stage && LIT.includes(p.activity) && !sits(p.key, i))
    .map((p) => p.key)
    .sort()
    .join(',');
};

/** toDesks of `house` in `crowd`, kept as it changes: one about to get up for its desk is in it before the office is laid out with it
 *  there, so its screen stays dark till it sits. The HQ has no desks but the founder's. */
export const useToDesks = (crowd: Crowd, house: House): string =>
  useSyncExternalStore(crowd.subscribe, () => (house.hq ? '' : toDesks(crew(house), crowd.get(), crowd.stage())));
