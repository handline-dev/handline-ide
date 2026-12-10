// The agents' figures: each look's poses, each seen from the front, the side (facing right; mirrored for left) or the back, a sheet each,
// a frame a cell, left to right, put together from the shared body and the look's head (dress.ts).
import type { AgentLook } from '@handline/client';
import type { Sheet } from '#src/town/look.ts';
import { FIGURES } from '#src/town/figures.gen.ts';
import { headOf } from '#src/town/sheet.ts';

export type PoseName = 'walk' | 'sit' | 'type' | 'sip' | 'chair' | 'sofa';
export type View = 'front' | 'side' | 'back';
export type Facing = 'down' | 'up' | 'left' | 'right';
/** Each facing's way on the floor, (x, z). */
export const AHEAD: Record<Facing, [number, number]> = { down: [0, 1], up: [0, -1], left: [-1, 0], right: [1, 0] };

const CELL = [48, 80] as const;
/** The figure standing, head to soles, in sheet pixels: the founder's too, so every person is drawn one picture pixel to a pixel of its art. */
export const FIGURE_TALL = 61;
/** The row of a front cell at a desk's far edge: the desk hides what is under it. */
export const DESK_EDGE = 58;
/** Each pose's frames: the walk's standing, left foot, standing, right foot; a sip's, also on a chair, mug held, then lifted. */
const FRAMES: Record<PoseName, number> = { walk: 4, sit: 1, type: 1, sip: 4, chair: 4, sofa: 1 };
/** How long a frame of a pose shows, in ms; a walk steps with the distance walked instead, and a pose of one frame holds it. */
const FRAME_MS: Partial<Record<PoseName, number>> = { sip: 320, chair: 320 };
/** About how long a pose that plays now and then holds its first frame between plays, in ms: a sip of coffee, at random within it. */
const IDLE_MS: Partial<Record<PoseName, number>> = { sip: 20_000, chair: 20_000 };
/** Metres walked per frame of the walk: its four frames are two steps. */
const WALK_STEP = 0.16;
const VIEW: Record<Facing, View> = { down: 'front', up: 'back', left: 'side', right: 'side' };

const sheetOf = (name: string, n: number): Sheet => ({
  url: `${import.meta.env.BASE_URL}town/agents/${name}.png`,
  cell: CELL,
  size: [CELL[0] * n, CELL[1]],
  tall: FIGURE_TALL,
});

/** A pose as drawn: its sheet (`name`, as figures.gen.ts keys it), how many frames it steps through and how fast (none: it holds `col`),
 *  `idle` when it plays them once now and then (spritePass.ts frameAt), and whether it is mirrored. */
export type Posed = { name: string; sheet: Sheet; frames?: { n: number; ms: number; idle?: number }; col: number; flip: boolean };

/** `pose` seen from `view`, stepping through its frames. */
export function posed(pose: Exclude<PoseName, 'walk'>, view: View): Posed {
  const n = FRAMES[pose];
  const name = `${pose}-${view}`;
  const ms = FRAME_MS[pose];
  const idle = IDLE_MS[pose];
  return { name, sheet: sheetOf(name, n), ...(ms && { frames: { n, ms, ...(idle && { idle }) } }), col: 0, flip: false };
}

/** The walk's sheets, one a view. */
export const WALK_URLS = (['front', 'side', 'back'] as const).map((view) => sheetOf(`walk-${view}`, FRAMES.walk).url);

/** Standing still, facing the camera. */
export const STANDING: Posed = { name: 'walk-front', sheet: sheetOf('walk-front', FRAMES.walk), col: 0, flip: false };

/** The walk's frame for a facing and the metres walked. */
export function walking(facing: Facing, walked: number): Posed {
  const n = FRAMES.walk;
  const col = ((Math.floor(walked / WALK_STEP) % n) + n) % n;
  const name = `walk-${VIEW[facing]}`;
  return { name, sheet: sheetOf(name, n), col, flip: facing === 'left' };
}

/** Where look `look`'s figure is in `pose`'s first frame, in sheet pixels: its top row and its columns from `left` to before `right`, as
 *  drawn (mirrored when the pose is). Without a look, the middle look's top: where any look's body is placed from. */
export function figureOf({ name, flip }: Pick<Posed, 'name' | 'flip'>, look?: AgentLook): { top: number; left: number; right: number } {
  const all = FIGURES[name];
  if (!all?.length) throw new Error(`no agents' sheet ${name}`);
  const [top, l, r] =
    look === undefined ? [[...all.map((f) => f[0])].sort((a, b) => a - b)[all.length >> 1], 0, CELL[0]] : all[headOf(look)];
  return flip ? { top, left: CELL[0] - r, right: CELL[0] - l } : { top, left: l, right: r };
}

/** How far the head's top stands over the feet in `pose`, in sheet pixels: look `look`'s, or the middle look's. */
export const headOver = (pose: Pick<Posed, 'name' | 'flip'>, look?: AgentLook) => CELL[1] - 1 - figureOf(pose, look).top;
