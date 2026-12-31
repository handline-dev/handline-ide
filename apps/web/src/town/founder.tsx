import { chorded, keysOf } from '@handline/app-core/shared';
// The founder in its look (look.ts): standing and walking, facing down, up and left (right mirrored). It walks where a click sends it
// or the arrow keys (WASD) push it, running with Shift; nearer room parts hide it. Its place lives outside React.
import { useEffect, useState, useSyncExternalStore } from 'react';
import type { Box } from '#src/town/people.ts';
import type { Sprite } from '#src/town/cover.ts';
import { AtFeet, boxOn, walkerSprite, WalkerName } from '#src/town/walking.tsx';
import type { AgentLook } from '@handline/client';
import { AHEAD, facingAlong, founderHead, founderPose, STANDING } from '#src/town/poses.ts';
import { MY_CHAIR } from '#src/town/room.ts';
import { standOf } from '#src/town/squares.ts';
import { covered } from '#src/ui/layers.tsx';
import {
  freeAt,
  heldStep,
  nearestFree,
  nearestTile,
  lengthOf,
  pathTo,
  reach,
  rushSpeed,
  step,
  tilePath,
  type Floor,
  type Spot,
} from '#src/town/walk.ts';
import { cancelFrame, requestFrame } from '#src/town/frames.ts';
import { whereabouts } from '#src/town/whereabouts.ts';

export type Facing = 'down' | 'up' | 'left' | 'right';
/** By physical key, so Shift or Caps Lock never strands one held. */
/** The walk keys by the key's place (KeyW, ArrowUp), read from the shortcut table. */
const KEYS: Record<string, Spot> = Object.fromEntries(
  (
    [
      ['town.up', [0, -1]],
      ['town.down', [0, 1]],
      ['town.left', [-1, 0]],
      ['town.right', [1, 0]],
    ] as const
  ).flatMap(([id, by]) => keysOf(id).map((k) => [/^[A-Z]$/.test(k) ? `Key${k}` : k, by as Spot])),
);

/** Where the founder walks: the grid, where it comes in, how fast it walks and how far between its two feet frames, in the ground's own
 *  unit a second; with `tile`, it walks square by square, along a side or corner to corner, on squares that wide. `outOf`: the doorway it comes in
 *  out of, whatever `entry` is and wherever it last stood. `seat`: where it sits in its own chair. */
export type Walk = { floor: Floor; entry: Spot; speed: number; stride: number; tile?: number; outOf?: Spot; seat?: Spot };
/** An office's ground: its walk, and where a floor spot or a point lands in the picture. */
export type Ground = Walk & {
  toPixel: (x: number, y: number, z: number) => [number, number];
  /** The floor spot drawn at picture pixel (px, py). */
  toFloor: (px: number, py: number) => Spot;
  depthOf: (x: number, y: number, z: number) => number;
  /** How many picture pixels a sheet pixel of the founder takes here. */
  sprite: number;
  /** Where the object tagged `tag` is on the picture, without looking at its pixels. */
  boxOf?: (tag: string) => Box | null;
};
/** `seated`: in a desk chair, facing the desk. `hop`: when it began hopping where it stands (ms, Date.now). */
export type Walker = { at: Spot; facing: Facing; walked: number; moving: boolean; seated?: boolean; hop?: number };
/** The longest a rush (Founder.rush) takes, in seconds. */
const RUSH_S = 0.8;

/** The founder's walk in one place: `go` walks to a spot and then does `then`; `turn` turns it where it stands; `sit` walks it beside a desk chair (to `left`, or as far on its right when that side is nearer and
 * free) and sideways into the chair at `seat`, facing its desk that way (up, or down across it), getting up that side again when it walks on, or the way a key points; `get` and `subscribe` follow where it is. */
