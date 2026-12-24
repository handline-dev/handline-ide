// The city (street.ts builds it) with what CityView.tsx needs to walk and click on it: the ground, each building's door, the stops
// before what has no door (the building site, the HQ's pavement things), and where every tagged thing is in the picture, from wherever the camera stands across it. The picture itself is drawn live
// (live.ts, CityCanvas.tsx) as the camera follows the founder; only the layout is kept.
import { useMemo, useState } from 'react';
import type { City } from '#src/town/city.ts';
import { leavesOf, type Hinged, type Leaves } from '#src/town/swing.ts';
import type { Ground } from '#src/town/founder.tsx';
import { groundOf, PACE } from '#src/town/ground.ts';
import type { Box } from '#src/town/people.ts';
import { DOOR, type Block } from '#src/town/room.ts';
import { footprints, metaOf } from '#src/town/scene3d.ts';
import { cityRoom, U, type CityRoom, type Door, type Live } from '#src/town/street.ts';
import { floorOf, nearestFree } from '#src/town/walk.ts';
import { viewOf, type View } from '#src/town/view.ts';
import { yardOf } from '#src/town/yard.ts';
import type { Pair, Shape } from '#src/town/zoom.ts';
import { flagsOf, type Flags } from '#src/town/cover.ts';

const WALK = { ...PACE, grid: { cell: 0.1, body: 0.15, top: 0 } };
/** What is placed over the city is placed again each time the camera moves on by this many metres, leaning in between (pan.ts leanBy). */
const STEP = 0.5;

/** The step of `eye` (metres) what is placed over the city is placed from, in a city `w` metres wide; null before the camera stands. */
export const stepOf = (eye: number | null, w: number) => (eye === null ? null : Math.max(0, Math.min(w, Math.round(eye / STEP) * STEP)));

/** The city seen from one place: the picture's size, its ground, and where each tagged thing is drawn. */
export type Drawn = {
  /** Where the camera stood across, in metres, for what is placed over the picture. */
  eye: number;
  w: number;
  h: number;
  view: View;
  ground: Ground;
  doors: (Door & { leaves: Leaves | null })[];
  /** Where the founder stands before what has no door. */
  stops: Door[];
  boxes: Map<string, Box>;
  /** The city's ground in the picture, which the close-up keeps filling the pane. */
  shape: Shape;
};

/** The city laid out: `at` the camera standing across from x (clamped to the city). */
export type Town = {
  room: CityRoom;
  /** The picture's size, its shaders' lift and where its middle-depth points are, the same from anywhere (view.ts). */
  frame: Pick<View, 'w' | 'h' | 'lift' | 'middle'>;
  /** What each of the city's objects is, for what of it hides the founder (spritePass.ts). */
  cover: Flags;
  /** The doors that swing. */
  doors: Hinged[];
  start: number;
  at: (eye: number) => Drawn;
  /** The camera standing across from `eye`: where the city's ground is in the picture and where a point on the ground is drawn. */
  look: (eye: number) => Pick<Drawn, 'shape'> & Pick<View, 'toPixel'>;
};

/** The city laid out again only when its layout, its windows or its mailbox's flag change. */
export function useCity(city: City, live: Live): Town {
  const lots = city.lots.map((l) => `${l.key}:${l.x}:${l.y}:${l.turn}:${l.w}:${l.h}:${l.empty}:${l.seats.join(',')}`).join(' ');
  const sig = `${city.w}x${city.h} ${city.site.x}:${city.site.y} ${lots} ${city.paths.length} ${city.plan.kind} ${live.mail}`;
  const lay = () => ({ sig, city, live });
  const [laid, setLaid] = useState(lay);
  if (laid.sig !== sig) setLaid(lay());
  return useMemo(() => townOf(laid.city, laid.live), [laid]);
}

