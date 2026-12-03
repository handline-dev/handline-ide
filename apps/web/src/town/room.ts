// An office as a 3D room, in metres (scene3d.ts draws it, people.ts puts the people in): the parts every office is built of, and the
// one-box room of the HQ and of a compact team office. A cut-open box with the back wall at z = 0: the people on the left, and on the
// right two rooms, each parted from it by a low wall with a doorway in the middle: the rest room at the back, and at the front the way
// in, the founder's desk ahead of the door. A roomy team office is plan.ts; furniture is in furniture.ts.
import type { Activity } from '#src/layout/agentList.ts';
import * as F from '#src/town/furniture.ts';
import type { House, Person } from '#src/town/model.ts';
import { placeOf } from '#src/town/steady.ts';

export type Kind =
  | 'floor'
  | 'slab'
  | 'wall'
  | 'side'
  | 'glass'
  | 'frame'
  | 'sill'
  | 'door'
  | 'baseboard'
  | 'paper'
  | 'road'
  | 'walk'
  | 'grass'
  | 'lane'
  | 'lit'
  | 'win'
  | 'trunk'
  | 'leaf'
  | 'thing'
  | 'rug';
/** A plain box: its two corners and what it is; boxes of one `part` are one object, outlined only around the whole. */
/** `colour` and `top` (its upward faces) set a block's colours over its kind's, `pattern` its surface (scene3d.ts); `round` makes it a
 *  cylinder filling the box along that axis. */
export type Block = {
  from: [number, number, number];
  to: [number, number, number];
  kind: Kind;
  part?: string;
  tag?: string;
  colour?: [number, number, number];
  top?: [number, number, number];
  pattern?: number;
  round?: 'x' | 'y' | 'z';
  /** The founder walks round it. */
  solid?: boolean;
  /** Drawn as this piece of a model (models.gen.ts: its name and which coloured part), fitted into the block's box. */
  model?: [string, number];
};
/** Where a person is: on a desk chair (its tag), on a sofa, or standing (`door`, as one starting does inside the door, and the HQ's
 *  people do); (x, z) on the floor. */
export type Place = {
  person: Person;
  x: number;
  z: number;
  how: 'desk' | 'sofa' | 'door';
  chair?: string;
  turned?: boolean;
  down?: boolean;
};
/** A place's name, different once the desk or sofa stands elsewhere. */
export const seatName = (p: Place) => `${p.how}:${p.x.toFixed(2)},${p.z.toFixed(2)}`;
/** `entry`: where the founder comes in, inside the door. */
/** `distance`, `pitch` and `personPx`: how far the camera stands, in metres, how steeply it looks down, in radians, and how many
 *  pixels tall a person is drawn (view.ts). */
export type Room = {
  distance?: number;
  /** Where across the room the camera stands, in metres; its middle when left out. */
  eye?: number;
  /** The whole range the camera moves across, when it moves: the picture is the same size from anywhere in it (view.ts). */
  eyes?: [number, number];
  pitch?: number;
  /** How far the grounds round it reach, in metres, which the picture takes in (yard.ts). */
  yard?: number;
  personPx?: number;
  w: number;
  d: number;
  wallH: number;
  people: Person[];
  blocks: Block[];
  places: Place[];
  entry: [number, number];
  /** The HQ's spot where the next agent hired would stand (fit.ts). */
  join?: [number, number];
};

/** Blocks gathered by `put`, in metres. */
export function pen() {
  const blocks: Block[] = [];
  const put = (block: Block) => blocks.push(block);
  return { blocks, put };
}
export type Put = ReturnType<typeof pen>['put'];

/** The outer walls' height, all four alike so they meet level: low, as the front one is seen face on, from the side the founder
 *  comes in by. */
export const WALL_H = 1.0;
export const WALL_T = 0.12;
/** The squares an office is laid out on and walked by, in metres: half a desk, one person wide. Every wall runs along their edges, every
 *  piece stands on whole squares, and everyone walks from one square's middle to the next. */
