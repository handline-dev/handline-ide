// An office's drawing (Inside.tsx shows it): the room without its front wall, which the people are drawn into, and the front wall with
// its door as a picture of its own laid over them, see-through while a person touches it. Drawn by the graphics card (live.ts) when what
// it shows changes or the camera, across from the founder, passes another place, and copied by it onto a canvas of its own each.
import { useEffect, useMemo, useState } from 'react';
import type { WebGLRenderer } from 'three';
import type { Ground } from '#src/town/founder.tsx';
import { groundOf, onSquares, PACE } from '#src/town/ground.ts';
import { yardOf } from '#src/town/yard.ts';
import type { House } from '#src/town/model.ts';
import { loadOf } from '#src/town/marks.ts';
import { castOf, type Box, type Cast } from '#src/town/people.ts';
import { coverCanvases, flagsOf, type Cover } from '#src/town/cover.ts';
import { tagsOf, topsOf } from '#src/town/projected.ts';
import { DOOR, inFront, SLAB, SQUARE, WALL_T, type Room } from '#src/town/room.ts';
import { nearestTile, squaresOf, type Floor } from '#src/town/walk.ts';
import { fittedRoom } from '#src/town/fit.ts';
import type { Density } from '#src/town/fit.ts';
import { footprints, type Seen } from '#src/town/scene3d.ts';
import { liveOf, rendererOf, type Live } from '#src/town/live.ts';
import { viewOf } from '#src/town/view.ts';
import { leavesOf } from '#src/town/swing.ts';
import type { Stage } from '#src/town/crowd.ts';
import { doorOf, seatsOf } from '#src/town/moves.ts';
import { litOf, type Lit } from '#src/town/monitors.tsx';
import { SCREEN_LIT } from '#src/town/furniture.ts';
import type { Lean } from '#src/town/pan.ts';
import { highestOf, shapeOf } from '#src/town/cityPicture.ts';
import type { Shape } from '#src/town/zoom.ts';

let renderer: WebGLRenderer | null = null;

/** The front wall's picture: its canvas, the door's box, and for each pixel column the wall's topmost row (the picture's height where the
 *  wall is not); `people` when a seated person reaches into it. `swing` draws it again onto its canvas with the door turned `angle` radians
 *  open, toward the viewer when `out`; null shuts it. */
export type Front = {
  canvas: HTMLCanvasElement;
  door: Box | null;
  top: Int32Array;
  people: boolean;
  swing: (to: { angle: number; out: boolean } | null) => void;
};
/** `stage`: who sits where, for the people's walks (crowd.ts); `lit`: the working agents' screens, which move. */
export type Drawn = {
  /** The room's picture, on a canvas of its own at the picture's size. */
  room: HTMLCanvasElement;
  w: number;
  h: number;
  cast: Cast;
  ground: Ground;
  front: Front;
  stage: Stage;
  lit: Lit;
  /** Where the camera stood across the room, and how the picture leans as it moves on from there (pan.ts). */
  lean: Lean;
  /** What of the room hides the people. */
  cover: Cover;
  /** What of the picture is the room, its grounds left out: the camera keeps it filling the view (pan.ts). */
  shape: Shape;
};

/** What a drawing shows: its decisions, each person's name, state, bag and whether it has mail for the founder, and whose screen stays
 *  dark, so a poll that changes nothing draws nothing. */
const sigOf = ({ house, dark, density, layout }: { house: House; dark: string; density: Density; layout: number }) =>
  [
    house.key,
    density,
    layout,
    house.decisions.length,
    ...house.people.map((p) => `${p.key}:${p.name}:${p.activity}:${p.queue}:${p.cached}:${!!p.unread}:${loadOf(p.ctx)}`),
    dark,
  ].join(' ');

/** How far apart the camera's places across the room are, in metres. The camera stands across from the founder: the room is drawn
 *  again from the nearest place as the founder walks past each, and leans between them (pan.ts). */