function townOf(city: City, live: Live): Town {
  const { street } = city.plan;
  const roads = street ? [street, ...(street.extra ?? [])] : [];
  const clear = roads.map(({ band: b }) => ({ x: b.x * U, z: b.y * U, w: b.w * U, d: b.h * U }));
  const built = yardOf(cityRoom(city, live), clear);
  const room: CityRoom = { ...built, eyes: [0, built.w] };
  const { meta } = metaOf(room.blocks);
  const solid = footprints(room.blocks);
  const floor = floorOf({ w: room.w, d: room.d, solid, ...WALK.grid });
  const { w, h, lift, middle } = viewOf(room);
  // A doorway's spot is in the building's front, so the founder walks to the nearest it can stand on.
  const doors = room.doors.map((d) => ({
    ...d,
    in: nearestFree(floor, d.in) ?? d.at,
    leaves: leavesOf(room.blocks, `${DOOR}:${d.key}`, 'left'),
  }));
  const tagged = room.blocks.filter((b) => b.tag);
  const start = Math.max(0, Math.min(room.w, room.entry[0]));
  let last: { eye: number; drawn: Drawn } | null = null;
  // The camera moves only across, so how high the city reaches in the picture is worked out once.
  const highest = highestOf(viewOf({ ...room, eye: start }).toPixel, room.blocks);
  const at = (eye: number): Drawn => {
    if (last?.eye === eye) return last.drawn;
    const view = viewOf({ ...room, eye });
    const ground = groundOf({ ...view, solid }, room, { ...WALK, floor });
    const drawn = {
      eye,
      w,
      h,
      view,
      ground,
      doors,
      stops: room.stops,
      boxes: boxesOf(tagged, view.toPixel),
      shape: shapeOf({ toPixel: view.toPixel, w: room.w, d: room.d, highest }),
    };
    last = { eye, drawn };
    return drawn;
  };
  const cover = flagsOf(meta);
  const hinged = doors.flatMap((d) => (d.leaves ? [{ tag: `${DOOR}:${d.key}`, leaves: d.leaves }] : []));
  const look = (eye: number) => {
    const { toPixel } = viewOf({ ...room, eye });
    return { toPixel, shape: shapeOf({ toPixel, w: room.w, d: room.d, highest }) };
  };
  return { room, frame: { w, h, lift, middle }, cover, doors: hinged, start, at, look };
}

/** The top of whatever of `blocks` stands highest in the picture: the same from anywhere the camera stands across it. */
export const highestOf = (toPixel: View['toPixel'], blocks: readonly Block[]) =>
  blocks.reduce((top, b) => Math.min(top, toPixel(b.from[0], b.to[1], b.from[2])[1]), Infinity);

/** What a city `w` by `d` metres takes of the picture: from its back edge, or the `highest` top of what stands higher than that, to its
 *  front edge; and its left and right edges at a height, each a line from its back corner to its front one. */
export function shapeOf({ toPixel, w, d, highest }: { toPixel: View['toPixel']; w: number; d: number; highest: number }): Shape {
  const [bl, br, fl, fr] = [toPixel(0, 0, 0), toPixel(w, 0, 0), toPixel(0, 0, d), toPixel(w, 0, d)];
  const along = (back: Pair, front: Pair, y: number) =>
    front[1] === back[1] ? back[0] : back[0] + ((front[0] - back[0]) * (y - back[1])) / (front[1] - back[1]);
  return {
    top: Math.min(Math.max(bl[1], br[1]), highest),
    bottom: Math.min(fl[1], fr[1]),
    side: (y) => [along(bl, fl, y), along(br, fr, y)],
  };
}

/** Each tag's box in the picture: round all its blocks' corners. */
function boxesOf(blocks: Block[], toPixel: View['toPixel']): Map<string, Box> {
  const ends = new Map<string, [number, number, number, number]>();
  const corners = (b: Block) =>
    [b.from[0], b.to[0]].flatMap((x) => [b.from[1], b.to[1]].flatMap((y) => [b.from[2], b.to[2]].map((z) => toPixel(x, y, z))));
  for (const b of blocks) {
    for (const [px, py] of corners(b)) {
      const e = ends.get(b.tag!);
      if (e) [e[0], e[1], e[2], e[3]] = [Math.min(e[0], px), Math.min(e[1], py), Math.max(e[2], px), Math.max(e[3], py)];
      else ends.set(b.tag!, [px, py, px, py]);
    }
  }
  return new Map(
    [...ends].map(([tag, [x0, y0, x1, y1]]) => {
      const [x, y] = [Math.floor(x0), Math.floor(y0)];
      return [tag, { x, y, w: Math.ceil(x1) - x, h: Math.ceil(y1) - y }];
    }),
  );
}
