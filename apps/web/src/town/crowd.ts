// The people of an office on the move (moves.ts plans each walk): whoever's seat changes while the office is shown walks there and sits; one
// giving teammates work takes a paper to each desk and walks back. The office first shown, or laid out at another width, puts everyone in
// place with no walk. Lives outside React, as the founder's walk does: only what draws a mover follows it.
import { useLayoutEffect, useMemo, useState, useSyncExternalStore } from 'react';
import type { AgentLook } from '@handline/client';
import type { House, Person } from '#src/town/model.ts';
import { visitTag } from '#src/town/visitors.ts';
import { facingAlong, type Facing } from '#src/town/poses.ts';
import { lookOf, looksOf } from '@handline/app-core/look';
import { changesOf, routeOf, standingAt, type Door, type Seat } from '#src/town/moves.ts';
import { crew, LIT } from '#src/town/room.ts';
import { lengthOf, rushSpeed, sameFloor, type Floor, type Spot } from '#src/town/walk.ts';
import { facingTo } from '#src/town/near.ts';
import { cancelFrame, requestFrame } from '#src/town/frames.ts';

/** A paper for `to`'s desk; `pile`: how many lay there or were on their way when it was given, the most that show till it arrives. */
type Paper = { to: string; pile: number };
/** The papers one is taking round, the one it walks with now first, and the seconds left standing at that desk. */
export type Errand = { papers: Paper[]; wait: number };
/** One walking: where it is, the turns ahead, which way it faces and how far it has walked; `leaving` while it goes out of the door. */
export type Mover = {
  at: Spot;
  path: Spot[];
  /** The turn it passed last; none yet on a walk just begun. */
  last?: Spot;
  facing: Facing;
  walked: number;
  /** What it is drawn as (dress.ts). */
  look: AgentLook;
  name: string;
  /** An agent's temp, whose name carries the Helper badge. */
  helper?: boolean;
  /** Come in by the door to a seat it had none of before, not yet sat. */
  coming?: boolean;
  leaving: boolean;
  errand?: Errand;
  /** Metres a second on this walk: SPEED, or more for a long one (HURRY_S). */
  speed?: number;
};
/** What the crowd needs of an office's drawing: its seats, each person's desk, its door and floor, its people, and `layout`, which differs
 *  when it is laid out at another width or rolled into another arrangement, so nobody walks from where a seat stood before. */
export type Stage = {
  seats: ReadonlyMap<string, Seat>;
  desks: ReadonlyMap<string, Seat>;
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
  /** `from` takes a paper to `to`'s desk, after any it is taking round already, and walks back; `pile`: how many lie there before it,
   *  when the desk's own count already holds it. False when `from` cannot walk it. */
  errand: (from: string, to: string, pile?: number) => boolean;
};

/** Metres a second; a little slower than the founder. */
export const SPEED = 2;
/** The longest a walk takes, in seconds: a longer way is hurried, as the founder's walk to a building is in the city. */
const HURRY_S = 4;
/** `route` walked at SPEED, or faster when it is long. */
const hurried = ([from, ...path]: readonly Spot[]) => rushSpeed(lengthOf(from, path), SPEED, HURRY_S);
/** Longer than this between two frames (ms), the screen was not being drawn. */
const UNSEEN_MS = 1000;
/** Seconds one stands at a teammate's desk, the paper in hand, before it lies there, and then empty-handed before it goes on. */
const [HAND_OVER, LAID] = [0.5, 0.4];
/** Whether the first paper of `errand` is still in hand. */
export const holds = (errand: Errand) => errand.wait > LAID;
/** The papers of `errand` not on a desk yet: all for the desk it stands at are laid at once. */
export const toGo = ({ papers, wait }: Errand) => (wait > LAID ? papers : papers.filter((p) => p.to !== papers[0].to));

/** What a walker's name tag says: its tag as a visitor or in the HQ, else its own name. */
const nameOf = (p: Person | undefined) => (p?.visit && visitTag(p.visit)) || p?.tag || p?.name;