const STOP = 1;

/** An office laid out: whatever stays the same wherever the camera stands, and its drawing from one place, the latest it has. */
export type Office = {
  /** The place across from the door, where the camera stands before the founder is in. */
  start: number;
  stopOf: (x: number) => number;
  /** The drawing shown: the first, from `stop`, drawn at once; after that the latest drawn (`go`). */
  shown: (stop: number) => Drawn;
  /** Draws the office from `stop` when it is not drawn from there; those listening (`subscribe`) hear it. */
  go: (stop: number) => void;
  subscribe: (listen: () => void) => () => void;
  dispose: () => void;
};

/** The office for what `house` shows: laid out again only when that changes, not on each poll. `dark`: the keys, comma-joined, whose
 *  screens stay dark till they sit. */
export function useOffice({
  house,
  dark = '',
  density = 'roomy',
  layout = 0,
}: {
  house: House;
  dark?: string;
  density?: Density;
  layout?: number;
}): Office {
  const sig = sigOf({ house, dark, density, layout });
  const lay = () => ({ sig, layout, room: yardOf(fittedRoom({ house, dark: new Set(dark ? dark.split(',') : []), density, layout })) });
  const [laid, setLaid] = useState(lay);
  if (laid.sig !== sig) setLaid(lay());
  const office = useMemo(() => officeOf(laid), [laid]);
  useEffect(() => office.dispose, [office]);
  return office;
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
  const floor = squaresOf({ w: room.w, d: room.d, solid, tile: SQUARE });
  const stage: Stage = { seats: seatsOf(room, floor), door: doorOf(room), floor, people: room.people, layout: `${room.w} ${layout}` };
  // Hinged by the corner, it opens into the room, away from the viewer.
  const leaves = leavesOf(room.blocks, DOOR, 'right');
  const last = Math.round(room.w / STOP);
  const clamp = (stop: number) => Math.max(0, Math.min(last, stop));
  // One picture size from every place, so the drawing is drawn again into the same buffers.
  const range: Room = { ...fitted, eyes: [0, fitted.w] };
  const frame = viewOf(range);
  const wallBlocks = range.blocks.filter(inFront);
  let lives: { room: Live; wall: Live; flags: ReturnType<typeof flagsOf> } | null = null;
  const canvas = () => Object.assign(document.createElement('canvas'), { width: frame.w, height: frame.h });
  /** The drawing from `stop`: the room drawn and copied onto its canvas with its ids and depths onto two more (what hides the people and
   *  finds the moving screens); the front wall drawn joining the room's side walls under it with no line, and copied onto its own. */
  const draw = (stop: number): Drawn => {
    renderer ??= rendererOf(frame.w, frame.h);
    if (!lives) {
      const room = liveOf({ renderer, room: { ...range, blocks: range.blocks.filter((b) => !inFront(b)) }, view: frame, show: false });
      const wall = liveOf({
        renderer,
        room: { ...range, blocks: wallBlocks },
        view: frame,
        show: false,
        doors: leaves ? [{ tag: DOOR, leaves }] : [],
      });
      wall.join(room.under);
      lives = { room, wall, flags: flagsOf(room.meta) };
    }
    const { room: inside, wall: front } = lives;
    const eye = Math.min(room.w, stop * STOP);
    const view = viewOf({ ...range, eye });
    const seen: Seen = { ...view, meta: inside.meta, solid };
    const canvases = { room: canvas(), wall: canvas() };
    const cover = { ...coverCanvases(frame.w, frame.h), ...lives.flags };
    inside.draw(view);
    inside.copyTo(canvases.room);
    inside.packTo(cover.id, cover.depth);
    const wall = () => {
      front.draw(view);
      front.copyTo(canvases.wall);
    };
    wall();
    return drawnFrom({
      seen,
      room,
      canvases,
      cover,
      kept: {
        floor,
        stage,
        eye,
        wallBlocks,
        swing: (to) => {
          front.swing(to && { tag: DOOR, ...to });
          wall();
        },
      },
    });
  };
  const stopOf = (x: number) => clamp(Math.round(x / STOP));
  const start = stopOf(room.entry[0]);
  const latest = latestOf(clamp, draw);
  const dispose = () => {
    latest.stop();
    lives?.room.dispose();
    lives?.wall.dispose();
  };
  return { start, stopOf, shown: latest.shown, go: latest.go, subscribe: latest.subscribe, dispose };
}

