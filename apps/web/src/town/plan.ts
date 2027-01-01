// A team's office as rooms: team rooms of up to six desks left, each team in its own when it has teams, a hall with the founder's desk
// ahead of the door, and on the right a glass meeting room, the lounge and a kitchen. Empty slots become nooks so no floor stays bare (a
// compact office is room.ts). Its layout (layout.ts) may mirror it, reorder rooms, recolour it and swap the floor's ends.
import * as F from '#src/town/furniture.ts';
import * as G from '#src/town/furnish.ts';
import * as D from '#src/town/desks.ts';
import { makingOf, type Context, type Seat } from '#src/town/pieces.ts';
import { layoutOf, mirrored, type Colours, type Layout, type Section } from '#src/town/layout.ts';
import type { House, Person } from '#src/town/model.ts';
import { groupsOf, type Group } from '#src/town/byGroup.ts';
import { placeOf } from '#src/town/steady.ts';
import {
  crew,
  CHAIR_MID,
  DOOR,
  DOOR_H,
  DOOR_W,
  FRONT,
  FRONT_PART,
  pen,
  SLAB,
  SOFA,
  SOFA_ROW,
  SOFA_SIT,
  SQUARE,
  sq,
  toEdge,
  WALL_H,
  WALL_T as T,
  WALLS,
  onSquare,
  type Block,
  type Place,
  type Put,
  type Room,
} from '#src/town/room.ts';

type RGB = [number, number, number];

// Every length on the squares (room.ts): the walls run along their edges, centred on them, so a room's floor is whole squares.
export const PITCH = sq(2);
const PER = 3; // desks to a row in a team room
export const SEATS = 5; // to a lounge row: two sofas and an armchair
export const SIDE = sq(1); // the walkway either side of a team room's desks
const ROOM_W = SIDE + PER * PITCH + SIDE;
export const ROW1 = sq(3); // a team room's first row's desk front, from its back wall
const ROW2 = sq(8); // room between the rows for the first row's names
// A row of rooms is as deep as its desks: one row of them, or two.
const SHALLOW_D = sq(7);
export const ROOM_D = sq(11);
export const CORRIDOR = sq(3);
export const HALL = sq(5);
// Roomy's own, narrower: its rooms already open the floor up.
const AISLE = sq(2);
const LOBBY = sq(4); // the founder's desk leaves a square's way past it to the rooms beside
const RIGHT_W = sq(10);
const GROUP_W = sq(9); // two sofas and an armchair, with the step to the next group
const MEETING_D = sq(7); // with the kitchen, leaves two lounge rows beside two team rooms
const KITCHEN_D = sq(7);
const UNDER = sq(4); // the floor under the team rooms, before the front wall
export const DOORWAY = sq(2);
export const LOUNGE_TOP = sq(3); // the lounge's depth before its sofa rows
export const TILE: RGB = [244, 230, 210];

/** A wall along x on the squares' edge at z (or along z at x), from a to b, open for a doorway centred at `gap`. */
export function wall({ put, along, at, a, b, gap }: { put: Put; along: 'x' | 'z'; at: number; a: number; b: number; gap?: number }) {
  const spans =
    gap === undefined
      ? [[a, b]]
      : [
          [a, gap - DOORWAY / 2],
          [gap + DOORWAY / 2, b],
        ];
  for (const [s, e] of spans) {
    if (e - s < 0.05) continue;
    if (along === 'x') put({ from: [s, 0, at - T / 2], to: [e, WALL_H, at + T / 2], kind: 'wall', part: WALLS, solid: true });
    else put({ from: [at - T / 2, 0, s], to: [at + T / 2, WALL_H, e], kind: 'side', part: WALLS, solid: true });
  }
}

/** The desks of each team room as seats (places in the office's seat order, the hire desk, `people`, last): by team when `groups`, each
 *  team in rooms of its own and those in no team last with the hire desk, else everyone in as few rooms as hold them; at most two rows
 *  to a room, the desks shared out evenly. */
function roomSeatsOf(people: number, groups: Group[] | null): number[][] {
  const all = Array.from({ length: people + 1 }, (_, i) => i);
  const lists = groups ? groups.map((g) => (g.name === null ? [...g.seats, people] : g.seats)) : [all];
  const out = lists.flatMap((seats) => {
    const rooms = Math.max(1, Math.ceil(seats.length / (2 * PER)));
    const each = Math.ceil(seats.length / rooms);
    return Array.from({ length: rooms }, (_, k) => seats.slice(k * each, (k + 1) * each));
  });
  // Everyone in a team: the hire desk takes a spare desk in the last team's room rather than a room of its own.
  const [last, before] = [out.at(-1), out.at(-2)];
  if (before && last?.length === 1 && before.length < 2 * PER) return [...out.slice(0, -2), [...before, ...last]];
  return out;
}
const roomsFor = (people: Person[], house: House) => roomSeatsOf(people.length, groupsOf(house, people));
/** Whether `house`'s office has a meeting room: a team of one room has none, its lounge coming first. */
export const hasMeeting = (house: House) => roomsFor(crew(house), house).length > 1;

