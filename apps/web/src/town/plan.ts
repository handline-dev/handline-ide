// A team's office as rooms: team rooms of up to six desks on the left, two rooms deep with a corridor between, a hall down the middle with
// the founder's desk ahead of the door, and on the right a glass meeting room, the lounge whose sofas the idle sit on, and a kitchen. A
// slot of the team rooms with no room becomes a nook, and the floor under them a corner with a sofa, so no floor stays bare. A compact
// office keeps only the team rooms, a walkway under them and, right of the hall, a coffee counter over the lounge. Its layout (layout.ts)
// may mirror it, reorder the rooms beside the hall, colour it otherwise and swap the ends of the floor under the team rooms.
import * as F from '#src/town/furniture.ts';
import * as G from '#src/town/furnish.ts';
import { layoutOf, mirrored, type Colours, type Layout, type Section } from '#src/town/layout.ts';
import type { House, Person } from '#src/town/model.ts';
import {
  AT_DESK,
  CHAIR_MID,
  DOOR,
  DOOR_H,
  DOOR_W,
  FRONT,
  FRONT_H,
  FRONT_PART,
  HIRE_DESK,
  LIT,
  MY_CHAIR,
  MY_DESK,
  paperDesk,
  PLAN_BOARD,
  pen,
  screenOf,
  SLAB,
  SOFA_ROW,
  WALL_H,
  WALL_T as T,
  type Block,
  type Place,
  type Put,
  type Room,
} from '#src/town/room.ts';

type RGB = [number, number, number];

const PITCH = 0.734;
const PER = 3; // desks to a row in a team room
const SEATS = 5; // to a lounge row: two sofas and an armchair
const SIDE = 0.5; // the walkway either side of a team room's desks
const ROOM_W = SIDE + PER * PITCH + SIDE;
const ROW1 = 1.0; // a team room's first row's desk front, from its back wall
const ROW2 = 2.45;
const ROOM_D = 3.45;
const CORRIDOR = 1.0;
const HALL = 1.7;
const RIGHT_W = 3.6;
const MEETING_D = 2.5; // with the kitchen, leaves two lounge rows beside two team rooms
const KITCHEN_D = 2.7;
const UNDER = 2.0; // the floor under the team rooms, before the front wall
const WALKWAY = 1.0; // a compact office's floor under the team rooms
const COFFEE_D = 1.3; // a compact office's coffee counter, over its lounge
const DOORWAY = 0.9;
const LOW = 0.3; // the walls inside: low, so the rooms read as rooms and nobody behind one hides
const LOUNGE_TOP = 1.2; // the lounge's depth before its sofa rows
const TILE: RGB = [244, 230, 210];

const rug = (put: Put, x0: number, z0: number, x1: number, z1: number, colour: RGB) => put([x0, 0, z0], [x1, 0.006, z1], 'rug', { colour });
/** A wall along x at z (or along z at x), from a to b, open for a doorway centred at `gap`. */
function wall(put: Put, along: 'x' | 'z', at: number, a: number, b: number, gap?: number, h = LOW) {
  const spans =
    gap === undefined
      ? [[a, b]]
      : [
          [a, gap - DOORWAY / 2],
          [gap + DOORWAY / 2, b],
        ];
  for (const [s, e] of spans) {
    if (e - s < 0.05) continue;
    if (along === 'x') put([s, 0, at], [e, h, at + T], 'wall', { part: `wall:${at},${s}`, solid: true });
    else put([at, 0, s], [at + T, h, e], 'side', { part: `side:${at},${s}`, solid: true });
  }
}

const roomsOf = (people: number) => Math.max(1, Math.ceil((people + 1) / (2 * PER)));
/** Whether an office of `people` has a meeting room: a team of one room has none, its lounge coming first. */
export const hasMeeting = (people: number) => roomsOf(people) > 1;

/** How much an office holds besides its team rooms: `roomy` a meeting room, a kitchen and a corner under the rooms too. */
export type Density = 'compact' | 'roomy';

