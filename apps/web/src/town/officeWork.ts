// An office laid out away from the page (office.worker.ts runs it): the room fitted to who is in it and its geometry merged once per
// layout, handed over as plain arrays the page draws live (officeGL.ts); then where the people, names and tagged things fall in the
// picture from each place the camera stops at, which the page leans between as the camera moves on.
import { onSquares } from '#src/town/ground.ts';
import { yardOf } from '#src/town/yard.ts';
import type { House } from '#src/town/model.ts';
import { castOf, type Box, type Cast } from '#src/town/people.ts';
import { flagsOf } from '#src/town/cover.ts';
import { tagsOf, topsOf } from '#src/town/projected.ts';
import { DOOR, inFront, SQUARE, type Room } from '#src/town/room.ts';
import { squaresOf, type Floor } from '#src/town/walk.ts';
import { fittedRoom, type Density } from '#src/town/fit.ts';
import { withHelpers } from '#src/town/helpers.ts';
import { restNearest } from '#src/town/seating.ts';
import { inLine, withOthers } from '#src/town/visitors.ts';
import { lightsOf } from '#src/town/nightLight.ts';
import { footprints, geometryOf, metaOf, wallsIn, type Geometry, type Seen } from '#src/town/scene3d.ts';
import { viewOf } from '#src/town/view.ts';
import { leavesOf, type Hinged } from '#src/town/swing.ts';
import type { Stage } from '#src/town/crowd.ts';
import { desksOf, doorOf, seatsOf } from '#src/town/moves.ts';
import type { Screen } from '#src/town/monitors.tsx';
import { lettering, signBlocks, signsOf } from '#src/town/groupSigns.ts';
import { highestOn, touches } from '#src/town/officeShape.ts';
import type { Block } from '#src/town/room.ts';
import { keptRoom } from '#src/town/kept.ts';
import { keptOfLayout, offered, type Art, type OfficeLayout } from '#src/town/offer.ts';

/** What an office is drawn from: `dark`, the keys, comma-joined, whose screens stay dark (a temp's laptop not out) till they sit; `arranged`, the layout the
 *  founder arranged at its version, which it is drawn from instead of the density and layout, null when nobody has. */
export type Input = {
  house: House;
  dark: string;
  density: Density;
  layout: number;
  arranged: { version: number; layout: OfficeLayout } | null;
  /** The pictures hung in it, as they are read. */
  art?: Art;
};
/** The door turned `angle` radians open, toward the viewer when `out`; null, shut. */
export type Swing = { angle: number; out: boolean } | null;

/** How far apart the camera's places across the room are, in metres: where the people and names fall is worked out again from the
 *  nearest as the camera passes each, and leans between them (pan.ts), off by under a third of a pixel. */
export const STOP = 0.5;

/** What of the room the page needs to place the camera: its size, its grounds and the camera's range, for viewOf. */
export type Frame = Pick<Room, 'w' | 'd' | 'wallH' | 'yard' | 'eyes' | 'pitch' | 'distance' | 'personPx' | 'entry'>;

/** What stays the same wherever the camera stands: `start` the place across from the door, `last` the farthest; `highest` the top of what
 *  stands highest, in picture rows; the room and its front wall to draw, with the wall's blocks and door; the room's objects (cover.ts). */
export type Plan = {
  start: number;
  last: number;
  frame: Frame;
  floor: Floor;
  stage: Stage;
  highest: number;
  inside: Geometry;
  front: { geometry: Geometry; blocks: Block[]; doors: Hinged[] };
  flags: Uint8Array;
  tags: Map<string, number>;
  /** How high each piece of the kept layout stands, in metres, by its id. */
  tall: Map<string, number>;
  /** The shift each piece of the arranged layout is drawn at, by its id; none when drawn from no layout. */
  stood: Map<string, number[]>;
  /** The office as drawn, for the daemon to keep while nobody has arranged it; null once arranged. */
  offer: OfficeLayout | null;
};

/** Where things fall in the picture from one place: the people placed on it; each tagged thing's box; the door's; the wall's topmost
 *  row per column (`top`) and who placed reaches into it (their keys); the moving screens. */
export type Shot = {
  eye: number;
  cast: Cast;
  boxes: Map<string, Box>;
  door: Box | null;
  top: Int32Array;
  people: string[];
  screens: Screen[];
};

/** How high each piece drawn by `blocks` stands. */
function tallOf(blocks: readonly Block[]): Map<string, number> {
  const tall = new Map<string, number>();
  for (const { piece, to } of blocks) if (piece) tall.set(piece, Math.max(tall.get(piece) ?? 0, to[1]));
  return tall;
}