export const SQUARE = 0.367;
/** `n` squares, in metres. */
export const sq = (n: number) => n * SQUARE;
/** The middle of the square `v` is in, along one axis. */
export const onSquare = (v: number) => (Math.floor(v / SQUARE + 1e-6) + 0.5) * SQUARE;
/** The squares' edge nearest `v`. */
export const toEdge = (v: number) => Math.round(v / SQUARE) * SQUARE;
export const SLAB = 0.22;
const PITCH = sq(2); // a desk, two squares: from one person standing to the next in a row
/** From a desk's left edge to the middle of its chair, where its sitter is. */
export const CHAIR_MID = sq(1);
/** From a desk's front edge to its sitter. */
export const SEAT_Z = 0.2;
const FIRST = sq(4); // the first row of people, or of a team's benches
const ROW = sq(5); // from one bench to the next, with room for the names between
const SEATS = 4; // on two sofas side by side
/** Where the second sofa of a row starts: a sofa takes three squares. */
export const SOFA = sq(3);
export const SOFA_ROW = sq(5);
const PAIR = 2 * SOFA + sq(1); // from one pair of sofas in a row to the next
export const DOOR_W = 0.55;
export const DOOR_H = 0.95;
export const FRONT = sq(2); // the floor the front wall covers seen from above, added to the room's depth so nobody sits under it
const DOORWAY = sq(2); // the opening in the middle of each right room's wall to the left
const LOUNGE = sq(4); // the sofas, clear of the coffee corner
const MINE_D = sq(3); // from the founder's desk's front edge to the front wall's floor
const ENTRY = sq(2) + MINE_D; // the way in, from the rest room's wall to the front wall's floor
const STAND_ROW = sq(2); // from one row of standing people to the next
const SHEET_T = 0.022; // one paper of a stack
const MOST_SHEETS = 14; // a stack stops growing here, however long the queue
/** The founder's desk's tag; it holds the founder's decisions. */
export const MY_DESK = 'desk:you';
/** The founder's chair's tag. */
export const MY_CHAIR = 'chair:you';
/** The tag of the empty desk a team's office keeps for the next agent, and of its chair: a click there hires one. */
export const HIRE_DESK = 'desk:hire';
/** The tag of the stack of papers on a desk (by the desk's tag): its queued tasks, or the founder's decisions. */
export const papersOf = (desk: string) => `papers:${desk.slice('desk:'.length)}`;
/** The tag of a working agent's screen, whose picture moves (monitors.tsx). */
export const screenOf = (key: string) => `screen:${key}`;
/** The tag of the board inside a team's door: a click there shows the team's page. */
export const TEAM_BOARD = 'board:team';
/** The tag of the door the founder comes in and goes out by; a building's in the city is `door:<its key>`. */
export const DOOR = 'door';
export const FRONT_PART = 'wall:front';
/** The part every other wall shares, so walls that meet join as one, with no line where they meet. */
export const WALLS = 'walls';
/** Whether a block is the front wall or its door, which an office draws over the people (Inside.tsx). */
export const inFront = (b: Block) => b.part === FRONT_PART || b.tag === DOOR;

/** A desk at (x, z) with a stack of `n` papers on its back right corner, each a little askew. */
export function paperDesk({ put, x, z, tag, n }: { put: Put; x: number; z: number; tag: string; n: number }) {
  F.desk({ put, x, z, tag });
  for (let k = 0; k < Math.min(n, MOST_SHEETS); k++) {
    const [dx, dz] = [((k * 37) % 5) * 0.006, ((k * 23) % 3) * 0.006];
    const y = F.DESK_TOP + k * SHEET_T;
    put({ from: [x + 0.57 + dx, y, z - 0.37 + dz], to: [x + 0.7 + dx, y + SHEET_T, z - 0.2 + dz], kind: 'paper', tag: papersOf(tag) });
  }
}

/** A team's board just inside its `door`, right of it, before the front wall's `floor`, facing out: two posts and a cork panel with papers
 *  pinned on it, on short legs. Who reads it stands behind it (people.ts). */
export function teamBoard(put: Put, door: number, floor: number) {
  const [x0, x1, z] = [door + DOOR_W + 0.08, door + DOOR_W + 0.58, floor - 0.3];
  const post = { colour: [92, 84, 76] as [number, number, number], tag: TEAM_BOARD, part: TEAM_BOARD };
  for (const x of [x0, x1 - 0.04]) put({ from: [x, 0, z - 0.03], to: [x + 0.04, 0.95, z + 0.03], kind: 'thing', ...post, solid: true });
  put({ from: [x0, 0.4, z], to: [x1, 0.9, z + 0.04], kind: 'thing', colour: [176, 132, 88], tag: TEAM_BOARD, part: TEAM_BOARD });
  const papers: [number, number, [number, number, number]][] = [
    [0.05, 0.68, [250, 250, 244]],
    [0.2, 0.72, [252, 236, 140]],
    [0.34, 0.65, [190, 220, 250]],
    [0.1, 0.48, [252, 236, 140]],
    [0.27, 0.46, [250, 250, 244]],
  ];
  for (const [dx, y, colour] of papers)
    put({ from: [x0 + dx, y, z + 0.04], to: [x0 + dx + 0.12, y + 0.15, z + 0.05], kind: 'paper', colour, tag: TEAM_BOARD });
}

