// An office's drawing (Inside.tsx shows it): the room without its front wall, which the people are drawn into, and the front wall with
// its door as a picture of its own laid over them, see-through while a person touches it. Drawn by the graphics card (live.ts) when what it shows changes or the camera, across from the
// founder, passes another place, and kept no longer.
import { useEffect, useMemo, useState } from 'react';
import type { WebGLRenderer } from 'three';
import type { Ground } from '#src/town/founder.tsx';
import { groundOf, onSquares } from '#src/town/ground.ts';
import { yardOf } from '#src/town/yard.ts';
import type { House } from '#src/town/model.ts';
import { boxOf, castOf, type Box, type Cast } from '#src/town/people.ts';
import { DOOR, inFront, SQUARE, WALLS, type Room } from '#src/town/room.ts';
import { nearestTile, squaresOf, type Floor } from '#src/town/walk.ts';
import { fittedRoom } from '#src/town/fit.ts';
import type { Density } from '#src/town/fit.ts';
import { footprints, type Meta, type Seen } from '#src/town/scene3d.ts';
import { liveOf, rendererOf, type Live } from '#src/town/live.ts';
import { viewOf } from '#src/town/view.ts';
import type { Picture } from '#src/town/shade.ts';
import { leavesOf, type Leaves } from '#src/town/door.tsx';
import type { Stage } from '#src/town/crowd.ts';
import { doorOf, seatsOf } from '#src/town/moves.ts';
import { screensOf, type Screen } from '#src/town/monitors.tsx';
import type { Lean } from '#src/town/pan.ts';

let renderer: WebGLRenderer | null = null;

/** The front wall's picture: its image, its pixels (the door swings out of them), the door's box, and for each pixel column the wall's
 *  topmost row (the picture's height where the wall is not); `people` when a seated person reaches into it. */
export type Front = { url: string; pic: Picture; door: Box | null; top: Int32Array; people: boolean };
/** `stage`: who sits where, for the people's walks (crowd.ts); `screens`: the working agents' screens, which move. */
export type Drawn = {
  url: string;
  w: number;
  h: number;
  cast: Cast;
  ground: Ground;
  front: Front;
  leaves: Leaves | null;
  stage: Stage;
  screens: Screen[];
  /** Where the camera stood across the room, and how the picture leans as it moves on from there (pan.ts). */
  lean: Lean;
};

/** What a drawing shows: its decisions, each person's name and state, and whose screen stays dark, so a poll that changes nothing draws
 *  nothing. */
const sigOf = (house: House, dark: string, density: Density, layout: number) =>
  [
    house.key,
    density,
    layout,
    house.decisions.length,
    ...house.people.map((p) => `${p.key}:${p.name}:${p.activity}:${p.queue}:${p.cached}`),
    dark,
  ].join(' ');

/** How far apart the camera's places across the room are, in metres. The camera stands across from the founder: the room is drawn
 *  again from the nearest place as the founder walks past each, and leans between them (pan.ts). */
const STOP = 1;

/** An office laid out: whatever stays the same wherever the camera stands, and its drawing `at` a place, drawn when asked for. */
export type Office = {
  /** The place across from the door, where the camera stands before the founder is in. */
  start: number;
  stopOf: (x: number) => number;
  at: (stop: number) => Drawn;
  dispose: () => void;
};

/** The office for what `house` shows: laid out again only when that changes, not on each poll. `dark`: the keys, comma-joined, whose
 *  screens stay dark till they sit. */
export function useOffice(house: House, dark = '', density: Density = 'roomy', layout = 0): Office {
  const sig = sigOf(house, dark, density, layout);
  const lay = () => ({ sig, layout, room: yardOf(fittedRoom(house, new Set(dark ? dark.split(',') : []), density, layout)) });
  const [laid, setLaid] = useState(lay);
  if (laid.sig !== sig) setLaid(lay());
  const office = useMemo(() => officeOf(laid), [laid]);
  useEffect(() => office.dispose, [office]);
  return office;
}

const urlOf = (pic: Picture) => {
  const canvas = document.createElement('canvas');
  [canvas.width, canvas.height] = [pic.w, pic.h];
  canvas.getContext('2d')?.putImageData(new ImageData(pic.rgba, pic.w, pic.h), 0, 0);
  return canvas.toDataURL();
};

/** For each pixel column, the topmost row a picture covers; its height where it covers none. */
export function topsOf(pic: Picture): Int32Array {
  const top = new Int32Array(pic.w).fill(pic.h);
  for (let i = 0; i < pic.id.length; i++) if (pic.id[i] && Math.floor(i / pic.w) < top[i % pic.w]) top[i % pic.w] = Math.floor(i / pic.w);
  return top;
}

