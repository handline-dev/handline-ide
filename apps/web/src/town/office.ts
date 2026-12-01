// An office's drawing (Inside.tsx shows it): the room without its front wall, which the people are drawn into, and the front wall with
// its door as a picture of its own laid over them, see-through while a person touches it. Drawn by the graphics card (live.ts) when what
// it shows changes or the camera, across from the founder, passes another place, and copied by it onto a canvas of its own each.
import { useEffect, useMemo, useState } from 'react';
import type { WebGLRenderer } from 'three';
import type { Ground } from '#src/town/founder.tsx';
import { groundOf, onSquares } from '#src/town/ground.ts';
import { yardOf } from '#src/town/yard.ts';
import type { House } from '#src/town/model.ts';
import { castOf, type Box, type Cast } from '#src/town/people.ts';
import { coverCanvases, flagsOf, type Cover } from '#src/town/cover.ts';
import { boxAround, tagsOf, topsOf } from '#src/town/projected.ts';
import { DOOR, inFront, SQUARE, WALLS, type Room } from '#src/town/room.ts';
import { nearestTile, squaresOf, type Floor } from '#src/town/walk.ts';
import { fittedRoom } from '#src/town/fit.ts';
import type { Density } from '#src/town/fit.ts';
import { footprints, type Seen } from '#src/town/scene3d.ts';
import { liveOf, rendererOf, type Live } from '#src/town/live.ts';
import { viewOf } from '#src/town/view.ts';
import type { Picture } from '#src/town/shade.ts';
import { leavesOf } from '#src/town/swing.ts';
import type { Stage } from '#src/town/crowd.ts';
import { doorOf, seatsOf } from '#src/town/moves.ts';
import { screensOf, type Screen } from '#src/town/monitors.tsx';
import type { Lean } from '#src/town/pan.ts';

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
/** `stage`: who sits where, for the people's walks (crowd.ts); `screens`: the working agents' screens, which move. */
export type Drawn = {
  /** The room's picture, on a canvas of its own at the picture's size. */
  room: HTMLCanvasElement;
  w: number;
  h: number;
  cast: Cast;
  ground: Ground;
  front: Front;
  stage: Stage;
  screens: Screen[];
  /** Where the camera stood across the room, and how the picture leans as it moves on from there (pan.ts). */
  lean: Lean;
  /** What of the room hides the people. */
  cover: Cover;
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

/** An office laid out: whatever stays the same wherever the camera stands, and its drawing from one place, the latest it has. */
export type Office = {
  /** The place across from the door, where the camera stands before the founder is in. */
  start: number;
  stopOf: (x: number) => number;
  /** The drawing shown: the first, from `stop`, drawn at once; after that the latest drawn (`go`). */
  shown: (stop: number) => Drawn;
  /** Draws the office from `stop` without holding up the page; those listening (`subscribe`) hear when it is done. Asked again before
   *  then, it draws only the last place asked. */
  go: (stop: number) => void;
  subscribe: (listen: () => void) => () => void;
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
  const wallBlocks = range.blocks.filter(inFront);
  let lives: { room: Live; wall: Live; flags: ReturnType<typeof flagsOf> } | null = null;
  /** The joins the front wall was last drawn with. */
  let joined: Uint8Array | null = null;
  const blank = (): Picture => ({
    w: frame.w,
    h: frame.h,
    rgba: new Uint8ClampedArray(frame.w * frame.h * 4),
    id: new Int32Array(frame.w * frame.h),
    depth: new Float32Array(frame.w * frame.h),
  });
  const canvas = () => Object.assign(document.createElement('canvas'), { width: frame.w, height: frame.h });
  /** The drawing from `stop`, in its steps: the room drawn and copied onto its canvas with its ids and depths onto two more (what hides the
   *  people), and of its pixels only what the moving screens and the front wall's joins need read back; the front wall drawn joining it
   *  and copied onto its own. */
  const drawing = (stop: number) => {
    renderer ??= rendererOf(frame.w, frame.h);
    if (!lives) {
      const room = liveOf(renderer, { ...range, blocks: range.blocks.filter((b) => !inFront(b)) }, frame, false);
      const wall = liveOf(renderer, { ...range, blocks: wallBlocks }, frame, false, leaves ? [{ tag: DOOR, leaves }] : []);
      lives = { room, wall, flags: flagsOf(room.meta) };
    }
    const { room: inside, wall: front } = lives;
    const eye = Math.min(room.w, stop * STOP);
    const view = viewOf({ ...range, eye });
    const seen: Seen = { ...view, meta: inside.meta, solid };
    // Each drawing gets pictures of its own, holding only what is read back.
    const pics = { room: blank() };
    const canvases = { room: canvas(), wall: canvas() };
    const cover = { ...coverCanvases(frame.w, frame.h), ...lives.flags };
    inside.draw(view);
    inside.copyTo(canvases.room);
    inside.packTo(cover.id, cover.depth);
    const joins = boxAround(wallBlocks, view.toPixel);
    const needs: Box[] = [joins];
    for (const [tag, { box }] of tagsOf(room.blocks, seen))
      if (tag.startsWith('screen:')) needs.push({ x: box.x - 1, y: box.y - 1, w: box.w + 2, h: box.h + 2 });
    let mask: Uint8Array | null = null;
    /** The front wall drawn onto its canvas as it stands now, joining the room's side walls under it with no line. */
    const wall = () => {
      if (mask && joined !== mask) {
        front.join(mask);
        joined = mask;
      }
      front.draw(view);
      front.copyTo(canvases.wall);
    };
    return {
      inside,
      pics,
      needs,
      /** The front wall drawn, once the room's pixels are read. */
      walls: () => {
        mask = new Uint8Array(pics.room.id.length);
        const [x0, y0] = [Math.max(0, Math.floor(joins.x)), Math.max(0, Math.floor(joins.y))];
        const [x1, y1] = [Math.min(frame.w, Math.ceil(joins.x + joins.w)), Math.min(frame.h, Math.ceil(joins.y + joins.h))];
        for (let y = y0; y < y1; y++)
          for (let x = x0; x < x1; x++) mask[y * frame.w + x] = inside.meta[pics.room.id[y * frame.w + x]]?.part === WALLS ? 1 : 0;
        wall();
      },
      done: () =>
        drawnFrom(seen, room, pics, canvases, cover, {
          floor,
          stage,
          eye,
          wallBlocks,
          swing: (to) => {
            front.swing(to && { tag: DOOR, ...to });
            wall();
          },
        }),
    };
  };
  const drawNow = (stop: number) => {
    const d = drawing(stop);
    for (const box of d.needs) d.inside.read(box, d.pics.room);
    d.walls();
    return d.done();
  };
  /** As drawNow, the page going on while the graphics card finishes. */
  const drawSoon = async (stop: number) => {
    const d = drawing(stop);
    await Promise.all(d.needs.map((box) => d.inside.readSoon(box, d.pics.room)));
    if (latest.gone()) return null;
    d.walls();
    return d.done();
  };
  const stopOf = (x: number) => clamp(Math.round(x / STOP));
  const start = stopOf(room.entry[0]);
  const latest = latestOf(clamp, drawNow, drawSoon);
  const dispose = () => {
    latest.stop();
    lives?.room.dispose();
    lives?.wall.dispose();
  };
  return { start, stopOf, shown: latest.shown, go: latest.go, subscribe: latest.subscribe, dispose };
}

/** The latest drawing of an office, by place: the first drawn at once (`now`), so the office never shows blank, each after it drawn
 *  without holding up the page (`soon`), one at a time and only the last place asked; those listening hear each. */
export function latestOf(clamp: (stop: number) => number, now: (stop: number) => Drawn, soon: (stop: number) => Promise<Drawn | null>) {
  let kept: { stop: number; drawn: Drawn } | null = null;
  const heard = new Set<() => void>();
  let [want, busy, gone] = [0, false, false];
  const go = (stop: number) => {
    want = clamp(stop);
    if (busy || gone) return;
    busy = true;
    void (async () => {
      try {
        while (!gone && kept?.stop !== want) {
          const k = want;
          const drawn = await soon(k);
          if (gone || !drawn) break;
          kept = { stop: k, drawn };
          for (const listen of heard) listen();
        }
      } catch (e) {
        // A read lost with the graphics card: this drawing is skipped, and the next place asked draws again.
        console.warn('town: office drawing failed', e);
      } finally {
        busy = false;
      }
    })();
  };
  return {
    shown: (stop: number) => (kept ??= { stop: clamp(stop), drawn: now(clamp(stop)) }).drawn,
    go,
    subscribe: (listen: () => void) => (heard.add(listen), () => void heard.delete(listen)),
    stop: () => void (gone = true),
    gone: () => gone,
  };
}

/** The office drawn from where the camera stands (`seen`): `room` with whoever stands on a square of its own. */
function drawnFrom(
  seen: Seen,
  room: Room,
  pics: { room: Picture },
  canvases: { room: HTMLCanvasElement; wall: HTMLCanvasElement },
  cover: Cover,
  kept: { floor: Floor; stage: Stage; eye: number; wallBlocks: Room['blocks']; swing: Front['swing'] },
): Drawn {
  const { room: pic } = pics;
  const cast = castOf(seen, room);
  const top = topsOf(kept.wallBlocks, seen.toPixel, pic.w, pic.h);
  const screens = screensOf(pic, seen);
  const walk = groundOf(pic, seen, room, { speed: 1.4, stride: 0.16, tile: SQUARE, floor: kept.floor });
  // The way in is the free square nearest inside the door: the founder comes in on it and pushes the door open walking down from it.
  const tags = tagsOf(room.blocks, seen);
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
  return { room: canvases.room, w: pic.w, h: pic.h, cast, ground, front, screens, stage: kept.stage, lean, cover };
}