/** `extra`: squares the hall is widened by, so the picture comes out as wide as the screen (fit.ts). */
export function planOf({
  house,
  dark = new Set(),
  layout = layoutOf(0),
  extra = 0,
}: {
  house: House;
  dark?: ReadonlySet<string>;
  layout?: Layout;
  extra?: number;
}): Room {
  const hallW = LOBBY + sq(extra);
  const { colours } = layout;
  const people = crew(house);
  // Resting while its prompt cache lives, an agent stays at its desk with its chair turned to the camera; after, it goes to a sofa.
  const roomSeats = roomsFor(people, house);
  const rooms = roomSeats.length;
  const rows = rooms > 1 ? 2 : 1;
  const cols = Math.ceil(rooms / rows);
  const leftW = cols * ROOM_W;
  // Where each row of rooms starts and how deep it is: the rooms fill column by column, so a row holds every `rows`th.
  const depths = Array.from({ length: rows }, (_, row) =>
    roomSeats.some((seats, r) => r % rows === row && seats.length > PER) ? ROOM_D : SHALLOW_D,
  );
  const tops = depths.map((_, row) => depths.slice(0, row).reduce((z, deep) => z + deep + AISLE, 0));
  const leftD = tops[rows - 1] + depths[rows - 1];
  const hall = leftW;
  const rx = hall + hallW;
  const meets = rooms > 1;
  const fixed = (meets ? MEETING_D : 0) + LOUNGE_TOP + KITCHEN_D;
  // Each has its own sofa seat, in team order, so one getting up moves nobody else; there are sofas for the whole team, so the office
  // keeps its shape as people rest. Its groups of seats stand abreast as far as it takes to be no deeper than the team rooms.
  const groups = Math.max(1, Math.ceil(people.length / SEATS));
  let sofaCols = 1;
  while (sofaCols < groups && fixed + Math.ceil(groups / sofaCols) * SOFA_ROW > leftD + UNDER) sofaCols++;
  const sofaRows = Math.ceil(groups / sofaCols);
  const w = rx + RIGHT_W + (sofaCols - 1) * GROUP_W;
  const rightD = fixed + sofaRows * SOFA_ROW;
  const floor = Math.max(leftD + UNDER, rightD);
  const sections = sectionsOf({ order: layout.order, meets, spare: floor - rightD, sofaRows });
  const d = floor + FRONT;
  // On a square's middle, as the founder walks.
  // Left of middle in an even hall, so the founder's desk never stands against a doorway beside it.
  const door = onSquare(hall + (hallW - SQUARE) / 2) - DOOR_W / 2;
  const places: Place[] = [];
  const seats: Seat[] = [];
  const ctx: Context = { people, dark, places, decisions: house.turn, seats };
  const { blocks, put } = pen(ctx, { record: true });

  const slot = (room: number, j: number) => {
    const [col, row] = [Math.floor(room / rows), room % rows];
    const x0 = col * ROOM_W;
    const z0 = tops[row];
    return { x: x0 + SIDE + (j % PER) * PITCH, z: z0 + (j < PER ? ROW1 : ROW2) };
  };
  const spot = (i: number) => {
    const r = roomSeats.findIndex((seats) => seats.includes(i));
    return slot(r, roomSeats[r].indexOf(i));
  };

  // The team rooms: a rug under the desks, a low shelf at each end of the back wall; the door in the front wall, before the
  // desks, onto the corridor or the floor under the rooms.
  for (let r = 0; r < cols * rows; r++) {
    const [col, row] = [Math.floor(r / rows), r % rows];
    const x0 = col * ROOM_W;
    const z0 = tops[row];
    const deep = depths[row];
    const mid = x0 + ROOM_W / 2;
    if (r >= rooms) {
      nook({ put, x0, z0, deep, colours });
      continue;
    }
    F.carpet({
      put,
      x0: x0 + 0.2,
      z0: z0 + 0.45,
      x1: x0 + ROOM_W - 0.2,
      z1: z0 + deep - 0.15,
      colour: colours.rugs[r % colours.rugs.length],
    });
    G.lowShelf({ put, x: x0 + 0.25, z: z0 + 0.27 });
    G.lowShelf({ put, x: x0 + ROOM_W - 0.95, z: z0 + 0.27 });
    // Across the side wall's end too, so the corner is filled.
    if (row) wall({ put, along: 'x', at: z0, a: x0 - (col ? T / 2 : 0), b: x0 + ROOM_W + T / 2 });
    wall({ put, along: 'x', at: z0 + deep, a: x0 - (col ? T / 2 : 0), b: x0 + ROOM_W + T / 2, gap: mid });
    wall({ put, along: 'z', at: x0 + ROOM_W, a: z0, b: z0 + deep });
  }
  desks({ put, people, spot });

  underRooms({ put, under: leftD, leftW, cols, colours, sofaRight: layout.sofaRight });
  // Tiles inside the door, up to the founder's desk.
  F.carpet({ put, x0: hall + 0.15, z0: floor - 0.6, x1: hall + hallW - 0.15, z1: d, colour: TILE });

  founderDesk({ put, at: { door, floor } });

  sections.forEach((s, i) => {
    const [above, below] = [sections[i - 1], sections[i + 1]];
    const at = { rx, w, z: s.z, d: s.d, end: below ? s.z + s.d : floor, last: !below, colours };
    // Each divider once: inside the kitchen below it, after the meeting room above it, else before the room below it.
    const top = above && above.kind !== 'meeting' ? () => divide({ put, z: s.z, rx, w, pair: [above.kind, s.kind] }) : undefined;
    if (s.kind === 'kitchen') kitchen(put, at, top);
    else {
      top?.();
      if (s.kind === 'meeting') meeting(put, at);
      else lounge({ put, places, people, at: { ...at, sofaRows, sofaCols } });
    }
    if (s.kind === 'meeting' && below) divide({ put, z: below.z, rx, w, pair: [s.kind, below.kind] });
  });

  const box = shell(w, d, door);
  const made = makingOf(put, box);
  const room: Room = {
    w,
    d,
    wallH: WALL_H,
    people,
    blocks: [...box, ...blocks],
    places,
    seats,
    entry: [door + DOOR_W / 2, d - SQUARE / 2],
    made,
  };
  return layout.flip ? mirrored(room) : room;
}

