// What hides a person drawn on the graphics card (spritePass.ts): what each of the room's objects is, beside its drawing's ids and depths
// (live.ts info); and each person's rule for which of the room's pixels stand in front of it.
import type { AgentLook } from '@handline/client';
import type { Shadow } from '#src/town/gl.ts';
import type { Meta } from '#src/town/scene3d.ts';
import { DOOR, WALLS } from '#src/town/room.ts';
import { FLAT } from '#src/town/people.ts';
import type { Box } from '#src/town/people.ts';
import { CHEER_MS } from '#src/town/cheers.ts';

/** An object's kind, as bits of its flags. */
export const IS = { flat: 1, door: 2, wall: 4 } as const;
/** What a walker never hides behind: the floor, and a door it walks through (door.tsx swings it out of the picture). */
export const UNDER = IS.flat | IS.door;
/** How many objects a row of the flags holds. */
export const FLAGS_W = 1024;

/** Per object id its flags and tag number (`flags`, RGBA rows FLAGS_W wide), and the tags' numbers. */
export type Flags = { flags: Uint8Array; tags: ReadonlyMap<string, number> };

/** Each object's flags (R: IS bits) and tag number (G high, B low byte; 0 none), and the tags' numbers, from 1. */
export function flagsOf(meta: readonly Meta[]): { flags: Uint8Array; tags: Map<string, number> } {
  const tags = new Map<string, number>();
  const flags = new Uint8Array(FLAGS_W * Math.max(1, Math.ceil(meta.length / FLAGS_W)) * 4);
  meta.forEach((m, k) => {
    let n = 0;
    if (m.tag) {
      n = tags.get(m.tag) ?? tags.size + 1;
      tags.set(m.tag, n);
    }
    const bits = (FLAT.has(m.kind) ? IS.flat : 0) | (m.tag?.split(':')[0] === DOOR ? IS.door : 0) | (m.part === WALLS ? IS.wall : 0);
    flags.set([bits, (n >> 8) & 255, n & 255, 255], k * 4);
  });
  return { flags, tags };
}

/** Which of the room's pixels hide a person: one not `skip`ped (IS bits) whose tag is `tag`, or nearer than `a + b * row` metres, plus the
 *  room's own depth at picture pixel `probe` when given; never its own seat, tagged `seat`, which it sits on and in front of. `see`: a
 *  wall hiding it is see-through. */
export type Rule = { a: number; b: number; probe?: [number, number]; tag?: string; seat?: string; skip?: number; see?: boolean };

/** Hidden only by `tag`. */
export const onlyBy = (tag: string): Rule => ({ a: -1e9, b: 0, tag });

/** How far from the camera one standing upright at (x, z) is at each picture row, less `less`: a row higher up is a point higher on its
 *  body, which the camera looking down sees nearer. A chair's back just behind someone is nearer than their waist but farther than their
 *  head, and covers neither. */
export function byRow({
  toPixel,
  depthOf,
  at: [x, z],
  less = 0,
}: {
  toPixel: (x: number, y: number, z: number) => [number, number];
  depthOf: (x: number, y: number, z: number) => number;
  at: [number, number];
  less?: number;
}): Pick<Rule, 'a' | 'b'> {
  const [[, feet], [, metre]] = [toPixel(x, 0, z), toPixel(x, 1, z)];
  const [low, high] = [depthOf(x, 0, z), depthOf(x, 1, z)];
  const b = (low - high) / (feet - metre);
  return { a: low - b * feet - less, b };
}

/** A person drawn: cell `cell` (sheet pixels) of the sheet at `url` in `box` (picture pixels), mirrored when `flip`, only its top `shown`
 *  picture rows, hopping from `hop` (ms, Date.now) for a cheer or a click on the founder, hidden by the room as `rule` says (never, without one). `frames`: the cell
 *  steps right through `n` cells, one each `ms`, from `phase` ms in; with `idle`, once now and then (spritePass.ts frameAt). */
export type Sprite = {
  key: string;
  url: string;
  /** A sheet with the same cells, drawn while the one at `url` loads. */
  until?: string;
  /** A person's: the look wearing its sheet (dress.ts). */
  look?: AgentLook;
  cell: Box;
  box: Box;
  shown?: number;
  flip?: boolean;
  hop?: number;
  /** How many rounds it hops for: a cheer's three, without. */
  hops?: number;
  rule?: Rule;
  frames?: { n: number; ms: number; phase: number; idle?: number };
  /** A light on it from its middle out (`cx`, `cy`, `rx`, `ry`, in picture pixels), fading in steps. */
  glow?: Shadow;
  /** Where it stands on the floor (x, z metres), for the lights after dark on it. */
  at?: readonly [number, number];
  /** Seen from the back: the lights before it (its screen) fall on the side turned away from the camera. */
  back?: boolean;
  /** What its colours are multiplied by, a little over 1 at most: the dark and the lights where it stands (nightLight.ts). */
  dark?: readonly [number, number, number];
};

/** How many rounds of hops a cheer is. */
const CHEER_ROUNDS = 3;
/** How long `rounds` rounds of hops take, in ms. */
export const hopsLast = (rounds = CHEER_ROUNDS) => (rounds * CHEER_MS) / CHEER_ROUNDS;

/** How far up a hopping person is, in picture pixels, `ms` into its hops: `rounds` times (a cheer's three) two hops of 4 in each round's
 *  first 60%. */
export function hopAt(ms: number, rounds = CHEER_ROUNDS): number {
  if (!(ms >= 0) || ms >= hopsLast(rounds)) return 0;
  const t = (ms / hopsLast(1)) % 1;
  const ease = (u: number) => 1 - (1 - u) * (1 - u);
  if (t >= 0.6) return 0;
  const u = (t % 0.3) / 0.15;
  return -4 * (u < 1 ? ease(u) : 1 - ease(u - 1)) || 0;
}