export function planOf(
  house: House,
  dark: ReadonlySet<string> = new Set(),
  layout: Layout = layoutOf(0),
  density: Density = 'roomy',
): Room {
  const { colours } = layout;
  const roomy = density === 'roomy';
  const people = house.lead ? [house.lead, ...house.people.filter((p) => p !== house.lead)] : house.people;
  // Resting while its prompt cache lives, an agent stays at its desk with its chair turned to the camera; after, it goes to a sofa.
  const turned = (p: Person) => p.activity === 'resting' && p.cached;
  const seated = (p: Person) => AT_DESK.includes(p.activity) || turned(p);
  const rooms = roomsOf(people.length);
  const rows = rooms > 1 ? 2 : 1;
  const cols = Math.ceil(rooms / rows);
  const leftW = cols * ROOM_W + (cols - 1) * T;
  const leftD = rows * ROOM_D + (rows - 1) * CORRIDOR;
  const hall = leftW + T;
  const rx = hall + HALL + T;
  const w = rx + RIGHT_W;
  const meets = roomy && hasMeeting(people.length);
  const fixed = roomy ? (meets ? MEETING_D + T : 0) + LOUNGE_TOP + T + KITCHEN_D : COFFEE_D + LOUNGE_TOP;
  // Each has its own sofa seat, in team order, so one getting up moves nobody else; there are sofas for the whole team, so the office
  // keeps its shape as people rest.
  const sofaRows = Math.max(1, Math.ceil(people.length / SEATS));
  const rightD = fixed + sofaRows * SOFA_ROW;
  const floor = Math.max(leftD + (roomy ? UNDER : WALKWAY), rightD);
  // Compact, the lounge alone under the coffee counter, down to the front wall.
  const sections: Placed[] = roomy
    ? sectionsOf(layout.order, meets, floor - rightD, sofaRows)
    : [{ kind: 'lounge', z: COFFEE_D, d: floor - COFFEE_D }];
  const d = floor + FRONT;
  const door = hall + HALL / 2 - DOOR_W / 2;
  const places: Place[] = [];
  const { blocks, put } = pen();

  const desk = (x: number, z: number, tag: string, n: number) => paperDesk(put, x, z, tag, n);
  // The desks shared out evenly over the rooms, the hire desk counted.
  const each = Math.ceil((people.length + 1) / rooms);
  const slot = (room: number, j: number) => {
    const [col, row] = [Math.floor(room / rows), room % rows];
    const x0 = col * (ROOM_W + T);
    const z0 = row * (ROOM_D + CORRIDOR);
    return { x: x0 + SIDE + (j % PER) * PITCH, z: z0 + (j < PER ? ROW1 : ROW2) };
  };
  const spot = (i: number) => slot(Math.floor(i / each), i % each);

  // The team rooms: a rug under the desks, a low shelf on the back wall and plants in the corners; the door in the front wall, before the
  // desks, onto the corridor or the floor under the rooms.
  for (let r = 0; r < cols * rows; r++) {
    const [col, row] = [Math.floor(r / rows), r % rows];
    const x0 = col * (ROOM_W + T);
    const z0 = row * (ROOM_D + CORRIDOR);
    const mid = x0 + ROOM_W / 2;
    if (r >= rooms) {
      nook(put, x0, z0, colours);
      continue;
    }
    rug(put, x0 + 0.2, z0 + 0.45, x0 + ROOM_W - 0.2, z0 + ROOM_D - 0.15, colours.rugs[r % colours.rugs.length]);
    G.lowShelf(put, x0 + 0.25, z0 + 0.27);
    G.lowShelf(put, x0 + ROOM_W - 0.95, z0 + 0.27);
    F.plant(put, x0 + ROOM_W / 2, z0 + 0.22, 0, 0.6);
    if (row) wall(put, 'x', z0 - T, x0 - (col ? T : 0), x0 + ROOM_W);
    wall(put, 'x', z0 + ROOM_D, x0 - (col ? T : 0), x0 + ROOM_W, mid);
    wall(put, 'z', x0 + ROOM_W, z0, z0 + ROOM_D);
  }
  people.forEach((p, i) => {
    const { x, z } = spot(i);
    const chair = `chair:${p.key}`;
    desk(x, z, `desk:${p.key}`, p.queue);
    const lit = LIT.includes(p.activity) && !dark.has(p.key);
    F.screen(put, x + 0.17, z - 0.2, F.DESK_TOP, lit, lit && p.activity === 'working' ? screenOf(p.key) : undefined);
    F.keyboard(put, x + 0.22, z - 0.08, F.DESK_TOP, 0.34);
    if (i % 3 === 0) F.plant(put, x + 0.07, z - 0.3, F.DESK_TOP, 0.24);
    else G.mug(put, x + 0.06 + (i % 2) * 0.03, z - 0.14, F.DESK_TOP, i);
    F.chair(put, x + 0.225, z + 0.3, chair, turned(p));
    if (seated(p)) places.push({ person: p, x: x + CHAIR_MID, z: z + 0.2, how: 'desk', chair, turned: turned(p) });
  });
  const hire = spot(people.length);
  desk(hire.x, hire.z, HIRE_DESK, 0);
  F.screen(put, hire.x + 0.17, hire.z - 0.2, F.DESK_TOP, false);
  F.keyboard(put, hire.x + 0.22, hire.z - 0.08, F.DESK_TOP, 0.34);
  F.chair(put, hire.x + 0.225, hire.z + 0.3, HIRE_DESK);
  // A plant where a room has no desk, so its floor is not bare.
  for (let r = 0; r < rooms; r++) {
    for (let j = Math.min(each, people.length + 1 - r * each); j < 2 * PER; j++)
      F.plant(put, slot(r, j).x + 0.37, slot(r, j).z - 0.2, 0, 0.6);
  }

  if (roomy) underRooms(put, leftD + T, leftW, cols, colours, layout.sofaRight);
  // Tiles inside the door, up to the founder's desk.
  rug(put, hall + 0.15, floor - 0.6, hall + HALL - 0.15, d, TILE);

  // The hall: plants down its sides, the founder's desk ahead of the door, plants either side of it.
  // Plants down the hall's sides, none before a doorway into the meeting room or the kitchen.
  const doorways = sections.filter((s) => s.kind !== 'lounge').map((s) => s.z + s.d / 2);
  for (let z = 0.4; z < floor - 2.5; z += 2.4) {
    F.plant(put, hall + 0.22, z, 0, 0.8);
    if (doorways.every((g) => Math.abs(z + 1.2 - g) > DOORWAY)) F.plant(put, rx - T - 0.22, z + 1.2, 0, 0.7);
  }
  // At the hall's far end, the floor plan the founder picks the office's layout at.
  G.planBoard(put, hall + 0.45, 0.4, PLAN_BOARD);
  const mine = { x: door + DOOR_W / 2 - CHAIR_MID, z: floor - 0.9 };
  desk(mine.x, mine.z, MY_DESK, house.decisions.length);
  F.screen(put, mine.x + 0.17, mine.z - 0.2, F.DESK_TOP, false);
  F.keyboard(put, mine.x + 0.22, mine.z - 0.08, F.DESK_TOP);
  F.chair(put, mine.x + 0.225, mine.z + 0.3, MY_CHAIR);
  // Whoever is starting stands beside the founder's desk, one on each side within the hall, a row further back for every two more.
  const stand = [hall + 0.24, hall + HALL - 0.24];
  people
    .filter((p) => p.activity === 'waking')
    .forEach((p, i) => places.push({ person: p, x: stand[i % 2], z: mine.z + 0.25 - Math.floor(i / 2) * 0.45, how: 'door' }));

  if (!roomy) {
    rug(put, rx, 0, w, COFFEE_D, TILE);
    G.counter(put, rx + 0.3, 0.42, 1.9);
    G.fridge(put, rx + 2.45, 0.42);
  }
  sections.forEach((s, i) => {
    const [above, below] = [sections[i - 1], sections[i + 1]];
    const at = { rx, w, z: s.z, d: s.d, end: below ? s.z + s.d : floor, last: !below, colours };
    // Each divider once: inside the kitchen below it, after the meeting room above it, else before the room below it.
    const top = above && above.kind !== 'meeting' ? () => divide(put, s.z - T, rx, w, [above.kind, s.kind]) : undefined;
    if (s.kind === 'kitchen') kitchen(put, at, top);
    else {
      top?.();
      if (s.kind === 'meeting') meeting(put, at);
      else lounge(put, places, people, { ...at, sofaRows });
    }
    if (s.kind === 'meeting' && below) divide(put, below.z - T, rx, w, [s.kind, below.kind]);
  });

  const all = [...shell(w, d, door), ...blocks];
  const room: Room = { w, d, wallH: WALL_H, people, blocks: all, places, entry: [door + DOOR_W / 2, d - 0.45] };
  return layout.flip ? mirrored(room) : room;
}