export type Founder = {
  /** On squares (an office), it stops on the free square nearest `to`. */
  go: (to: Spot, then?: () => void) => void;
  /** As `go`, but there within RUSH_S however far it is: far off, it races there. */
  rush: (to: Spot, then?: () => void) => void;
  /** Walks straight along `path`, off free floor too (through a doorway), and then does `then`; nothing else walks it on till then. */
  through: (path: Spot[], then: () => void) => void;
  turn: (facing: Facing) => void;
  /** Standing still, it turns to face us and hops (a click on it). */
  hop: () => void;
  sit: (seat: Spot, left: Spot, facing: 'up' | 'down') => void;
  get: () => Walker | null;
  subscribe: (l: () => void) => () => void;
};

/** Keys typed into a field, anywhere in a floating window or in a menu, are theirs, not the founder's; and while a form or a panel is
 *  open over the town (a modal, a popover, Settings over the town's own layer), every key is that one's. */
export const notMine = (t: EventTarget | null) =>
  covered() ||
  (t instanceof HTMLElement &&
    (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName) || !!t.closest('[data-no-walk], [role="menu"]')));
/** What Enter presses on its own. */
export const PRESSABLE = 'button, a, summary, [role="button"], [role="tab"], [tabindex]:not([tabindex="-1"])';
const sameFloor = (a: Floor, b: Floor) =>
  a === b || (a.cols === b.cols && a.rows === b.rows && a.cell === b.cell && a.free.every((v, i) => v === b.free[i]));
/** The walk square by square to the free square nearest `to`, where it stops; null when there is none. A floor with walls on its edges
 *  has no other way, which would cross them. */
function squaresTo({ floor, tile, from, to }: { floor: Floor; tile: number; from: Spot; to: Spot }): Spot[] | null {
  const end = nearestTile(floor, tile, to);
  return (end && tilePath({ floor: floor, tile, from, to: end })) ?? (floor.shut ? null : pathTo(floor, from, to));
}
/** The free spot nearest `at`; on a floor with walls on its edges, on the same side of them. */
const freeNear = (floor: Floor, at: Spot) => (floor.shut ? standOf(floor, at) : nearestFree(floor, at));
/** `at`, or the spot nearest it on the floor's far edges when the place has become smaller than that: freeAt would read past an edge what
 *  is at it. */
const within = (f: Floor, [x, z]: Spot): Spot => [Math.min(x, f.cols * f.cell), Math.min(z, f.rows * f.cell)];
const standing = (at: Spot): Walker => ({ at, facing: 'down', walked: 0, moving: false });

const sameSpot = (a: Spot | undefined, b: Spot) => a?.[0] === b[0] && a[1] === b[1];
/** Where the founder starts in `where`: out of the door it comes out of, or where it last stood; null for neither, as when the entry has
 *  moved since. */
function startIn(where: string, { entry, outOf }: Walk): Walker | null {
  if (outOf) return standing(outOf);
  const was = whereabouts.get().stood[where];
  return was && sameSpot(was.entry, entry) ? { ...standing(was.at), facing: was.facing, seated: was.seated } : null;
}

/** What of the founder's walk the keys change: the keys held, Shift, and whether it has gone out through a doorway. */
type Keyed = { held: Set<string>; running: boolean; out: boolean; ground: Walk | null };

/** Walks the founder by the keys while on, at a run while Shift is down; `wake` starts its walk and `stop` ends it. A key held from
 *  before (it walked the founder into this place) only repeats here: it does not walk the founder on. Returns the end of listening. */
function listenKeys(s: Keyed, { wake, stop }: { wake: () => void; stop: () => void }) {
  const down = (e: KeyboardEvent) => {
    s.running = e.shiftKey;
    if (!KEYS[e.code] || !s.ground || notMine(e.target) || chorded(e)) return;
    // A repeat walks nobody on, but it must not scroll the page either.
    e.preventDefault();
    // What was pressed before walking off keeps no hold on Enter, which types to who it walks up to.
    if (e.target instanceof HTMLElement && e.target.matches(PRESSABLE)) e.target.blur();
    if (e.repeat) return;
    // A new press walks it again, even one gone through a doorway into a place that never came.
    s.out = false;
    s.held.add(e.code);
    wake();
  };
  const up = (e: KeyboardEvent) => {
    s.running = e.shiftKey;
    s.held.delete(e.code);
  };
  const blur = () => {
    s.running = false;
    s.held.clear();
  };
  window.addEventListener('keydown', down);
  window.addEventListener('keyup', up);
  window.addEventListener('blur', blur);
  return () => {
    stop();
    s.held.clear();
    window.removeEventListener('keydown', down);
    window.removeEventListener('keyup', up);
    window.removeEventListener('blur', blur);
  };
}

