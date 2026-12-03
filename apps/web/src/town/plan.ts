// A team's office as rooms: team rooms of up to six desks on the left, two rooms deep with a corridor between, a hall down the middle with
// the founder's desk ahead of the door, and on the right a glass meeting room, the lounge whose sofas the idle sit on, and a kitchen. A
// slot of the team rooms with no room becomes a nook, and the floor under them a corner with a sofa, so no floor stays bare: a roomy
// office (a compact one is one box, room.ts). Its layout (layout.ts) may mirror it, reorder the rooms beside the hall, colour it otherwise and swap the ends of the floor under the team rooms.
import * as F from '#src/town/furniture.ts';
import * as G from '#src/town/furnish.ts';
import { layoutOf, mirrored, type Colours, type Layout, type Section } from '#src/town/layout.ts';
import type { House, Person } from '#src/town/model.ts';
import { placeOf } from '#src/town/steady.ts';
import {
  CHAIR_MID,
  DOOR,
  DOOR_H,
  DOOR_W,
  FRONT,
  FRONT_PART,
  HIRE_DESK,
  LIT,
  MY_CHAIR,
  MY_DESK,
  paperDesk,
  pen,
  screenOf,
  SLAB,
  SEAT_Z,
  SOFA,
  SOFA_ROW,
  SQUARE,
  sq,
  teamBoard,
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
export const ROOM_D = sq(11);
export const CORRIDOR = sq(3);
export const HALL = sq(5);
const RIGHT_W = sq(10);
const MEETING_D = sq(7); // with the kitchen, leaves two lounge rows beside two team rooms
const KITCHEN_D = sq(7);
const UNDER = sq(5); // the floor under the team rooms, before the front wall
export const DOORWAY = sq(2);
export const LOUNGE_TOP = sq(3); // the lounge's depth before its sofa rows
export const TILE: RGB = [244, 230, 210];

export const rug = ({ put, x0, z0, x1, z1, colour }: { put: Put; x0: number; z0: number; x1: number; z1: number; colour: RGB }) =>
  put({ from: [x0, 0, z0], to: [x1, 0.006, z1], kind: 'rug', colour });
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

const roomsOf = (people: number) => Math.max(1, Math.ceil((people + 1) / (2 * PER)));
/** Whether an office of `people` has a meeting room: a team of one room has none, its lounge coming first. */
export const hasMeeting = (people: number) => roomsOf(people) > 1;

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
  const hallW = HALL + sq(extra);
  const { colours } = layout;
  const people = house.lead ? [house.lead, ...house.people.filter((p) => p !== house.lead)] : house.people;
  // Resting while its prompt cache lives, an agent stays at its desk with its chair turned to the camera; after, it goes to a sofa.
  const rooms = roomsOf(people.length);
  const rows = rooms > 1 ? 2 : 1;
  const cols = Math.ceil(rooms / rows);
  const leftW = cols * ROOM_W;
  const leftD = rows * ROOM_D + (rows - 1) * CORRIDOR;
  const hall = leftW;
  const rx = hall + hallW;
  const w = rx + RIGHT_W;
  const meets = hasMeeting(people.length);
  const fixed = (meets ? MEETING_D : 0) + LOUNGE_TOP + KITCHEN_D;
  // Each has its own sofa seat, in team order, so one getting up moves nobody else; there are sofas for the whole team, so the office
  // keeps its shape as people rest.
  const sofaRows = Math.max(1, Math.ceil(people.length / SEATS));
  const rightD = fixed + sofaRows * SOFA_ROW;
  const floor = Math.max(leftD + UNDER, rightD);
  const sections = sectionsOf({ order: layout.order, meets, spare: floor - rightD, sofaRows });
  const d = floor + FRONT;
  // On a square's middle, as the founder walks.
  const door = onSquare(hall + hallW / 2) - DOOR_W / 2;
  const places: Place[] = [];
  const { blocks, put } = pen();

  // The desks shared out evenly over the rooms, the hire desk counted.
  const each = Math.ceil((people.length + 1) / rooms);
  const slot = (room: number, j: number) => {
    const [col, row] = [Math.floor(room / rows), room % rows];
    const x0 = col * ROOM_W;
    const z0 = row * (ROOM_D + CORRIDOR);
    return { x: x0 + SIDE + (j % PER) * PITCH, z: z0 + (j < PER ? ROW1 : ROW2) };
  };
  const spot = (i: number) => slot(Math.floor(i / each), i % each);

  // The team rooms: a rug under the desks, a low shelf at each end of the back wall; the door in the front wall, before the
  // desks, onto the corridor or the floor under the rooms.
  for (let r = 0; r < cols * rows; r++) {
    const [col, row] = [Math.floor(r / rows), r % rows];
    const x0 = col * ROOM_W;
    const z0 = row * (ROOM_D + CORRIDOR);
    const mid = x0 + ROOM_W / 2;
    if (r >= rooms) {
      nook({ put, x0, z0, colours });
      continue;
    }
    rug({ put, x0: x0 + 0.2, z0: z0 + 0.45, x1: x0 + ROOM_W - 0.2, z1: z0 + ROOM_D - 0.15, colour: colours.rugs[r % colours.rugs.length] });
    G.lowShelf(put, x0 + 0.25, z0 + 0.27);
    G.lowShelf(put, x0 + ROOM_W - 0.95, z0 + 0.27);
    // Across the side wall's end too, so the corner is filled.
    if (row) wall({ put, along: 'x', at: z0, a: x0 - (col ? T / 2 : 0), b: x0 + ROOM_W + T / 2 });
    wall({ put, along: 'x', at: z0 + ROOM_D, a: x0 - (col ? T / 2 : 0), b: x0 + ROOM_W + T / 2, gap: mid });
    wall({ put, along: 'z', at: x0 + ROOM_W, a: z0, b: z0 + ROOM_D });
  }
  desks({ put, places, people, spot, dark });

  underRooms({ put, under: leftD, leftW, cols, colours, sofaRight: layout.sofaRight });
  // Tiles inside the door, up to the founder's desk.
  rug({ put, x0: hall + 0.15, z0: floor - 0.6, x1: hall + hallW - 0.15, z1: d, colour: TILE });

  founderDesk({ put, places, people, at: { door, floor, decisions: house.decisions.length } });

  sections.forEach((s, i) => {
    const [above, below] = [sections[i - 1], sections[i + 1]];
    const at = { rx, w, z: s.z, d: s.d, end: below ? s.z + s.d : floor, last: !below, colours };
    // Each divider once: inside the kitchen below it, after the meeting room above it, else before the room below it.
    const top = above && above.kind !== 'meeting' ? () => divide({ put, z: s.z, rx, w, pair: [above.kind, s.kind] }) : undefined;
    if (s.kind === 'kitchen') kitchen(put, at, top);
    else {
      top?.();
      if (s.kind === 'meeting') meeting(put, at);
      else lounge({ put, places, people, at: { ...at, sofaRows } });
    }
    if (s.kind === 'meeting' && below) divide({ put, z: below.z, rx, w, pair: [s.kind, below.kind] });
  });

  const all = [...shell(w, d, door), ...blocks];
  const room: Room = { w, d, wallH: WALL_H, people, blocks: all, places, entry: [door + DOOR_W / 2, d - SQUARE / 2] };
  return layout.flip ? mirrored(room) : room;
}