/** What stands on desk `i` of `n` people's: a plant on every third, else a mug; nothing on the hire desk. */
const decoOf = (i: number, n: number): D.Deco => {
  if (i >= n) return 'none';
  return i % 3 === 0 ? 'plant' : 'mug';
};

/** Each person's desk at `spot(i)`, and after the last the empty desk where the founder hires. */
export function desks({
  put,
  people,
  spot,
}: {
  put: Put;
  people: Person[];
  spot: (i: number) => { x: number; z: number; down?: boolean };
}) {
  for (let i = 0; i <= people.length; i++) {
    const { x, z, down } = spot(i);
    D.workDesk({ put, x, z, seat: i, down, deco: decoOf(i, people.length) });
  }
}

/** The founder's desk ahead of the `door`, its left square the door's, three squares before the front wall's `floor`, and the team's board
 *  inside the door. */
export function founderDesk({ put, at }: { put: Put; at: { door: number; floor: number } }) {
  D.founderDesk({ put, x: at.door + DOOR_W / 2 - CHAIR_MID / 2, z: at.floor - sq(3) });
  D.teamBoard({ put, door: at.door, floor: at.floor });
}

type Placed = { kind: Section; z: number; d: number };
/** The rooms beside the hall top to bottom, each with where it starts and how deep it is; the spare depth goes to the meeting room and
 *  the lounge, so the kitchen keeps its size. */
function sectionsOf({ order, meets, spare, sofaRows }: { order: Section[]; meets: boolean; spare: number; sofaRows: number }): Placed[] {
  const kinds = order.filter((k) => meets || k !== 'meeting');
  // Its own depth, then its share of the spare, added in that order so the arrangement as first drawn keeps its exact numbers.
  const depth = (k: Section): [number, number] =>
    k === 'kitchen'
      ? [KITCHEN_D, 0]
      : k === 'meeting'
        ? [MEETING_D, toEdge(spare / 2)]
        : [LOUNGE_TOP + sofaRows * SOFA_ROW, meets ? spare - toEdge(spare / 2) : spare];
  let z = 0;
  return kinds.map((kind) => {
    const [own, more] = depth(kind);
    const placed = { kind, z, d: own + more };
    z = z + own + more;
    return placed;
  });
}