/** One not walking yet. */
const STILL = { at: [0, 0] as Spot, path: [], facing: 'down' as const, walked: 0, leaving: false };

/** A mover `dt` seconds on: along its turns, dropping each it reaches. */
export function stepped(m: Mover, dt: number): Mover {
  let [at, path, last, facing, left] = [m.at, m.path, m.last, m.facing, (m.speed ?? SPEED) * dt];
  while (left > 0 && path.length) {
    const [tx, tz] = path[0];
    const [dx, dz] = [tx - at[0], tz - at[1]];
    const far = Math.hypot(dx, dz);
    if (far > 0) facing = facingAlong([dx, dz], facing);
    if (far <= left) {
      [at, last, path, left] = [path[0], path[0], path.slice(1), left - far];
      continue;
    }
    at = [at[0] + (dx / far) * left, at[1] + (dz / far) * left];
    left = 0;
  }
  return { ...m, at, path, last, facing, walked: m.walked + (m.speed ?? SPEED) * dt - left };
}

/** Where one taking a paper to `to` stops: at its desk, or at the table a temp sits at. Nowhere for one come from another office, or in
 *  the HQ, which has no desks. */
const stopFor = (s: Stage, to: string) => s.desks.get(to) ?? (s.looks?.has(to) ? s.seats.get(to) : undefined);

/** Mover `m` of `key` set on its way over stage `s` from seat `from`: to the desk its next paper is for, else to its own seat (out of
 *  the door without one). Papers for a desk no longer there, or with no way to it, are dropped; with no way to its seat its path is
 *  empty. */
function headed({ s, key, m, from }: { s: Stage; key: string; m: Mover; from: Seat | null }): Mover {
  let papers = m.errand ? toGo(m.errand).filter((p) => stopFor(s, p.to)) : [];
  const [way, own] = [{ floor: s.floor, door: s.door, from }, s.seats.get(key) ?? null];
  while (own && papers.length) {
    const { to } = papers[0];
    // Beside the chair, never into it.
    const route = routeOf({ ...way, to: stopFor(s, to)! }).slice(0, -1);
    if (route.length) {
      return {
        ...m,
        at: route[0],
        path: route.slice(1),
        last: undefined,
        leaving: false,
        speed: hurried(route),
        errand: { papers, wait: HAND_OVER + LAID },
      };
    }
    papers = papers.filter((p) => p.to !== to);
  }
  const route = routeOf({ ...way, to: own });
  return { ...m, at: route[0], path: route.slice(1), last: undefined, leaving: !own, speed: hurried(route), errand: undefined };
}

/** Mover `m` of `key` on `errand`, standing at the desk its paper is for: turned to it while it waits, then on its way again. */
function handing({ s, key, m, errand }: { s: Stage; key: string; m: Mover; errand: Errand }): Mover {
  const [{ to }, wait] = [errand.papers[0], errand.wait];
  const desk = stopFor(s, to);
  const facing = desk ? facingTo(m.at, desk.at) : m.facing;
  if (wait > 0) return { ...m, facing, walked: 0, errand };
  return headed({ s, key, m: { ...m, facing, errand }, from: standingAt(s.floor, m) });
}

