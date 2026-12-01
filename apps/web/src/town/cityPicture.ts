// The city (street.ts builds it) with what CityView.tsx needs to walk and click on it: the ground, each building's door, the building
// site, and where every tagged thing is in the picture, from wherever the camera stands across it. The picture itself is drawn live
// (live.ts, CityCanvas.tsx) as the camera follows the founder; only the layout is kept.
import { useMemo, useState } from 'react';
import type { City } from '#src/town/city.ts';
import { leavesOf, type Hinged, type Leaves } from '#src/town/swing.ts';
import type { Ground } from '#src/town/founder.tsx';
import { groundOf } from '#src/town/ground.ts';
import type { Box } from '#src/town/people.ts';
import { DOOR, type Block } from '#src/town/room.ts';
import { footprints, metaOf } from '#src/town/scene3d.ts';
import type { Picture } from '#src/town/shade.ts';
import { cityRoom, type CityRoom, type Door } from '#src/town/street.ts';
import { floorOf, nearestFree } from '#src/town/walk.ts';
import { viewOf, type View } from '#src/town/view.ts';
import { coverCanvases, flagsOf, type Cover } from '#src/town/cover.ts';

const WALK = { speed: 2.4, stride: 0.2, grid: { cell: 0.1, body: 0.15, top: 0 } };

/** The city seen from one place: the picture's size, its ground, and where each tagged thing is drawn. */
export type Drawn = {
  w: number;
  h: number;
  view: View;
  ground: Ground;
  doors: (Door & { leaves: Leaves | null })[];
  /** Where the founder stands before the building site's board. */
  site: Door | null;
  boxes: Map<string, Box>;
};

/** The city laid out: `at` the camera standing across from x (clamped to the city), `pic` what the live drawing reads back. */
export type Town = {
  room: CityRoom;
  /** The picture's size and its shaders' lift, the same from anywhere (view.ts). */
  frame: Pick<View, 'w' | 'h' | 'lift'>;
  pic: Picture;
  /** What of the city hides the founder: its canvases drawn again with each drawing (CityCanvas.tsx). */
  cover: Cover;
  /** The doors that swing. */
  doors: Hinged[];
  start: number;
  eyeOf: (x: number) => number;
  at: (eye: number) => Drawn;
};

/** The city laid out again only when its layout, its windows or its cars change. */
export function useCity(city: City, cars: number): Town {
  const lots = city.lots.map((l) => `${l.key}:${l.x}:${l.y}:${l.w}:${l.h}:${l.empty}:${l.seats.join(',')}`).join(' ');
  const sig = `${city.w}x${city.h} ${cars} ${city.site.x}:${city.site.y} ${lots}`;
  const lay = () => ({ sig, city, cars });
  const [laid, setLaid] = useState(lay);
  if (laid.sig !== sig) setLaid(lay());
  return useMemo(() => townOf(laid.city, laid.cars), [laid]);
}

function townOf(city: City, cars: number): Town {
  const built = cityRoom(city, cars);
  const room: CityRoom = { ...built, eyes: [0, built.w] };
  const { meta } = metaOf(room.blocks);
  const solid = footprints(room.blocks);
  const floor = floorOf(room.w, room.d, solid, WALK.grid);
  const { w, h, lift } = viewOf(room);
  const pic: Picture = {
    w,
    h,
    rgba: new Uint8ClampedArray(w * h * 4),
    id: new Int32Array(w * h),
    depth: new Float32Array(w * h).fill(1e9),
  };
  // A doorway's spot is in the building's front, so the founder walks to the nearest it can stand on.
  const doors = room.doors.map((d) => ({
    ...d,
    in: nearestFree(floor, d.in) ?? d.at,
    leaves: leavesOf(room.blocks, `${DOOR}:${d.key}`, 'left'),
  }));
  const tagged = room.blocks.filter((b) => b.tag);
  const eyeOf = (x: number) => Math.max(0, Math.min(room.w, x));
  let last: { eye: number; drawn: Drawn } | null = null;
  const at = (eye: number): Drawn => {
    if (last?.eye === eye) return last.drawn;
    const view = viewOf({ ...room, eye });
    const ground = groundOf(pic, { ...view, meta, solid }, room, { ...WALK, floor });
    const drawn = { w, h, view, ground, doors, site: room.site, boxes: boxesOf(tagged, view.toPixel) };
    last = { eye, drawn };
    return drawn;
  };
  const cover = { ...coverCanvases(w, h), ...flagsOf(meta) };
  const hinged = doors.flatMap((d) => (d.leaves ? [{ tag: `${DOOR}:${d.key}`, leaves: d.leaves }] : []));
  return { room, frame: { w, h, lift }, pic, cover, doors: hinged, start: eyeOf(room.entry[0]), eyeOf, at };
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