/** Between two rooms beside the hall: a wall along the kitchen, open from the hall wall to the lounge; glass between the meeting room and the
 *  lounge. */
function divide({ put, z, rx, w, pair }: { put: Put; z: number; rx: number; w: number; pair: Section[] }) {
  if (pair.includes('kitchen'))
    return wall({ put, along: 'x', at: z, a: rx - T / 2, b: w, gap: pair.includes('lounge') ? rx + DOORWAY / 2 : undefined });
  const [z0, z1] = [z - T / 2, z + T / 2];
  put({ from: [rx + T / 2, 0, z0], to: [w, 0.06, z1], kind: 'frame', part: 'glass:meeting', solid: true });
  put({
    from: [rx + T / 2, 0.06, z0 + 0.04],
    to: [w, WALL_H - 0.02, z1 - 0.04],
    kind: 'glass',
    part: 'glass:meeting',
    colour: [196, 226, 244],
    pattern: 0,
  });
  for (let x = rx + T / 2; x < w; x += 0.9) put({ from: [x, 0.06, z0], to: [x + 0.04, WALL_H, z1], kind: 'frame', part: 'glass:meeting' });
}

/** A room beside the hall: from z to `end`, d deep, between rx and w; `last` when it reaches the front wall. */
export type At = { rx: number; w: number; z: number; d: number; end: number; last: boolean; colours: Colours };
/** The wall between the hall and a room beside it, with its doorway. */
const hallWall = (put: Put, { rx, z, d, end, last }: At) =>
  wall({ put, along: 'z', at: rx, a: z - T / 2, b: last ? end + FRONT - T : end + T / 2, gap: toEdge(z + d / 2) });

/** The meeting room, behind glass. */
function meeting(put: Put, at: At) {
  const { rx, w, z, d } = at;
  F.carpet({ put, x0: rx + 0.3, z0: z + 0.45, x1: w - 0.3, z1: z + d - 0.2, colour: at.colours.meeting });
  const len = w - rx - sq(5);
  G.table({ put, x: rx + sq(2), z: toEdge(z + d / 2) + sq(1), len, deep: 0.6, per: Math.round(len / sq(5)) * 3 });
  hallWall(put, at);
}

/** The lounge: rows of two sofas and an armchair on a rug, a coffee table before them; each resting with no prompt cache on its own seat. */
export function lounge({
  put,
  places,
  people,
  at,
}: {
  put: Put;
  places: Place[];
  people: Person[];
  at: At & { sofaRows: number; sofaCols?: number };
}) {
  const { rx, w, z: lz, d, colours, sofaCols = 1 } = at;
  F.carpet({ put, x0: rx + 0.2, z0: lz + 0.4, x1: w - 0.2, z1: lz + d - 0.15, colour: colours.lounge });
  const spot = (g: number) => ({ left: rx + (g % sofaCols) * GROUP_W, z: lz + LOUNGE_TOP + Math.floor(g / sofaCols) * SOFA_ROW });
  for (let g = 0; g < at.sofaRows * sofaCols; g++) {
    const { left, z } = spot(g);
    const sofa = left + sq(1);
    F.sofa({ put, x: sofa, z, fabric: colours.sofa, seat: g * SEATS });
    F.sofa({ put, x: sofa + SOFA, z, fabric: colours.sofa, seat: g * SEATS + 2 });
    G.armchair({ put, x: left + sq(8), z, colour: colours.sofa, seat: g * SEATS + 4 });
    F.coffeeTable({ put, x: sofa + sq(2), z: z + sq(2) });
  }
  people.forEach((p, i) => {
    if (placeOf(p) !== 'sofa') return;
    const [g, k] = [Math.floor(i / SEATS), i % SEATS];
    const { left, z: row } = spot(g);
    const [sofa, arm] = [left + sq(1), left + sq(8)];
    const z = row - SOFA_SIT;
    // Four on the two sofas, the fifth in the armchair.
    places.push({ person: p, x: k < 4 ? sofa + Math.floor(k / 2) * SOFA + 0.27 + (k % 2) * 0.48 : arm + 0.25, z, how: 'sofa' });
  });
}

/** The kitchen: tiles, a counter and fridge on its back wall, a dining table; `top` draws the divider over it, on its tiles. */
export function kitchen(put: Put, at: At, top?: () => void) {
  const { rx, w, z, end } = at;
  F.carpet({ put, x0: rx, z0: z, x1: w, z1: end, colour: TILE });
  top?.();
  hallWall(put, at);
  G.counter({ put, x: rx + sq(1), z: z + sq(1) + 0.02, len: sq(5) });
  G.fridge({ put, x: rx + sq(7), z: z + sq(1) + 0.02 });
  for (let x = rx + sq(2); x + sq(4) < w; x += sq(7)) G.table({ put, x, z: z + sq(5), len: sq(4), deep: 0.55, per: 2 });
}