type Placed = { kind: Section; z: number; d: number };
/** The rooms beside the hall top to bottom, each with where it starts and how deep it is; the spare depth goes to the meeting room and
 *  the lounge, so the kitchen keeps its size. */
function sectionsOf(order: Section[], meets: boolean, spare: number, sofaRows: number): Placed[] {
  const kinds = order.filter((k) => meets || k !== 'meeting');
  // Its own depth, then its share of the spare, added in that order so the arrangement as first drawn keeps its exact numbers.
  const depth = (k: Section): [number, number] =>
    k === 'kitchen'
      ? [KITCHEN_D, 0]
      : k === 'meeting'
        ? [MEETING_D, spare / 2]
        : [LOUNGE_TOP + sofaRows * SOFA_ROW, meets ? spare / 2 : spare];
  let z = 0;
  return kinds.map((kind) => {
    const [own, more] = depth(kind);
    const placed = { kind, z, d: own + more };
    z = z + own + more + T;
    return placed;
  });
}

/** Between two rooms beside the hall: a wall along the kitchen, open by the hall to the lounge; glass between the meeting room and the
 *  lounge. */
function divide(put: Put, z: number, rx: number, w: number, pair: Section[]) {
  if (pair.includes('kitchen')) return wall(put, 'x', z, rx - T, w, pair.includes('lounge') ? rx + 0.5 : undefined);
  put([rx, 0, z], [w, 0.06, z + T], 'frame', { part: 'glass:meeting', solid: true });
  put([rx, 0.06, z + 0.04], [w, 0.4, z + T - 0.04], 'glass', { part: 'glass:meeting', colour: [196, 226, 244], pattern: 0 });
  for (let x = rx; x < w; x += 0.9) put([x, 0.06, z], [x + 0.04, 0.42, z + T], 'frame', { part: 'glass:meeting' });
}