/** Each person's desk at `spot(i)`, with its screen lit while it works, and after the last the empty desk where the founder hires. */
export function desks({
  put,
  places,
  people,
  spot,
  dark,
}: {
  put: Put;
  places: Place[];
  people: Person[];
  spot: (i: number) => { x: number; z: number; down?: boolean };
  dark: ReadonlySet<string>;
}) {
  // Resting while its prompt cache lives, an agent stays at its desk with its chair turned to the camera; after, it goes to a sofa.
  const turned = (p: Person) => placeOf(p) === 'turned';
  people.forEach((p, i) => {
    const { x, z, down } = spot(i);
    const chair = `chair:${p.key}`;
    if (down) {
      // Across its desk, facing the camera: the screen's back toward us, the chair on the desk's far side, the sitter on its seat.
      const far = z - F.DESK_D;
      paperDesk({ put, x, z, tag: `desk:${p.key}`, n: p.queue });
      F.screenBack({ put, x: x + 0.17, z: z - 0.02, y: F.DESK_TOP });
      F.keyboard({ put, x: x + 0.22, z: far + 0.13, y: F.DESK_TOP });
      F.chair({ put, x: x + 0.225, z: far, tag: chair, turned: true });
      if (placeOf(p) === 'desk' || turned(p))
        places.push({ person: p, x: x + CHAIR_MID, z: far - 0.16, how: 'desk', chair, turned: true, down: true });
      return;
    }
    paperDesk({ put, x, z, tag: `desk:${p.key}`, n: p.queue });
    const lit = LIT.includes(p.activity) && !dark.has(p.key);
    F.screen({ put, x: x + 0.17, z: z - 0.2, y: F.DESK_TOP, lit, tag: lit && p.activity === 'working' ? screenOf(p.key) : undefined });
    F.keyboard({ put, x: x + 0.22, z: z - 0.08, y: F.DESK_TOP, mouse: 0.34 });
    if (i % 3 === 0) F.plant({ put, x: x + 0.07, z: z - 0.3, y: F.DESK_TOP, size: 0.24 });
    else G.mug({ put, x: x + 0.06 + (i % 2) * 0.03, z: z - 0.14, y: F.DESK_TOP, n: i });
    F.chair({ put, x: x + 0.225, z: z + 0.3, tag: chair, turned: turned(p) });
    if (placeOf(p) === 'desk' || turned(p))
      places.push({ person: p, x: x + CHAIR_MID, z: z + SEAT_Z, how: 'desk', chair, turned: turned(p) });
  });
  const hire = spot(people.length);
  paperDesk({ put, x: hire.x, z: hire.z, tag: HIRE_DESK, n: 0 });
  if (hire.down) {
    F.screenBack({ put, x: hire.x + 0.17, z: hire.z - 0.02, y: F.DESK_TOP });
    F.chair({ put, x: hire.x + 0.225, z: hire.z - F.DESK_D, tag: HIRE_DESK, turned: true });
    return;
  }
  F.screen({ put, x: hire.x + 0.17, z: hire.z - 0.2, y: F.DESK_TOP, lit: false });
  F.keyboard({ put, x: hire.x + 0.22, z: hire.z - 0.08, y: F.DESK_TOP, mouse: 0.34 });
  F.chair({ put, x: hire.x + 0.225, z: hire.z + 0.3, tag: HIRE_DESK });
}