/** The latest drawing of an office, by place: the first drawn at once, so the office never shows blank, and each after it drawn when a
 *  new place is asked; those listening hear each. */
export function latestOf(clamp: (stop: number) => number, draw: (stop: number) => Drawn) {
  let kept: { stop: number; drawn: Drawn } | null = null;
  const heard = new Set<() => void>();
  let gone = false;
  const go = (stop: number) => {
    const want = clamp(stop);
    if (gone || kept?.stop === want) return;
    kept = { stop: want, drawn: draw(want) };
    for (const listen of heard) listen();
  };
  return {
    shown: (stop: number) => (kept ??= { stop: clamp(stop), drawn: draw(clamp(stop)) }).drawn,
    go,
    subscribe: (listen: () => void) => {
      heard.add(listen);
      return () => void heard.delete(listen);
    },
    stop: () => void (gone = true),
  };
}

/** The office drawn from where the camera stands (`seen`): `room` with whoever stands on a square of its own. */
function drawnFrom({
  seen,
  room,
  canvases,
  cover,
  kept,
}: {
  seen: Seen;
  room: Room;
  canvases: { room: HTMLCanvasElement; wall: HTMLCanvasElement };
  cover: Cover;
  kept: { floor: Floor; stage: Stage; eye: number; wallBlocks: Room['blocks']; swing: Front['swing'] };
}): Drawn {
  const { w, h } = seen;
  const cast = castOf(seen, room);
  const top = topsOf({ blocks: kept.wallBlocks, toPixel: seen.toPixel, w, h });
  const walk = groundOf(seen, room, { ...PACE, tile: SQUARE, floor: kept.floor });
  // The way in is the free square nearest inside the door: the founder comes in on it and pushes the door open walking down from it.
  const tags = tagsOf(room.blocks, seen);
  const lit = litOf(tags, cover, SCREEN_LIT);
  const ground = {
    ...walk,
    entry: nearestTile(kept.floor, SQUARE, walk.entry) ?? walk.entry,
    boxOf: (tag: string) => tags.get(tag)?.box ?? null,
  };
  const front = {
    canvas: canvases.wall,
    swing: kept.swing,
    door: tagsOf(kept.wallBlocks, seen).get(DOOR)?.box ?? null,
    top,
    people: cast.figures.some((f) => touches(top, f.box)),
  };
  const lean = { eye: kept.eye, w: room.w, side: seen.side };
  return { room: canvases.room, w, h, cast, ground, front, lit, stage: kept.stage, lean, cover, shape: roomShape(seen.toPixel, room) };
}

/** What of the picture `room` takes: its side walls' outer faces, from the top of what stands highest on it to the front of its slab, the
 *  grounds round it left out. */
export function roomShape(toPixel: Seen['toPixel'], room: Pick<Room, 'w' | 'd' | 'blocks'>): Shape {
  const within = (b: Room['blocks'][number]) =>
    b.from[0] >= -WALL_T && b.to[0] <= room.w + WALL_T && b.from[2] >= -WALL_T && b.to[2] <= room.d + WALL_T;
  const walls = (x: number, y: number, z: number) => toPixel(x - WALL_T, y, z);
  const highest = highestOf(toPixel, room.blocks.filter(within));
  const shape = shapeOf({ toPixel: walls, w: room.w + 2 * WALL_T, d: room.d, highest });
  return { ...shape, bottom: toPixel(room.w / 2, -SLAB, room.d)[1] };
}