/** A room beside the hall: from z to `end`, d deep, between rx and w; `last` when it reaches the front wall. */
type At = { rx: number; w: number; z: number; d: number; end: number; last: boolean; colours: Colours };
/** The wall between the hall and a room beside it, with its doorway. */
const hallWall = (put: Put, { rx, z, d, end, last }: At) => wall(put, 'z', rx - T, z, last ? end + FRONT - T : end, z + d / 2);

/** The meeting room, behind glass. */
function meeting(put: Put, at: At) {
  const { rx, w, z, d } = at;
  rug(put, rx + 0.3, z + 0.45, w - 0.3, z + d - 0.2, at.colours.meeting);
  G.table(put, rx + 0.8, z + d / 2 + 0.35, 2.0, 0.6, 3);
  F.plant(put, w - 0.3, z + 0.3, 0, 0.7);
  F.plant(put, rx + 0.3, z + d - 0.35, 0, 0.55);
  hallWall(put, at);
}

/** The lounge: rows of two sofas and an armchair on a rug, a coffee table before them; each resting with no prompt cache on its own seat. */
function lounge(put: Put, places: Place[], people: Person[], at: At & { sofaRows: number }) {
  const { rx, w, z: lz, d, colours } = at;
  rug(put, rx + 0.2, lz + 0.4, w - 0.2, lz + d - 0.15, colours.lounge);
  for (let r = 0; r < at.sofaRows; r++) {
    const z = lz + 1.0 + r * SOFA_ROW;
    F.sofa(put, rx + 0.3, z, colours.sofa);
    F.sofa(put, rx + 1.28, z, colours.sofa);
    G.armchair(put, rx + 2.6, z + 0.2, colours.sofa);
    F.coffeeTable(put, rx + 0.95, z + 0.74);
  }
  people.forEach((p, i) => {
    if (p.activity !== 'resting' || p.cached) return;
    const [r, k] = [Math.floor(i / SEATS), i % SEATS];
    const z = lz + 1.0 + r * SOFA_ROW;
    // Four on the two sofas, the fifth in the armchair.
    places.push({ person: p, x: k < 4 ? rx + 0.57 + k * 0.48 : rx + 2.85, z: k < 4 ? z - 0.13 : z + 0.07, how: 'sofa' });
  });
  F.plant(put, w - 0.3, lz + 0.35, 0, 0.75);
}

/** The kitchen: tiles, a counter and fridge on its back wall, a dining table; `top` draws the divider over it, on its tiles. */
function kitchen(put: Put, at: At, top?: () => void) {
  const { rx, w, z, end } = at;
  rug(put, rx, z, w, end, TILE);
  top?.();
  hallWall(put, at);
  G.counter(put, rx + 0.3, z + 0.42, 1.9);
  G.fridge(put, rx + 2.45, z + 0.42);
  F.plant(put, w - 0.3, z + 0.3, 0, 0.6);
  G.table(put, rx + 0.9, z + 1.7, 1.6, 0.55, 2);
  F.plant(put, rx + 0.3, end - 0.3, 0, 0.6);
}