/** The founder's desk ahead of the `door`, its left square the door's, three squares before the front wall's `floor`, and the team's board
 *  inside the door; whoever is starting stands beside the desk, one on each side, a row further back for every two more. */
export function founderDesk({
  put,
  places,
  people,
  at,
}: {
  put: Put;
  places: Place[];
  people: Person[];
  at: { door: number; floor: number; decisions: number };
}) {
  const mine = { x: at.door + DOOR_W / 2 - CHAIR_MID / 2, z: at.floor - sq(3) };
  paperDesk({ put, x: mine.x, z: mine.z, tag: MY_DESK, n: at.decisions });
  F.screen({ put, x: mine.x + 0.17, z: mine.z - 0.2, y: F.DESK_TOP, lit: false });
  F.keyboard({ put, x: mine.x + 0.22, z: mine.z - 0.08, y: F.DESK_TOP });
  F.chair({ put, x: mine.x + 0.225, z: mine.z + 0.3, tag: MY_CHAIR });
  teamBoard(put, at.door, at.floor);
  const stand = [mine.x - sq(0.5), mine.x + sq(2.5)];
  people
    .filter((p) => placeOf(p) === 'door')
    .forEach((p, i) => places.push({ person: p, x: stand[i % 2], z: mine.z + sq(0.5) - Math.floor(i / 2) * sq(1), how: 'door' }));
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
  rug({ put, x0: rx + 0.3, z0: z + 0.45, x1: w - 0.3, z1: z + d - 0.2, colour: at.colours.meeting });
  G.table({ put, x: rx + sq(2), z: toEdge(z + d / 2) + sq(1), len: sq(5), deep: 0.6, per: 3 });
  hallWall(put, at);
}

