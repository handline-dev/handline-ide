// An office laid out and drawn away from the page (office.worker.ts runs it): the room fitted to who is in it and its scene built once per
// layout, then a drawing from each place the camera stops at, handed over as pictures and plain data; office.ts makes the rest from them.
import { onSquares } from '#src/town/ground.ts';
import { yardOf } from '#src/town/yard.ts';
import type { House } from '#src/town/model.ts';
import { castOf, type Box, type Cast } from '#src/town/people.ts';
import { flagsOf } from '#src/town/cover.ts';
import { tagsOf, topsOf } from '#src/town/projected.ts';
import { DOOR, inFront, SQUARE, type Room } from '#src/town/room.ts';
import { squaresOf, type Floor } from '#src/town/walk.ts';
import { fittedRoom, type Density } from '#src/town/fit.ts';
import { footprints, type Seen } from '#src/town/scene3d.ts';
import { liveOf, rendererOf, type Live } from '#src/town/live.ts';
import { viewOf, type View } from '#src/town/view.ts';
import { leavesOf } from '#src/town/swing.ts';
import type { Stage } from '#src/town/crowd.ts';
import { doorOf, seatsOf } from '#src/town/moves.ts';
import { litOf, type Screen } from '#src/town/monitors.tsx';
import { SCREEN_LIT } from '#src/town/furniture.ts';
import { highestOn, touches } from '#src/town/officeShape.ts';

/** What an office is drawn from: `dark`, the keys, comma-joined, whose screens stay dark till they sit. */
export type Input = { house: House; dark: string; density: Density; layout: number };
/** The door turned `angle` radians open, toward the viewer when `out`; null, shut. */
export type Swing = { angle: number; out: boolean } | null;

/** How far apart the camera's places across the room are, in metres. The camera stands across from the founder: the room is drawn
 *  again from the nearest place as the founder walks past each, and leans between them (pan.ts). */
export const STOP = 1;

/** What of the room the page needs to place the camera: its size, its grounds and the camera's range, for viewOf. */
export type Frame = Pick<Room, 'w' | 'd' | 'wallH' | 'yard' | 'eyes' | 'pitch' | 'distance' | 'personPx' | 'entry'>;

/** What stays the same wherever the camera stands. `start`: the place across from the door, `last` the farthest; `highest`: the top of
 *  what stands highest on the room, in picture rows, the same from every place. */
export type Plan = {
  start: number;
  last: number;
  frame: Frame;
  floor: Floor;
  stage: Stage;
  highest: number;
  flags: Uint8Array;
  tags: Map<string, number>;
};

/** The drawing from one place: the room, the front wall and the room's ids and depths as pictures; the people placed on it; each tagged
 *  thing's box; the wall's topmost row per column (`top`) and whether a seated person reaches into it; the moving screens' atlas. */
export type Shot = {
  eye: number;
  room: ImageBitmap;
  wall: ImageBitmap;
  id: ImageBitmap;
  depth: ImageBitmap;
  cast: Cast;
  boxes: Map<string, Box>;
  door: Box | null;
  top: Int32Array;
  people: boolean;
  screens: Screen[];
  atlas: ImageBitmap;
};

let renderer: ReturnType<typeof rendererOf> | null = null;

/** The office for `input`, laid out now; `shot` draws it from a place, `wall` the front wall again from there with the door as `turn`
 *  last set it. */
export function officeOf({ house, dark, density, layout }: Input) {
  const fitted = yardOf(fittedRoom({ house, dark: new Set(dark ? dark.split(',') : []), density, layout }));
  // The founder walks round the walls and the furniture, as the people do, and round whoever stands, each on a square.
  const { room, solid } = onSquares(fitted, footprints(fitted.blocks), SQUARE);
  const floor = squaresOf({ w: room.w, d: room.d, solid, tile: SQUARE });
  const stage: Stage = { seats: seatsOf(room, floor), door: doorOf(room), floor, people: room.people, layout: `${room.w} ${layout}` };
  // Hinged by the corner, it opens into the room, away from the viewer.
  const leaves = leavesOf(room.blocks, DOOR, 'right');
  const last = Math.round(room.w / STOP);
  const clamp = (stop: number) => Math.max(0, Math.min(last, stop));
  // One picture size from every place, so the drawing is drawn again into the same buffers.
  const range: Room = { ...fitted, eyes: [0, fitted.w] };
  const size = viewOf(range);
  const wallBlocks = range.blocks.filter(inFront);
  renderer ??= rendererOf(size.w, size.h, new OffscreenCanvas(size.w, size.h));
  const inside = liveOf({ renderer, room: { ...range, blocks: range.blocks.filter((b) => !inFront(b)) }, view: size, show: false });
  const front: Live = liveOf({
    renderer,
    room: { ...range, blocks: wallBlocks },
    view: size,
    show: false,
    doors: leaves ? [{ tag: DOOR, leaves }] : [],
  });
  front.join(inside.under);
  const { flags, tags } = flagsOf(inside.meta);
  const plan: Plan = {
    start: clamp(Math.round(room.entry[0] / STOP)),
    last,
    frame: {
      w: range.w,
      d: range.d,
      wallH: range.wallH,
      yard: range.yard,
      eyes: range.eyes,
      pitch: range.pitch,
      distance: range.distance,
      personPx: range.personPx,
      entry: range.entry,
    },
    floor,
    stage,
    highest: highestOn(size.toPixel, room),
    flags,
    tags,
  };
  let seen: View | null = null;
  const wall = () => {
    front.draw(seen!);
    return front.bitmap();
  };
  /** The drawing from place `stop`: the front wall drawn joining the room's side walls under it with no line. */
  const shot = (stop: number): Shot => {
    const eye = Math.min(room.w, clamp(stop) * STOP);
    seen = viewOf({ ...range, eye });
    inside.draw(seen);
    const picture = inside.bitmap();
    const { id, depth } = inside.packed();
    const drawn = { ...seen, meta: inside.meta, solid } satisfies Seen;
    const cast = castOf(drawn, room);
    const top = topsOf({ blocks: wallBlocks, toPixel: seen.toPixel, w: seen.w, h: seen.h });
    const all = tagsOf(room.blocks, drawn);
    const { screens, atlas } = litOf(all, { id, depth, flags, tags }, SCREEN_LIT);
    return {
      eye,
      room: picture,
      wall: wall(),
      id,
      depth,
      cast,
      boxes: new Map([...all].map(([tag, { box }]) => [tag, box])),
      door: tagsOf(wallBlocks, drawn).get(DOOR)?.box ?? null,
      top,
      people: cast.figures.some((f) => touches(top, f.box)),
      screens,
      atlas: atlas.transferToImageBitmap(),
    };
  };
  return {
    plan,
    clamp,
    shot,
    turn: (to: Swing) => front.swing(to && { tag: DOOR, ...to }),
    wall: () => (seen ? wall() : null),
    dispose: () => {
      inside.dispose();
      front.dispose();
    },
  };
}

export type Work = ReturnType<typeof officeOf>;