/** The floor under the team rooms, clear of their doors: a sofa corner at one end, a table between each two, a printer and a water
 *  cooler at the other. */
function underRooms(put: Put, under: number, leftW: number, cols: number, colours: Colours, sofaRight: boolean) {
  // The left end's x, or where a piece from..from + width at the left end stands at the right end.
  const at = (from: number, width = 0) => (sofaRight ? leftW - from - width : from);
  rug(put, at(0.1, 1.2), under + 0.55, at(0.1, 1.2) + 1.2, under + 2.0, colours.rugs[2]);
  F.sofa(put, at(0.15, 0.98), under + 1.2, colours.nook);
  F.coffeeTable(put, at(0.3, 0.66), under + 1.75);
  F.plant(put, at(0.25), under + 0.6, 0, 0.75);
  for (let c = 0; c + 1 < cols; c++) G.table(put, c * (ROOM_W + T) + ROOM_W / 2 + (ROOM_W + T) / 2 - 0.6, under + 1.3, 1.2, 0.5, 2);
  G.printer(put, sofaRight ? 0.5 : leftW - 0.95, under + 0.65);
  G.cooler(put, sofaRight ? 0.2 : leftW - 0.4, under + 0.55);
}

/** A team-room slot with no room: a rug, a sofa and plants. */
function nook(put: Put, x0: number, z0: number, colours: Colours) {
  rug(put, x0 + 0.7, z0 + 1.0, x0 + ROOM_W - 0.7, z0 + ROOM_D - 0.7, colours.rugs[3]);
  F.sofa(put, x0 + 1.0, z0 + 1.6, colours.nook);
  F.coffeeTable(put, x0 + 1.16, z0 + 2.35);
  F.plant(put, x0 + 0.4, z0 + 0.4, 0, 0.8);
  F.plant(put, x0 + ROOM_W - 0.4, z0 + 0.4, 0, 0.65);
  F.bookcase(put, x0 + ROOM_W - 0.6, z0 + 0.3);
}

/** The box: floor, slab, outer walls, a long window over the left and middle, and the front wall with its door, drawn over the people. */
function shell(w: number, d: number, door: number): Block[] {
  const h = WALL_H;
  const b: Block[] = [
    { from: [0, -0.01, 0], to: [w, 0, d], kind: 'floor' },
    { from: [-T, -SLAB, -T], to: [w + T, -0.01, d], kind: 'slab' },
    { from: [-T, 0, -T], to: [w + T, h, 0], kind: 'wall', part: 'back' },
    { from: [-T, 0, 0], to: [0, h, d], kind: 'side', part: 'left' },
    { from: [w, 0, 0], to: [w + T, h, d], kind: 'side', part: 'right' },
    { from: [-T, 0, d - T], to: [door, FRONT_H, d], kind: 'wall', part: FRONT_PART, solid: true },
    { from: [door + DOOR_W, 0, d - T], to: [w + T, FRONT_H, d], kind: 'wall', part: FRONT_PART, solid: true },
    { from: [door, DOOR_H, d - T], to: [door + DOOR_W, FRONT_H, d], kind: 'wall', part: FRONT_PART },
    { from: [door, 0, d - 0.05], to: [door + DOOR_W, DOOR_H, d - 0.01], kind: 'door', tag: DOOR },
    { from: [door + 0.06, 0.55, d - 0.055], to: [door + DOOR_W - 0.06, 0.85, d - 0.005], kind: 'glass', tag: DOOR },
  ];
  const [wx0, wx1] = [0.3, w - 0.3];
  const panes = Math.max(1, Math.round((wx1 - wx0) / 0.89));
  const pane = (wx1 - wx0 - 0.05) / panes;
  b.push({ from: [wx0, 0.62, -0.02], to: [wx1, 1.2, 0.01], kind: 'frame' });
  for (let k = 0; k < panes; k++) {
    const gx = wx0 + 0.05 + k * pane;
    b.push({ from: [gx, 0.67, -0.019], to: [gx + pane - 0.05, 1.15, 0.02], kind: 'glass' });
  }
  return b;
}