/** Whose screens are lit: working, or waiting for the founder. */
export const LIT: Activity[] = ['working', 'you'];

/** Its people, the lead first. */
const crew = (house: House) => (house.lead ? [house.lead, ...house.people.filter((p) => p !== house.lead)] : house.people);

/** The floor a one-box room's furniture needs, unwidened and in metres: the left's (its benches or standing rows) and the right
 *  column's (the rest room's sofas over the way in), the room as deep as the deeper; and `open`, the floor inside them nothing uses, in
 *  square metres. */
export function needOf(house: House, cols: number, pairs = 1) {
  const n = crew(house).length;
  const hq = house.hq === true;
  // One desk or spot more than it has people: where the founder hires, or where the next one pinned stands.
  const rows = Math.max(1, Math.ceil((n + 1) / cols));
  // Each has its own sofa seat, in team order, so one getting up moves nobody else; there are sofas for the whole team.
  const sofaRows = hq ? 1 : Math.max(1, Math.ceil(n / (SEATS * pairs)));
  const last = FIRST + (rows - 1) * (hq ? STAND_ROW : ROW);
  const sofas = LOUNGE + (sofaRows - 1) * SOFA_ROW + sq(4); // the rest room's least depth
  // The left's last row past its desks, the sofa seats nobody has, and the way in past one pair's width, which holds only the founder's desk.
  const open =
    (rows * cols - n - 1) * PITCH * (hq ? STAND_ROW : ROW) +
    (hq ? 0 : (sofaRows * SEATS * pairs - n) * (SOFA / 2) * SOFA_ROW) +
    (pairs - 1) * PAIR * ENTRY;
  const left = { across: sq(2) + cols * PITCH + sq(2), deep: last + sq(4) };
  const right = { across: sq(1) + pairs * PAIR, deep: sofas + ENTRY };
  return { sofaRows, sofas, open, left, right };
}

/** An office as one box: on the left a team's benches of `cols` desks (the lead first, and an empty one where the founder hires) or
 *  the HQ's people (the pinned agents) standing `cols` to a row with room for one more; right of them the rest room at the back, its rows
 *  of `pairs` pairs of sofas, and the way in at the front, the founder's desk ahead of the door, each half the depth unless the sofas need
 *  more. `fit` widens the left by `w` metres and makes the room at least `d` deep (fit.ts shapes it). Where each agent is: steady.ts
 *  placeOf; the screens of `dark` stay dark, still walking to their desks. */
