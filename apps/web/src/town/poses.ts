// The agents' figures: each look's poses, each seen from the front, the side (facing right; mirrored for left) or the back, a sheet each,
// a frame a cell, left to right, put together from the shared body and the look's head (dress.ts); and the founder's own figure.
import type { AgentLook } from '@handline/client';
import type { Sheet } from '#src/town/look.ts';
import { OWN_URL } from '#src/town/dress.ts';
import { BEAT_MS, stillWanted } from '#src/town/monitors.tsx';
import { FIGURES, KIND_FIGURES, OWN, headOf } from '@handline/app-core/look';

export type PoseName = 'walk' | 'sit' | 'type' | 'sip' | 'chair' | 'sofa';
export type View = 'front' | 'side' | 'back';
export type Facing = 'down' | 'up' | 'left' | 'right';
/** The way one walking along (dx, dz) faces, `was` when it goes nowhere. Corner to corner it shows its side, as nothing is drawn of it
 *  facing a corner: a hair's rounding of the two parts does not turn it. */
export const facingAlong = ([dx, dz]: readonly [number, number], was: Facing): Facing => {
  if (dx && Math.abs(dx) * (1 + 1e-6) >= Math.abs(dz)) return dx < 0 ? 'left' : 'right';
  return dz < 0 ? 'up' : dz > 0 ? 'down' : was;
};
/** Each facing's way on the floor, (x, z). */
export const AHEAD: Record<Facing, [number, number]> = { down: [0, 1], up: [0, -1], left: [-1, 0], right: [1, 0] };

const CELL = [48, 80] as const;
/** The figure standing, head to soles, in sheet pixels: the founder's too, so every person is drawn one picture pixel to a pixel of its art. */
export const FIGURE_TALL = 61;
/** The row of a front cell at a desk's far edge: the desk hides what is under it. */
export const DESK_EDGE = 58;
/** Each pose's frames: the walk's standing, left foot, standing, right foot; a sip's, also on a chair, mug held, then lifted; typing's,
 *  at rest, left hand up, at rest, right hand up (taps.ts). */
const FRAMES: Record<PoseName, number> = { walk: 4, sit: 1, type: 4, sip: 4, chair: 4, sofa: 1 };
/** How long a frame of a pose shows, in ms; a walk steps with the distance walked instead, and a pose of one frame holds it. Typing keeps
 *  the screens' beat, so the office is drawn again on one beat for both. */
const FRAME_MS: Partial<Record<PoseName, number>> = { sip: 320, chair: 320, type: BEAT_MS };
/** About how long a pose that plays now and then holds its first frame between plays, in ms: a sip of coffee, at random within it, and
 *  a pause in typing. */
const IDLE_MS: Partial<Record<PoseName, number>> = { sip: 20_000, chair: 20_000, type: 6 * BEAT_MS };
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

/** `pose` seen from `view`, stepping through its frames, or holding its first when the viewer asks for less motion. */
export function posed(pose: Exclude<PoseName, 'walk'>, view: View): Posed {
  const n = FRAMES[pose];
  const name = `${pose}-${view}`;
  const ms = stillWanted() ? undefined : FRAME_MS[pose];
  const idle = IDLE_MS[pose];
  return { name, sheet: sheetOf(name, n), ...(ms && { frames: { n, ms, ...(idle && { idle }) } }), col: 0, flip: false };
}

/** The walk's sheets, one a view. */
export const WALK_URLS = (['front', 'side', 'back'] as const).map((view) => sheetOf(`walk-${view}`, FRAMES.walk).url);

/** Standing still, facing the camera. */
export const STANDING: Posed = { name: 'walk-front', sheet: sheetOf('walk-front', FRAMES.walk), col: 0, flip: false };

/** The walk's frame for a facing and the metres walked; with a paper in hand when `holding` one, which the body hides from behind. */
export function walking(facing: Facing, walked: number, holding?: 'paper'): Posed {
  const n = FRAMES.walk;
  const col = ((Math.floor(walked / WALK_STEP) % n) + n) % n;
  const view = VIEW[facing];
  const name = `${holding && view !== 'back' ? 'carry' : 'walk'}-${view}`;
  return { name, sheet: sheetOf(name, n), col, flip: facing === 'left' };
}

/** The founder's own sheet: for each facing (right is left mirrored), its first of standing, left foot, right foot. */
const OWN_SHEET: Sheet = { url: OWN_URL, cell: CELL, size: [CELL[0] * 9, CELL[1]], tall: FIGURE_TALL };
const OWN_COL: Record<Facing, number> = { down: 0, up: 3, left: 6, right: 6 };
const OWN_WALK = [0, 1, 0, 2] as const;
/** The row its head starts on, facing away. */
const OWN_TOP = 20;

/** The founder in look `look`, `step` frames into its walk (0: standing). */
export function founderPose(look: AgentLook, facing: Facing, step: number): Pick<Posed, 'sheet' | 'col' | 'flip'> {
  if (look.head === OWN.head) return { sheet: OWN_SHEET, col: OWN_COL[facing] + OWN_WALK[step % 4], flip: facing === 'right' };
  return { sheet: sheetOf(`walk-${VIEW[facing]}`, FRAMES.walk), col: step % FRAMES.walk, flip: facing === 'left' };
}

/** How far down its cell the head of the founder in look `look` starts, facing away, whatever it wears on it, as a part of the cell. */
export const founderHead = (look: AgentLook): number =>
  (look.head === OWN.head ? OWN_TOP : figureOf({ name: 'walk-back', flip: false }, { ...look, kind: undefined }).top) / CELL[1];

/** How far over a desk's far edge the top of a front walking cell stands for its body to be where one sitting across that desk has its,
 *  in sheet pixels. */
export const OVER_DESK = DESK_EDGE - figureOf({ name: 'sit-front', flip: false }).top + figureOf({ name: 'walk-front', flip: false }).top;

/** Where look `look`'s figure is in `pose`'s first frame, in sheet pixels: its top row and its columns from `left` to before `right`, as
 *  drawn (mirrored when the pose is). Without a look, the middle look's top: where any look's body is placed from. */
export function figureOf({ name, flip }: Pick<Posed, 'name' | 'flip'>, look?: AgentLook): { top: number; left: number; right: number } {
  const all = FIGURES[name];
  if (!all?.length) throw new Error(`no agents' sheet ${name}`);
  const own =
    look === undefined ? ([[...all.map((f) => f[0])].sort((a, b) => a - b)[all.length >> 1], 0, CELL[0]] as const) : all[headOf(look)];
  const worn = KIND_FIGURES[name]?.[look?.kind ?? ''] ?? own;
  const [top, l, r] = [Math.min(own[0], worn[0]), Math.min(own[1], worn[1]), Math.max(own[2], worn[2])];
  return flip ? { top, left: CELL[0] - r, right: CELL[0] - l } : { top, left: l, right: r };
}

/** How far the head's top stands over the feet in `pose`, in sheet pixels: look `look`'s, or the middle look's. */
export const headOver = (pose: Pick<Posed, 'name' | 'flip'>, look?: AgentLook) => CELL[1] - 1 - figureOf(pose, look).top;