/** Whether a box on the picture reaches into the front wall: below the wall's top in any of its columns. */
export function touches(top: Int32Array, box: Box): boolean {
  const bottom = box.y + box.h;
  for (let x = Math.max(0, Math.floor(box.x)); x < Math.min(top.length, Math.ceil(box.x + box.w)); x++) if (top[x] < bottom) return true;
  return false;
}

function officeOf({ room: fitted, layout }: { room: Room; sig: string; layout: number }): Office {
  // The founder walks round the walls and the furniture, as the people do, and round whoever stands, each on a square.
  const { room, solid } = onSquares(fitted, footprints(fitted.blocks), SQUARE);
  const floor = squaresOf(room.w, room.d, solid, SQUARE);
  const stage: Stage = { seats: seatsOf(room, floor), door: doorOf(room), floor, people: room.people, layout: `${room.w} ${layout}` };
  // Hinged by the corner, it opens into the room, away from the viewer.
  const leaves = leavesOf(room.blocks, DOOR, 'right');
  const last = Math.round(room.w / STOP);
  const clamp = (stop: number) => Math.max(0, Math.min(last, stop));
  // One picture size from every place, so the drawing is drawn again into the same buffers.
  const range: Room = { ...fitted, eyes: [0, fitted.w] };
  const frame = viewOf(range);
  let lives: { room: Live; wall: Live } | null = null;
  const blank = (): Picture => ({
    w: frame.w,
    h: frame.h,
    rgba: new Uint8ClampedArray(frame.w * frame.h * 4),
    id: new Int32Array(frame.w * frame.h),
    depth: new Float32Array(frame.w * frame.h),
  });
  const draw = (eye: number) => {
    renderer ??= rendererOf(frame.w, frame.h);
    lives ??= {
      room: liveOf(renderer, { ...range, blocks: range.blocks.filter((b) => !inFront(b)) }, frame, false),
      wall: liveOf(renderer, { ...range, blocks: range.blocks.filter(inFront) }, frame, false),
    };
    const { room: inside, wall: front } = lives;
    const view = viewOf({ ...range, eye });
    const whole = { x: 0, y: 0, w: frame.w, h: frame.h };
    // Each drawing gets pictures of its own: a person's shadow is laid into the room's.
    const pics = { room: blank(), wall: blank() };
    inside.draw(view);
    inside.read(whole, pics.room);
    // The front wall joins the side walls under it with no line.
    front.join(Uint8Array.from(pics.room.id, (o) => (inside.meta[o]?.part === WALLS ? 1 : 0)));
    front.draw(view);
    front.read(whole, pics.wall);
    return drawnFrom({ ...view, meta: inside.meta, solid }, room, pics, { floor, stage, leaves, eye, wallMeta: front.meta });
  };
  let kept: { stop: number; drawn: Drawn } | null = null;
  const at = (stop: number) => {
    const k = clamp(stop);
    if (kept?.stop !== k) kept = { stop: k, drawn: draw(Math.min(room.w, k * STOP)) };
    return kept.drawn;
  };
  const stopOf = (x: number) => clamp(Math.round(x / STOP));
  const dispose = () => {
    lives?.room.dispose();
    lives?.wall.dispose();
  };
  return { start: stopOf(room.entry[0]), stopOf, at, dispose };
}

/** The office drawn from where the camera stands (`seen`): `room` with whoever stands on a square of its own. */
function drawnFrom(
  seen: Seen,
  room: Room,
  pics: { room: Picture; wall: Picture },
  kept: { floor: Floor; stage: Stage; leaves: Leaves | null; eye: number; wallMeta: Meta[] },
): Drawn {
  const { room: pic, wall } = pics;
  const cast = castOf(pic, seen, room);
  const top = topsOf(wall);
  const screens = screensOf(pic, seen);
  const walk = groundOf(pic, seen, room, { speed: 1.4, stride: 0.16, tile: SQUARE, floor: kept.floor });
  // The way in is the free square nearest inside the door: the founder comes in on it and pushes the door open walking down from it.
  const ground = { ...walk, entry: nearestTile(kept.floor, SQUARE, walk.entry) ?? walk.entry, screens };
  const front = {
    url: urlOf(wall),
    pic: wall,
    door: boxOf(wall, { ...seen, meta: kept.wallMeta }, DOOR),
    top,
    people: cast.figures.some((f) => touches(top, f.box)),
  };
  const lean = { eye: kept.eye, w: room.w, side: seen.side };
  return { url: urlOf(pic), w: pic.w, h: pic.h, cast, ground, front, leaves: kept.leaves, screens, stage: kept.stage, lean };
}