/** The lounge: rows of two sofas and an armchair on a rug, a coffee table before them; each resting with no prompt cache on its own seat. */
export function lounge({ put, places, people, at }: { put: Put; places: Place[]; people: Person[]; at: At & { sofaRows: number } }) {
  const { rx, w, z: lz, d, colours } = at;
  rug({ put, x0: rx + 0.2, z0: lz + 0.4, x1: w - 0.2, z1: lz + d - 0.15, colour: colours.lounge });
  const [sofa, arm] = [rx + sq(1), rx + sq(8)];
  for (let r = 0; r < at.sofaRows; r++) {
    const z = lz + LOUNGE_TOP + r * SOFA_ROW;
    F.sofa({ put, x: sofa, z, fabric: colours.sofa });
    F.sofa({ put, x: sofa + SOFA, z, fabric: colours.sofa });
    G.armchair({ put, x: arm, z, colour: colours.sofa });
    F.coffeeTable(put, sofa + sq(2), z + sq(2));
  }
  people.forEach((p, i) => {
    if (placeOf(p) !== 'sofa') return;
    const [r, k] = [Math.floor(i / SEATS), i % SEATS];
    const z = lz + LOUNGE_TOP + r * SOFA_ROW - 0.13;
    // Four on the two sofas, the fifth in the armchair.
    places.push({ person: p, x: k < 4 ? sofa + Math.floor(k / 2) * SOFA + 0.27 + (k % 2) * 0.48 : arm + 0.25, z, how: 'sofa' });
  });
}

/** The kitchen: tiles, a counter and fridge on its back wall, a dining table; `top` draws the divider over it, on its tiles. */
export function kitchen(put: Put, at: At, top?: () => void) {
  const { rx, w, z, end } = at;
  rug({ put, x0: rx, z0: z, x1: w, z1: end, colour: TILE });
  top?.();
  hallWall(put, at);
  G.counter({ put, x: rx + sq(1), z: z + sq(1) + 0.02, len: sq(5) });
  G.fridge(put, rx + sq(7), z + sq(1) + 0.02);
  G.table({ put, x: rx + sq(2), z: z + sq(5), len: sq(4), deep: 0.55, per: 2 });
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
  rug({ put, x0: at(0.1, 1.2), z0: under + 0.2, x1: at(0.1, 1.2) + 1.2, z1: under + sq(3.5), colour: colours.rugs[2] });
  F.sofa({ put, x: at(0, SOFA), z: under + sq(2), fabric: colours.nook });
  F.coffeeTable(put, at(0, sq(2)) + 0.04, under + sq(3) + 0.03);
  for (let c = 0; c + 1 < cols; c++) G.table({ put, x: (c + 1) * ROOM_W - sq(2), z: under + sq(4), len: sq(4), deep: 0.5, per: 2 });
  G.printer(put, sofaRight ? sq(1) : leftW - sq(3), under + sq(2));
  G.cooler(put, sofaRight ? 0.08 : leftW - sq(1) + 0.08, under + sq(2));
}

/** A team-room slot with no room: a rug, a sofa and a bookcase. */
function nook({ put, x0, z0, colours }: { put: Put; x0: number; z0: number; colours: Colours }) {
  rug({ put, x0: x0 + 0.7, z0: z0 + 1.0, x1: x0 + ROOM_W - 0.7, z1: z0 + ROOM_D - 0.7, colour: colours.rugs[3] });
  F.sofa({ put, x: x0 + sq(3), z: z0 + sq(4), fabric: colours.nook });
  F.coffeeTable(put, x0 + sq(3) + 0.16, z0 + sq(6));
  F.bookcase(put, x0 + ROOM_W - sq(2), z0 + 0.3);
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
