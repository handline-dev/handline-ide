// The agents' figure: one person in five poses, each from the front, the side (facing right; mirrored for left) and the back, a sheet
// each in public/town/agents/ (made by tools/sprites/gen.py), a frame a cell, left to right.
import type { Sheet } from '#src/town/look.ts';

export type PoseName = 'walk' | 'sit' | 'type' | 'drink' | 'sofa';
export type View = 'front' | 'side' | 'back';
export type Facing = 'down' | 'up' | 'left' | 'right';
/** Each facing's way on the floor, (x, z). */
export const AHEAD: Record<Facing, [number, number]> = { down: [0, 1], up: [0, -1], left: [-1, 0], right: [1, 0] };

const CELL = [48, 80] as const;
/** The figure standing, head to soles, in sheet pixels. */
export const FIGURE_TALL = 53;
/** The row of a front cell at a desk's far edge: the hands layer reaches over it onto the desk top. */
export const DESK_EDGE = 60;
const FRAMES: Record<PoseName, number> = { walk: 8, sit: 4, type: 4, drink: 6, sofa: 4 };
/** How long a frame of a pose shows, in ms; a walk steps with the distance walked instead, and a sitter, whose frames are all alike,
 *  holds the first. */
const FRAME_MS: Record<PoseName, number> = { walk: 0, sit: 0, type: 140, drink: 320, sofa: 0 };
/** The top of the head in a cell, in sheet pixels. */
const HEAD_TOP: Record<PoseName, number> = { walk: 26, sit: 30, type: 30, drink: 23, sofa: 30 };
/** Metres walked per frame of the walk: its eight frames are two steps. */
const WALK_STEP = 0.08;
const VIEW: Record<Facing, View> = { down: 'front', up: 'back', left: 'side', right: 'side' };

const sheetOf = (name: string, n: number): Sheet => ({
  url: `${import.meta.env.BASE_URL}town/agents/${name}.png`,
  cell: CELL,
  size: [CELL[0] * n, CELL[1]],
  tall: FIGURE_TALL,
});

/** A pose as drawn: its sheet, how many frames it steps through and how fast (none: it holds `col`), and whether it is mirrored. */
export type Posed = { sheet: Sheet; frames?: { n: number; ms: number }; col: number; flip: boolean };

/** `pose` seen from `view`, stepping through its frames; `over` its layer drawn over the desk (the typing hands from the front). */
export function posed(pose: Exclude<PoseName, 'walk'>, view: View, { over = false } = {}): Posed {
  const n = FRAMES[pose];
  const sheet = sheetOf(`${pose}-${view}${over ? '-over' : ''}`, n);
  const ms = FRAME_MS[pose];
  return { sheet, ...(ms > 0 && { frames: { n, ms } }), col: 0, flip: false };
}

/** The walk's sheets, one a view. */
export const WALK_URLS = (['front', 'side', 'back'] as const).map((view) => sheetOf(`walk-${view}`, FRAMES.walk).url);

/** Standing still, facing the camera. */
export const STANDING: Posed = { sheet: sheetOf('walk-front', FRAMES.walk), col: 0, flip: false };

/** The walk's frame for a facing and the metres walked. */
export function walking(facing: Facing, walked: number): Posed {
  const n = FRAMES.walk;
  const col = ((Math.floor(walked / WALK_STEP) % n) + n) % n;
  return { sheet: sheetOf(`walk-${VIEW[facing]}`, n), col, flip: facing === 'left' };
}

/** How far the head's top stands over the feet in `pose`, in sheet pixels. */
export const headOver = (pose: PoseName) => CELL[1] - 1 - HEAD_TOP[pose];

/** The figure's columns in a cell, in sheet pixels, measured on the sheets. */
export const SPAN = [10, 37] as const;