/** The floor under the team rooms, clear of their doors: a sofa corner at one end, a table between each two, a printer and a water
 *  cooler at the other. */
function underRooms({
  put,
  under,
  leftW,
  cols,
  colours,
  sofaRight,
}: {
  put: Put;
  under: number;
  leftW: number;
  cols: number;
  colours: Colours;
  sofaRight: boolean;
}) {
  // The left end's x, or where a piece from..from + width at the left end stands at the right end.
  const at = (from: number, width = 0) => (sofaRight ? leftW - from - width : from);
  // Clear of the front wall, which stands over the last of the floor.
  F.carpet({ put, x0: at(0.1, 1.2), z0: under + 0.2, x1: at(0.1, 1.2) + 1.2, z1: under + sq(3.5), colour: colours.rugs[2] });
  F.sofa({ put, x: at(0, SOFA), z: under + sq(2), fabric: colours.nook });
  F.coffeeTable({ put, x: at(0, sq(2)) + 0.04, z: under + sq(3) + 0.03 });
  for (let c = 0; c + 1 < cols; c++) G.table({ put, x: (c + 1) * ROOM_W - sq(2), z: under + sq(2.5), len: sq(4), deep: 0.5, per: 2 });
  G.printer({ put, x: sofaRight ? sq(1) : leftW - sq(3), z: under + sq(1) });
  G.cooler({ put, x: sofaRight ? 0.08 : leftW - sq(1) + 0.08, z: under + sq(1) });
}

/** A team-room slot with no room: a rug, a sofa and a bookcase. */
function nook({ put, x0, z0, deep, colours }: { put: Put; x0: number; z0: number; deep: number; colours: Colours }) {
  F.carpet({ put, x0: x0 + 0.7, z0: z0 + 1.0, x1: x0 + ROOM_W - 0.7, z1: z0 + deep - 0.7, colour: colours.rugs[3] });
  F.sofa({ put, x: x0 + sq(3), z: z0 + sq(3), fabric: colours.nook });
  F.coffeeTable({ put, x: x0 + sq(3) + 0.16, z: z0 + sq(5) });
  F.bookcase({ put, x: x0 + ROOM_W - sq(2), z: z0 + 0.3 });
}

/** The box: floor, slab, outer walls, a long window over the left and middle,
 *  and the front wall with its door, drawn over the people. */
export function shell(w: number, d: number, door: number): Block[] {
  const h = WALL_H;
  const b: Block[] = [
    { from: [0, -0.01, 0], to: [w, 0, d], kind: 'floor' },
    { from: [-T, -SLAB, -T], to: [w + T, -0.01, d], kind: 'slab' },
    { from: [-T, 0, -T], to: [w + T, h, 0], kind: 'wall', part: WALLS },
    { from: [-T, 0, 0], to: [0, h, d], kind: 'side', part: WALLS },
    { from: [w, 0, 0], to: [w + T, h, d], kind: 'side', part: WALLS },
    { from: [-T, 0, d - T], to: [door, h, d], kind: 'wall', part: FRONT_PART, solid: true },
    { from: [door + DOOR_W, 0, d - T], to: [w + T, h, d], kind: 'wall', part: FRONT_PART, solid: true },
    { from: [door, DOOR_H, d - T], to: [door + DOOR_W, h, d], kind: 'wall', part: FRONT_PART },
    { from: [door, 0, d - 0.05], to: [door + DOOR_W, DOOR_H, d - 0.01], kind: 'door', tag: DOOR },
    { from: [door + 0.06, 0.55, d - 0.055], to: [door + DOOR_W - 0.06, 0.85, d - 0.005], kind: 'glass', tag: DOOR },
  ];
  const [wx0, wx1] = [0.3, w - 0.3];
  const panes = Math.max(1, Math.round((wx1 - wx0) / 0.89));
  const pane = (wx1 - wx0 - 0.05) / panes;
  b.push({ from: [wx0, 0.4, -0.02], to: [wx1, 0.92, 0.01], kind: 'frame' });
  for (let k = 0; k < panes; k++) {
    const gx = wx0 + 0.05 + k * pane;
    b.push({ from: [gx, 0.45, -0.019], to: [gx + pane - 0.05, 0.87, 0.02], kind: 'glass' });
  }
  return b;
}