/** The founder's state and its frame loop, which runs only while the founder moves. */
function walkerOf() {
  const all = new Set<() => void>();
  const bump: { current?: Bump } = {};
  const s = {
    me: null as Walker | null,
    /** `me` as it was put in the place, till it first moves. */
    put: null as Walker | null,
    ground: null as Walk | null,
    /** `speed`: a rush's own, in place of the walk's; `through`: a walk through a doorway, which nothing cuts short. */
    /** `keyed`: a square's step held keys planned: from where, the keys' way, and the way between the squares' middles. */
    plan: null as {
      path: Spot[];
      then?: () => void;
      speed?: number;
      through?: boolean;
      keyed?: { from: Spot; dir: Spot; way: Spot };
    } | null,
    /** Where the founder gets up to from the chair it sits in. */
    side: null as Spot | null,
    held: new Set<string>(),
    /** The place `ground` is of. */
    where: '',
    /** Gone out of it by a walk through its doorway. */
    out: false,
    running: false,
    frame: 0,
    last: 0,
  };
  const emit = () => {
    // On its way through a doorway it stands nowhere, and put in the place it has not moved from where it last stood.
    if (s.me && s.ground && s.me !== s.put && !s.plan?.through) {
      const { at, facing, seated = false } = s.me;
      whereabouts.stood(s.where, { entry: s.ground.entry, at, facing, seated });
    }
    all.forEach((l) => l());
  };
  /** Where one off free floor (in a chair, or half out of it) gets out to: beside the chair it sat down from, when that is the one it is
   *  in, else the nearest free spot. */
  const outOf = (floor: Floor, at: Spot): Spot =>
    s.side && Math.hypot(s.side[0] - at[0], s.side[1] - at[1]) < 0.6 ? s.side : (freeNear(floor, at) ?? at);
  const stop = () => {
    cancelFrame(s.frame);
    s.frame = 0;
  };
  const tick = (now: number) => {
    s.frame = 0;
    const g = s.ground;
    const m = s.me;
    if (!g || !m) return;
    // Gone through the doorway it stands there: the key that walked it in must not walk it back out while the next place comes up. A
    // walk asked of it (a click) is back in this place.
    if (s.plan && !s.plan.through) s.out = false;
    if (s.out && !s.plan) {
      if (m.moving) s.me = { ...m, moving: false };
      return emit();
    }
    const dt = Math.min(0.1, Math.max(0, (now - s.last) / 1000));
    s.last = now;
    const dirs = [...s.held].map((k) => KEYS[k]);
    const dir: Spot = [dirs.reduce((n, d) => n + d[0], 0), dirs.reduce((n, d) => n + d[1], 0)];
    // Pushed by a key in or by a chair, off free floor, the founder first gets out beside it: out of its chair onto the free square right
    // there one square the way the key points, else (toward the desk, or hemmed in) back out the side it came in by.
    const off = !freeAt(g.floor, m.at);
    if (off && (dir[0] || dir[1]) && !s.plan) {
      const t = m.seated && (m.facing === 'down' ? dir[1] <= 0 : dir[1] >= 0) ? (g.tile ?? 0) : 0;
      const p: Spot = [m.at[0] + Math.sign(dir[0]) * t, m.at[1] + Math.sign(dir[1]) * t];
      const near = t ? nearestTile(g.floor, t, p) : null;
      const out = near && Math.hypot(near[0] - p[0], near[1] - p[1]) < t ? near : null;
      s.plan = { path: [out ?? outOf(g.floor, m.at)] };
    }
    let next: Walker;
    // Square by square, a held key plans the next square whenever the founder stands on one. A second key pressed just after the first
    // (both meant at once) plans that step again while the founder is not yet halfway.
    const set = s.plan?.keyed;
    const cornerNow = !!(dir[0] && dir[1]) && !!set && (set.dir[0] !== dir[0] || set.dir[1] !== dir[1]);
    if (g.tile && set && cornerNow && Math.hypot(m.at[0] - set.from[0], m.at[1] - set.from[1]) < g.tile / 2) s.plan = null;
    const walking = !!s.plan?.path.length || !!s.plan?.through;
    if (g.tile && (dir[0] || dir[1]) && !off && !walking) {
      const to = heldStep({ floor: g.floor, tile: g.tile, at: m.at, dir, along: AHEAD[m.facing] });
      const mid = nearestTile(g.floor, g.tile, m.at);
      const on = mid && Math.hypot(mid[0] - m.at[0], mid[1] - m.at[1]) < 1e-6;
      // Off a square's middle (out of a chair, in by the door), it goes on the way the key says, never back to a square behind it.
      const ahead = (p: Spot) => (p[0] - m.at[0]) * dir[0] + (p[1] - m.at[1]) * dir[1] > 0;
      // It faces the way from the middle of the square it sets off from to the one it goes to, sidling back to a doorway's middle too.
      const keyedTo = (path: Spot[]) => {
        const [x, z] = path[path.length - 1];
        const held = (by: number, i: number) => (by * dir[i] < 0 ? 0 : by);
        return { path, keyed: { from: m.at, dir, way: mid ? ([x - mid[0], z - mid[1]].map(held) as Spot) : dir } };
      };
      if (!on && mid) s.plan = keyedTo(ahead(mid) || !to ? [mid] : to);
      else if (to) s.plan = keyedTo(to);
      else {
        bump.current?.(m.at, dir, founder);
        if (m.moving || m.facing !== facingAlong(dir, m.facing)) s.me = { ...m, facing: facingAlong(dir, m.facing), moving: false };
        emit();
        return;
      }
    }
    // Held keys walk it over free floor, never off a doorway walk.
    const keyed = !g.tile && !s.plan?.through;
    if ((dir[0] || dir[1]) && !off && keyed) {
      s.plan = null;
      const at = step({ floor: g.floor, at: m.at, dir, dist: reach(g.speed, dt, { running: s.running }) });
      const facing = facingAlong(dir, m.facing);
      if (at === m.at) {
        // Against a wall it stands, facing the way held, and looks for a way on each frame the key stays held.
        bump.current?.(m.at, dir, founder);
        if (m.moving || m.facing !== facing) {
          s.me = { ...m, facing, moving: false };
          emit();
        }
        // A bump that starts a walk (in at a door) has asked for the next frame already.
        if (!s.frame) s.frame = requestFrame(tick);
        return;
      }
      next = { at, facing, walked: m.walked + Math.hypot(at[0] - m.at[0], at[1] - m.at[1]), moving: true };
    } else if (s.plan?.path.length) {
      const path = s.plan.path;
      // What a frame's move leaves past a corner goes on along the way: a rush passes several in a frame.
      // A walk with its own speed (a rush) keeps it; the rest run twice as fast while Shift is down, in a house's squares as in the city.
      const run = s.running && !s.plan.through;
      const reached = s.plan.speed ? s.plan.speed * dt : reach(g.speed, dt, { running: run });
      let [at, facing, walked, rest] = [m.at, m.facing, m.walked, reached];
      while (rest > 0 && path.length) {
        const [tx, tz] = path[0];
        const [dx, dz] = [tx - at[0], tz - at[1]];
        const left = Math.hypot(dx, dz);
        // A step held keys planned faces the way between the squares, though it set off a little to one side of its square's middle.
        const way = s.plan.keyed?.way;
        facing = facingAlong(way && (way[0] || way[1]) ? way : [dx, dz], facing);
        const go = Math.min(rest, left);
        if (left <= rest) path.shift();
        at = left <= rest ? [tx, tz] : [at[0] + (dx / left) * go, at[1] + (dz / left) * go];
        [walked, rest] = [walked + go, rest - go];
      }
      next = { at, facing, walked, moving: true };
    } else {
      const then = s.plan?.then;
      s.plan = null;
      // A key still held walks on next frame: one that got the founder up out of a chair. What comes after the walk sees it stopped,
      // and what it changes is not undone here.
      if (m.moving) {
        s.me = { ...m, moving: !!(dir[0] || dir[1]) };
        emit();
      }
      then?.();
      if (s.me?.moving && !s.frame) s.frame = requestFrame(tick);
      return;
    }
    s.me = next;
    emit();
    if (next.moving && !s.frame) s.frame = requestFrame(tick);
  };
  const wake = () => {
    if (s.frame || !s.ground) return;
    s.last = performance.now();
    s.frame = requestFrame(tick);
  };
  /** The way from where the founder is to `to`, out of a chair first; null when there is none. */
  const wayTo = (to: Spot): Spot[] | null => {
    if (!s.ground || !s.me) return null;
    // From a chair, or on the way into or out of one, out to its side first: the chair is not free floor.
    const from = freeAt(s.ground.floor, s.me.at) ? s.me.at : outOf(s.ground.floor, s.me.at);
    const path = s.ground.tile ? squaresTo({ floor: s.ground.floor, tile: s.ground.tile, from, to }) : pathTo(s.ground.floor, from, to);
    return path && (from === s.me.at ? path : [from, ...path]);
  };
  const founder: Founder = {
    go: (to, then) => {
      if (s.plan?.through) return;
      const path = wayTo(to);
      s.plan = path && { path, then };
      wake();
    },
    rush: (to, then) => {
      if (!s.ground || !s.me || s.plan?.through) return;
      const path = wayTo(to);
      // With no way there, it stands there at once, so what comes after still happens.
      if (!path) {
        s.me = { ...s.me, at: nearestFree(s.ground.floor, to) ?? s.me.at, facing: 'up', moving: false, seated: false };
        emit();
        return then?.();
      }
      s.plan = { path, then, speed: rushSpeed(lengthOf(s.me.at, path), s.ground.speed, RUSH_S) };
      wake();
    },
    through: (path, then) => {
      const out = () => {
        s.out = true;
        then();
      };
      s.plan = { path: [...path], then: out, through: true };
      wake();
    },
    turn: (facing) => {
      if (!s.me || s.me.moving || s.me.seated) return;
      s.me = { ...s.me, facing };
      emit();
    },
    hop: () => {
      if (!s.me || s.me.moving || s.me.seated) return;
      s.me = { ...s.me, facing: 'down', hop: Date.now() };
      emit();
    },
    sit: (seat, left, facing) => {
      if (s.plan?.through || (s.me?.seated && s.me.at[0] === seat[0] && s.me.at[1] === seat[1])) return;
      // In from the nearer side: `left`, or the same distance on the chair's right when that is free floor and closer.
      const right: Spot = [2 * seat[0] - left[0], left[1]];
      const me = s.me?.at;
      const far = (p: Spot) => (me ? Math.hypot(p[0] - me[0], p[1] - me[1]) : 0);
      const side = s.ground && freeAt(s.ground.floor, right) && far(right) < far(left) ? right : left;
      const into = () => {
        // From here on, a walk out of the chair goes back out this side.
        s.side = side;
        s.plan = {
          // From the square it stopped on, beside the chair and into it.
          path: [side, seat],
          then: () => {
            if (!s.me) return;
            // A key held since it pushed the founder in does not get it straight up: a new press does.
            s.held.clear();
            s.me = { ...s.me, facing, seated: true };
            emit();
          },
        };
        wake();
      };
      // Already beside it (a key pushed it into the chair), it goes straight in: a walk there would wait for the key to be let go.
      if (far(side) < 1e-6) into();
      else founder.go(side, into);
    },
    get: () => s.me,
    subscribe: (l) => {
      all.add(l);
      return () => void all.delete(l);
    },
  };
  /** Puts the founder on `ground` in `where`: it stays where it stands when the place is only laid out again, else starts in it (startIn, or at the entry);
   *  a click's walk goes on only over the same floor. Returns what to do when it leaves. */
  const place = (ground: Walk | null, where: string) => {
    const was = s.ground && s.where === where ? s.ground : null;
    s.ground = ground;
    s.where = where;
    if (!was) s.out = false;
    if (!ground) {
      stop();
      s.held.clear();
      s.plan = null;
      return undefined;
    }
    // A walk through a doorway goes on over the place laid out again: it never was on its floor.
    const through = !!was && !!s.plan?.through;
    if (!was || (!sameFloor(was.floor, ground.floor) && !through)) s.plan = null;
    // The room laid out again (another team size) may have put furniture where the founder stood; on the same floor it stays, seated or
    // on its way into or out of a chair.
    const same = through || (was && sameFloor(was.floor, ground.floor));
    // One that has not moved yet starts again: a city still missing a cluster's buildings may have had no such spot.
    const start = was && (same || s.me !== s.put) ? null : startIn(where, ground);
    const stays = !start && was ? s.me : null;
    let me = start ?? stays ?? standing(ground.entry);
    const inChair = me.seated && sameSpot(ground.seat, me.at);
    if (me.seated && !same && !inChair) me = { ...me, seated: false };
    // Its start may be off free floor (in a doorway), where it walks out from.
    const atStart = sameSpot(ground.outOf ?? ground.entry, me.at);
    if (!same && !inChair && !atStart) {
      const at = within(ground.floor, me.at);
      me = { ...me, at: freeAt(ground.floor, at) ? at : (freeNear(ground.floor, at) ?? ground.entry) };
    }
    if (!same) s.side = null;
    s.me = me;
    if (!stays) s.put = me;
    // Staying in a place laid out anew is standing there.
    else if (!same) s.put = null;
    emit();
    // Gone out through the doorway, it stands past the front wall, not in the place.
    return () => {
      if (s.out) whereabouts.left(where);
    };
  };
  const listen = () => listenKeys(s, { wake, stop });
  const onBump = (f?: Bump) => {
    bump.current = f;
  };
  return { founder, place, listen, onBump };
}