export function roomOf({
  house,
  cols,
  fit = { w: 0, d: 0 },
  dark = new Set(),
  pairs = 1,
}: {
  house: House;
  cols: number;
  fit?: { w: number; d: number };
  dark?: ReadonlySet<string>;
  pairs?: number;
}): Room {
  const people = crew(house);
  const hq = house.hq === true;
  const { sofaRows, sofas, left, right } = needOf(house, cols, pairs);
  const x0 = sq(2);
  // Right of the left a column of two rooms: the rest room at the back, and the way in under it with the door in the middle.
  const col = x0 + cols * PITCH + sq(2) + toEdge(fit.w);
  const lounge = col + sq(1);
  const w = lounge + pairs * PAIR; // the last pair's gap is the room's edge
  // On a square's middle, as the founder walks.
  const door = onSquare((col + w) / 2) - DOOR_W / 2;
  const d = Math.max(Math.ceil(fit.d / SQUARE - 1e-6) * SQUARE, FRONT + Math.max(left.deep, right.deep));
  // The two rooms share the column's depth half and half, the rest room more only when its sofas need it.
  const rest = Math.max(sofas, toEdge((d - FRONT) / 2));
  const { blocks, put } = pen();
  const places: Place[] = hq
    ? people.map((p, i) => ({
        person: p,
        x: x0 + CHAIR_MID - sq(0.5) + (i % cols) * PITCH,
        z: FIRST - sq(0.5) + Math.floor(i / cols) * STAND_ROW,
        how: 'door',
      }))
    : benches({ put, people, cols, x0, dark });

  // The founder's desk, with a paper for every decision waiting on the founder and an empty chair: ahead of the door, its left square
  // the door's, in the middle of its room's depth, but never nearer the door than MINE_D.
  const mine = { x: door + DOOR_W / 2 - CHAIR_MID / 2, z: Math.min(d - FRONT - MINE_D, toEdge((rest + d - FRONT) / 2) + sq(1)) };
  paperDesk({ put, x: mine.x, z: mine.z, tag: MY_DESK, n: house.decisions.length });
  F.screen({ put, x: mine.x + 0.17, z: mine.z - 0.2, y: F.DESK_TOP, lit: false });
  F.keyboard({ put, x: mine.x + 0.22, z: mine.z - 0.08, y: F.DESK_TOP });
  F.chair({ put, x: mine.x + 0.225, z: mine.z + 0.3, tag: MY_CHAIR });
  if (!hq) teamBoard(put, door, d - FRONT);

  // The rest room: rows of pairs of sofas, a rug and a coffee table before each pair, SEATS to a pair; a coffee corner on its back wall.
  for (let r = 0; r < sofaRows; r++)
    for (let g = 0; g < pairs; g++) {
      const [x, z] = [lounge + g * PAIR, LOUNGE + r * SOFA_ROW];
      F.rug(put, x + 0.2, z + 1.0);
      F.sofa({ put, x, z });
      F.sofa({ put, x: x + SOFA, z });
      F.coffeeTable(put, x + sq(2), z + sq(2));
    }
  F.cabinet(put, lounge + sq(1), 0.47);
  F.coffeeMachine({ put, x: lounge + sq(1) + 0.1, z: 0.32, y: 0.45 });
  F.cabinet(put, lounge + sq(1) + 0.43, 0.47);
  // Along the back wall on the left: a bookcase.
  F.bookcase(put, 0.05, 0.32);
  if (!hq) {
    people.forEach((p, i) => {
      if (placeOf(p) !== 'sofa') return;
      const z = LOUNGE + Math.floor(i / (SEATS * pairs)) * SOFA_ROW - 0.13;
      const [g, k] = [Math.floor(i / SEATS) % pairs, i % SEATS];
      places.push({ person: p, x: lounge + g * PAIR + Math.floor(k / 2) * SOFA + 0.27 + (k % 2) * 0.48, z, how: 'sofa' });
    });
    // Whoever is starting stands beside the founder's desk, two on each side, clear of the door, a row further back for every four more.
    const stand = [mine.x - sq(0.5), mine.x - sq(1.5), mine.x + sq(2.5), mine.x + sq(3.5)];
    people
      .filter((p) => placeOf(p) === 'door')
      // Never past the rest room's wall: more than fit stand on foot as near as the way in has room for (ground.ts onSquares).
      .forEach((p, i) =>
        places.push({ person: p, x: stand[i % 4], z: Math.max(rest + sq(0.5), mine.z + sq(0.5) - Math.floor(i / 4) * sq(1)), how: 'door' }),
      );
  }

  const all = [...shell({ w, d, door, col }), ...rightRooms({ col, w, d, rest }), ...blocks];
  return { w, d, wallH: WALL_H, people, blocks: all, places, entry: [door + DOOR_W / 2, d - SQUARE / 2] };
}

/** A team's benches: a desk, screen, keyboard and chair per agent with its queue in papers, a plant on every other desk, and after the
 *  last the empty desk where the founder hires; laid out as if it were not there, so nobody's moves for it. Who sits there. */
function benches({
  put,
  people,
  cols,
  x0,
  dark,
}: {
  put: Put;
  people: Person[];
  cols: number;
  x0: number;
  dark: ReadonlySet<string>;
}): Place[] {
  const places: Place[] = [];
  const at = (i: number) => [x0 + (i % cols) * PITCH, FIRST + Math.floor(i / cols) * ROW];
  people.forEach((p, i) => {
    const [x, z] = at(i);
    const chair = `chair:${p.key}`;
    const turned = placeOf(p) === 'turned';
    paperDesk({ put, x, z, tag: `desk:${p.key}`, n: p.queue });
    const lit = LIT.includes(p.activity) && !dark.has(p.key);
    F.screen({ put, x: x + 0.17, z: z - 0.2, y: F.DESK_TOP, lit, tag: lit && p.activity === 'working' ? screenOf(p.key) : undefined });
    F.keyboard({ put, x: x + 0.22, z: z - 0.08, y: F.DESK_TOP, mouse: 0.34 });
    if (i % 2 === 0) F.plant({ put, x: x + 0.07, z: z - 0.3, y: F.DESK_TOP, size: 0.24 });
    F.chair({ put, x: x + 0.225, z: z + 0.3, tag: chair, turned: turned });
    if (placeOf(p) === 'desk' || turned) places.push({ person: p, x: x + CHAIR_MID, z: z + SEAT_Z, how: 'desk', chair, turned });
  });
  const [hx, hz] = at(people.length);
  paperDesk({ put, x: hx, z: hz, tag: HIRE_DESK, n: 0 });
  F.screen({ put, x: hx + 0.17, z: hz - 0.2, y: F.DESK_TOP, lit: false });
  F.keyboard({ put, x: hx + 0.22, z: hz - 0.08, y: F.DESK_TOP, mouse: 0.34 });
  F.chair({ put, x: hx + 0.225, z: hz + 0.3, tag: HIRE_DESK });
  return places;
}