export function crowdOf(): Crowd {
  const all = new Set<() => void>();
  let movers: Movers = new Map();
  let stage: Stage | null = null;
  let [frame, last] = [0, 0];
  const emit = () => all.forEach((l) => l());
  const tick = (now: number) => {
    // No frame drawn for a while: the window was hidden or covered, and whoever was on the way is where they were going.
    if (now - last > UNSEEN_MS) {
      [movers, frame] = [new Map(), 0];
      emit();
      return;
    }
    const dt = Math.min(0.1, Math.max(0, (now - last) / 1000));
    last = now;
    const next = new Map<string, Mover>();
    for (const [key, m] of movers) {
      const s = stepped(m, dt);
      if (s.path.length) next.set(key, s);
      else if (s.errand && stage) next.set(key, handing({ s: stage, key, m: s, errand: { ...s.errand, wait: s.errand.wait - dt } }));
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
    // Whoever's seat changed walks there; whoever was walking walks on over the new floor, to where its seat is now, by the desks it still
    // has papers for.
    const changed = new Set(changesOf(was.seats, s.seats).map((c) => c.key));
    // Every seat and the floor as they were (a screen lit or dark, a paper more): everyone walks on as they were. One with no seat but a
    // desk coming or going lays the rooms out anew too.
    if (!changed.size && sameFloor(was.floor, s.floor)) return;
    const moving = new Set([...changed, ...movers.keys()]);
    const next = new Map<string, Mover>();
    // One gone from the team walks out as it looked.
    const people = new Map([...was.people, ...s.people].map((p) => [p.key, p]));
    const [looks, looksWere] = [stageLooks(s), stageLooks(was)];
    for (const key of moving) {
      const now = movers.get(key);
      const from = now ? standingAt(s.floor, now) : (was.seats.get(key) ?? null);
      const as = s.looks?.get(key) ?? was.looks?.get(key) ?? key;
      const look = looks.get(as) ?? looksWere.get(as) ?? now?.look ?? lookOf({ key });
      const who = people.get(key);
      const coming = now ? now.coming : !was.seats.has(key);
      const m = { ...(now ?? STILL), look, name: nameOf(who) ?? now?.name ?? key, helper: who?.helper ?? now?.helper, coming };
      const on = headed({ s, key, m, from });
      if (on.path.length || on.errand) next.set(key, on);
    }
    movers = next;
    emit();
    go();
  };
  const errand = (from: string, to: string, pile?: number) => {
    const [s, now] = [stage, movers.get(from)];
    const seat = s?.seats.get(from);
    if (!s || !seat || from === to || [from, to].some((k) => !stopFor(s, k))) return false;
    const ahead = [...movers.values()].flatMap((m) => m.errand?.papers ?? []).filter((p) => p.to === to).length;
    const paper = { to, pile: pile ?? (s.people.find((p) => p.key === to)?.queue ?? 0) + ahead };
    if (now?.errand) movers = new Map(movers).set(from, { ...now, errand: { ...now.errand, papers: [...now.errand.papers, paper] } });
    else {
      const look = stageLooks(s).get(from) ?? lookOf({ key: from });
      const who = s.people.find((p) => p.key === from);
      const m = {
        ...(now ?? STILL),
        look,
        name: nameOf(who) ?? from,
        helper: who?.helper,
        errand: { papers: [paper], wait: HAND_OVER + LAID },
      };
      const on = headed({ s, key: from, m, from: now ? standingAt(s.floor, now) : seat });
      if (!on.errand) return false;
      movers = new Map(movers).set(from, on);
    }
    emit();
    go();
    return true;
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
    errand,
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

/** Who of `people` (by desk order) has a screen to light at its desk and does not sit at it yet on `stage`, walking to it, not at a
 *  desk, or at one it had before someone ahead left; and which of their temps, new to its table, has not sat yet, its laptop not out:
 *  comma-joined by key. Nobody before the office is first drawn. */
export const toDesks = (people: readonly Person[], movers: Movers, stage: Stage | null): string => {
  const sits = (key: string, i: number) =>
    !movers.has(key) && stage?.people[i]?.key === key && !!stage.seats.get(key)?.id.startsWith('desk:');
  const temps = people.flatMap((p) => p.helpers ?? []).filter((h) => stage && (!stage.seats.has(h.key) || movers.get(h.key)?.coming));
  return [...people.filter((p, i) => stage && LIT.includes(p.activity) && !sits(p.key, i)), ...temps]
    .map((p) => p.key)
    .sort()
    .join(',');
};

/** toDesks of `house` in `crowd`, kept as it changes: one about to get up for its desk is in it before the office is laid out with it
 *  there, so its screen stays dark till it sits. The HQ has no desks but the founder's. */
export const useToDesks = (crowd: Crowd, house: House): string =>
  useSyncExternalStore(crowd.subscribe, () => (house.hq ? '' : toDesks(crew(house), crowd.get(), crowd.stage())));