/** Where held keys push the founder into something, and which way. */
type Bump = (at: Spot, dir: Spot, founder: Founder) => void;

/** The founder in `where` (the city, or a house's key) on `ground`; none while `ground` is null. `onBump` hears where held keys push into
 *  something. */
export function useWalker(ground: Walk | null, where: string, onBump?: Bump): Founder {
  const [w] = useState(walkerOf);
  useEffect(() => w.onBump(onBump));
  useEffect(() => w.place(ground, where), [w, ground, where]);
  useEffect(() => w.listen(), [w]);
  return w.founder;
}

/** What `pick` makes of the founder's place, drawn again only when that changes: keep it a string, a number, a boolean or null. */
export function useFounder<T extends string | number | boolean | null>(f: Founder, pick: (me: Walker | null) => T): T {
  return useSyncExternalStore(f.subscribe, () => pick(f.get()));
}

/** How high its chair's seat is, in metres. */
const SEAT = 0.25;

/** The founder's box on the picture standing at (x, z) on `ground`. */
export const founderBox = (ground: Ground, at: Spot): Box => boxOn(ground, STANDING.sheet, at);

/** The founder as drawn with the people (spritePass.ts), in the frame for its facing and stride, `look` picked; none while it is nowhere. */
export function founderSprite(me: Walker | null, ground: Ground, look: AgentLook): Sprite | null {
  if (!me) return null;
  const pose = founderPose(look, me.facing, me.moving ? Math.floor(me.walked / ground.stride) : 0);
  const sit = me.seated ? { chair: MY_CHAIR, head: founderHead(look), seat: SEAT, down: me.facing === 'down' } : undefined;
  return { ...walkerSprite('founder', ground, { ...pose, at: me.at, sit, see: true }), look, hop: me.hop, hops: 1 };
}

/** `text` under the founder's feet, as each agent's name is: 11 pixels on screen at `scale`. */
export function FounderName({ founder, ground, text, scale }: { founder: Founder; ground: Ground; text: string; scale: number }) {
  return (
    <AtFeet ground={() => ground} at={() => founder.get()?.at ?? null} follow={founder.subscribe}>
      <WalkerName text={text} size={11 / scale} halo={2.5 / scale} />
    </AtFeet>
  );
}