/** The low walls of the right rooms: the rest room's to the way in, and the one between both rooms and the left, from the back wall
 *  to the front wall, open into each room (the front wall's cover is not the room's). */
function rightRooms({ col, w, d, rest }: { col: number; w: number; d: number; rest: number }): Block[] {
  const side = (z0: number, z1: number): Block => ({
    from: [col - WALL_T / 2, 0, z0],
    to: [col + WALL_T / 2, WALL_H, z1],
    kind: 'side',
    part: WALLS,
    solid: true,
  });
  /** The wall along [z0, z1] with the doorway centred at `mid`. */
  const opened = (z0: number, z1: number, mid: number) => [side(z0, mid - DOORWAY / 2), side(mid + DOORWAY / 2, z1)];
  return [
    { from: [col - WALL_T / 2, 0, rest - WALL_T / 2], to: [w, WALL_H, rest + WALL_T / 2], kind: 'wall', part: WALLS, solid: true },
    // Into the rest room before its first sofas, along the way between them and their table.
    ...opened(0, rest, LOUNGE + sq(1)),
    ...opened(rest, d - WALL_T, toEdge((rest + d - FRONT) / 2)),
  ];
}

/** The box itself: floor on a slab, four walls (palette.ts darkens their tops), a long window over the left, a baseboard, and the
 *  front wall with the door the founder comes up through. The front wall's blocks are `inFront`: an office draws them as a layer of their
 *  own over the people. */
function shell({ w, d, door, col }: { w: number; d: number; door: number; col: number }): Block[] {
  const [t, h] = [WALL_T, WALL_H];
  const b: Block[] = [
    { from: [0, -0.01, 0], to: [w, 0, d], kind: 'floor' },
    { from: [-t, -SLAB, -t], to: [w + t, -0.01, d], kind: 'slab' },
    { from: [-t, 0, -t], to: [w + t, h, 0], kind: 'wall', part: WALLS },
    { from: [-t, 0, 0], to: [0, h, d], kind: 'side', part: WALLS },
    { from: [w, 0, 0], to: [w + t, h, d], kind: 'side', part: WALLS },
    { from: [0, 0, 0], to: [w, 0.06, 0.09], kind: 'baseboard' },
    { from: [-t, 0, d - t], to: [door, h, d], kind: 'wall', part: FRONT_PART, solid: true },
    { from: [door + DOOR_W, 0, d - t], to: [w + t, h, d], kind: 'wall', part: FRONT_PART, solid: true },
    { from: [door, DOOR_H, d - t], to: [door + DOOR_W, h, d], kind: 'wall', part: FRONT_PART },
    { from: [door, 0, d - 0.05], to: [door + DOOR_W, DOOR_H, d - 0.01], kind: 'door', tag: DOOR },
    { from: [door + 0.06, 0.55, d - 0.055], to: [door + DOOR_W - 0.06, 0.85, d - 0.005], kind: 'glass', tag: DOOR },
  ];
  // The window spans the left's back wall from the bookcase to near the rest room, in panes of about 0.9 m.
  const [wx0, wx1] = [1.15, col - 0.3];
  const panes = Math.max(1, Math.round((wx1 - wx0) / 0.89));
  const pane = (wx1 - wx0 - 0.05) / panes;
  b.push({ from: [wx0, 0.42, -0.02], to: [wx1, 0.92, 0.01], kind: 'frame' });
  for (let k = 0; k < panes; k++) {
    const gx = wx0 + 0.05 + k * pane;
    b.push({ from: [gx, 0.47, -0.019], to: [gx + pane - 0.05, 0.87, 0.02], kind: 'glass' });
  }
  b.push({ from: [wx0 - 0.05, 0.36, 0], to: [wx1 + 0.05, 0.42, 0.08], kind: 'sill' });
  return b;
}