/** The office for `input`, laid out now; `shot` places what is in it as seen from a place. */
export function officeOf({ house, dark, density, layout, arranged, art }: Input) {
  const darkSet = new Set(dark ? dark.split(',') : []);
  // Not arranged yet, the office drawn is the one offered, its pieces carrying the offer's ids.
  const generated = arranged ? null : fittedRoom({ house, dark: darkSet, density, layout });
  const made = generated && offered(generated, house);
  const laid = generated
    ? (made?.room ?? generated)
    : keptRoom({ kept: keptOfLayout(arranged!.layout, art), house, dark: darkSet, ids: arranged!.layout.pieces.map((p) => p.id) });
  const seated = restNearest(laid);
  const yard = yardOf(withHelpers(seated, darkSet));
  const fitted = withOthers(inLine(yard, house.visitors ?? []), house.others ?? []);
  // The founder walks round the walls and the furniture, as the people do, and round whoever stands, each on a square.
  const { room, solid } = onSquares(fitted, footprints(fitted.blocks), SQUARE);
  const floor: Floor = { ...squaresOf({ w: room.w, d: room.d, solid, tile: SQUARE }), walls: wallsIn(room.blocks) };
  const helpers = room.places.filter((p) => p.of);
  const stage: Stage = {
    seats: seatsOf(room, floor),
    desks: desksOf(room, floor),
    door: doorOf(room),
    floor,
    people: [...room.people, ...helpers.map((p) => p.person)],
    looks: new Map(helpers.map((p) => [p.person.key, p.of ?? p.person.key])),
    // By team, a room grows or shrinks as one joins or leaves it, the rows staying: one moved walks to its new desk.
    layout: arranged ? `${room.w} v${arranged.version}` : room.signs ? `${room.d} ${layout} by team` : `${room.w} ${layout}`,
  };
  // Hinged by the corner, it opens into the room, away from the viewer.
  const leaves = leavesOf(room.blocks, DOOR, 'right');
  const last = Math.round(room.w / STOP);
  const clamp = (stop: number) => Math.max(0, Math.min(last, stop));
  // One picture size from every place.
  const bare: Room = { ...fitted, eyes: [0, fitted.w] };
  const size = viewOf(bare);
  // An office laid out by team names its rooms as it lays them out; any other, an arranged one too, by who has a desk in each.
  const signs = bare.signs ?? signsOf(bare, house);
  const range = signs.length ? { ...bare, blocks: [...bare.blocks, ...signBlocks(signs, size, lettering())] } : bare;
  const wallBlocks = range.blocks.filter(inFront);
  const insideBlocks = range.blocks.filter((b) => !inFront(b));
  const doors = leaves ? [{ tag: DOOR, leaves }] : [];
  const { meta } = metaOf(insideBlocks);
  const { flags, tags } = flagsOf(meta);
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
    // The front wall, drawn on its own, stops the lights too.
    inside: { ...geometryOf({ ...range, blocks: insideBlocks }), lights: lightsOf(range.blocks) },
    front: { geometry: geometryOf({ ...range, blocks: wallBlocks }, doors), blocks: wallBlocks, doors },
    flags,
    tags,
    tall: tallOf(insideBlocks),
    stood: new Map(arranged?.layout.pieces.map((p) => [p.id, p.shift])),
    offer: made?.offer ?? null,
  };
  /** What falls where from place `stop`. */
  const shot = (stop: number): Shot => {
    const eye = Math.min(room.w, clamp(stop) * STOP);
    const seen = viewOf({ ...range, eye });
    const drawn = { ...seen, meta, solid } satisfies Seen;
    const cast = castOf(drawn, room);
    const top = topsOf({ blocks: wallBlocks, toPixel: seen.toPixel, w: seen.w, h: seen.h });
    const all = tagsOf(room.blocks, drawn);
    const screens = [...all]
      .filter(([tag, { box }]) => tag.startsWith('screen:') && tags.has(tag) && box.w > 0 && box.h > 0)
      .map(([tag, { box }]) => ({ key: tag.slice('screen:'.length), tag: tags.get(tag)!, box }));
    return {
      eye,
      cast,
      boxes: new Map([...all].map(([tag, { box }]) => [tag, box])),
      door: tagsOf(wallBlocks, drawn).get(DOOR)?.box ?? null,
      top,
      people: cast.figures.filter((f) => touches(top, f.box)).map((f) => f.person.key),
      screens,
    };
  };
  return { plan, clamp, shot };
}

export type Work = ReturnType<typeof officeOf>;
