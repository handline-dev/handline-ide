// An office as a 3D room in metres (scene3d.ts draws it, people.ts adds people): parts every office uses, and the one-box room of the HQ
// and compact offices: people left; right, the rest room behind the way in with the founder's desk. Roomy offices are plan.ts.
import type { Activity } from '#src/layout/agentList.ts';
import * as F from '#src/town/furniture.ts';
import type { House, Person } from '#src/town/model.ts';
import * as D from '#src/town/desks.ts';
import { makingOf, type Context, type Making, type Recorder } from '#src/town/pieces.ts';
import type { Facing } from '#src/town/poses.ts';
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
/** Where a person is: on a desk chair (its tag), on a sofa, at a table with a laptop (an agent's temp, drawn as its agent `of`), or
 *  standing (`door`, as one starting does inside the door, and the HQ's people do); (x, z) on the floor. */
export type Place = {
  person: Person;
  x: number;
  z: number;
  how: 'desk' | 'sofa' | 'table' | 'door';
  /** On a sofa, the way it faces; the camera (`down`) when left out. */
  facing?: Facing;
  of?: string;
  chair?: string;
  turned?: boolean;
  down?: boolean;
};
/** How far behind a table's far chair one stands to talk to its sitter, in metres. */
export const TABLE_UP = 0.45;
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
  /** How it was drawn, as pieces (pieces.ts): what a layout the founder arranges starts from. */
  made?: Making;
};

/** Blocks gathered by `put`, in metres; `ctx`, what pieces that seat people draw from; `record`, kept as pieces (pieces.ts). */
export function pen(ctx?: Context, { record = false } = {}) {
  const blocks: Block[] = [];
  const rec: Recorder | undefined = record ? { depth: 0, marks: [] } : undefined;
  const put: Put = Object.assign((block: Block) => void blocks.push(block), { blocks, rec, ctx });
  return { blocks, put };
}
export type Put = ((block: Block) => void) & { blocks: Block[]; rec?: Recorder; ctx?: Context };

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
/** From a desk's far edge to one sitting across it, facing the camera. */
export const ACROSS_SEAT = 0.16;
const FIRST = sq(4); // the first row of people, or of a team's benches
const ROW = sq(5); // from one bench to the next, with room for the names between
const SEATS = 4; // on two sofas side by side
/** Where the second sofa of a row starts: a sofa takes three squares. */
export const SOFA = sq(3);
export const SOFA_ROW = sq(5);
/** From a sofa's or an armchair's front edge back to the one sitting on it. */
export const SOFA_SIT = 0.13;
const PAIR = 2 * SOFA + sq(1); // from one pair of sofas in a row to the next
export const DOOR_W = 0.55;
export const DOOR_H = 0.95;
export const FRONT = sq(2); // the floor the front wall covers seen from above, added to the room's depth so nobody sits under it
const DOORWAY = sq(2); // the opening in the middle of each right room's wall to the left
const LOUNGE = sq(4); // the sofas, clear of the coffee corner
const MINE_D = sq(3); // from the founder's desk's front edge to the front wall's floor
const ENTRY = sq(2) + MINE_D; // the way in, from the rest room's wall to the front wall's floor
const STAND_ROW = sq(2); // from one row of standing people to the next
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

/** Whose screens are lit: working, or waiting for the founder. */
export const LIT: Activity[] = ['working', 'you'];

/** Its people, the lead first. */
export const crew = (house: House) => (house.lead ? [house.lead, ...house.people.filter((p) => p !== house.lead)] : house.people);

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

/** An office as one box: left, `cols` desks (lead first, an empty one to hire) or the HQ's people; right, the rest room (`pairs` sofa
 *  pairs) behind the way in with the founder's desk. `fit` widens the left by `w` and deepens to `d` (fit.ts). Seats: steady.ts
 *  placeOf; screens of `dark` agents stay dark while they walk. */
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
  const places: Place[] = [];
  const ctx: Context = { people, dark, places, decisions: house.turn, hq };
  // The HQ is not arranged by hand: its people stand where this room puts them, so it keeps no pieces.
  const { blocks, put } = pen(ctx, { record: !hq });
  // A desk for each agent, a plant on every other one, and after the last the empty desk where the founder hires.
  if (hq)
    people.forEach((p, i) =>
      places.push({
        person: p,
        x: x0 + CHAIR_MID - sq(0.5) + (i % cols) * PITCH,
        z: FIRST - sq(0.5) + Math.floor(i / cols) * STAND_ROW,
        how: 'door',
      }),
    );
  else
    for (let i = 0; i <= people.length; i++)
      D.workDesk({ put, x: x0 + (i % cols) * PITCH, z: FIRST + Math.floor(i / cols) * ROW, seat: i, deco: i % 2 === 0 ? 'plant' : 'none' });

  // The founder's desk ahead of the door, its left square the door's, in the middle of its room's depth, never nearer the door than MINE_D.
  const mine = { x: door + DOOR_W / 2 - CHAIR_MID / 2, z: Math.min(d - FRONT - MINE_D, toEdge((rest + d - FRONT) / 2) + sq(1)) };
  D.founderDesk({ put, x: mine.x, z: mine.z, four: true, minZ: rest + sq(0.5) });
  if (!hq) D.teamBoard({ put, door: door, floor: d - FRONT });

  // The rest room: rows of pairs of sofas, a rug and a coffee table before each pair, SEATS to a pair; a coffee corner on its back wall.
  for (let r = 0; r < sofaRows; r++)
    for (let g = 0; g < pairs; g++) {
      const [x, z] = [lounge + g * PAIR, LOUNGE + r * SOFA_ROW];
      const seat = (r * pairs + g) * 4;
      F.rug({ put, x: x + 0.2, z: z + 1.0 });
      F.sofa({ put, x, z, seat });
      F.sofa({ put, x: x + SOFA, z, seat: seat + 2 });
      F.coffeeTable({ put, x: x + sq(2), z: z + sq(2) });
    }
  F.cabinet({ put, x: lounge + sq(1), z: 0.47 });
  F.coffeeMachine({ put, x: lounge + sq(1) + 0.1, z: 0.32, y: 0.45 });
  F.cabinet({ put, x: lounge + sq(1) + 0.43, z: 0.47 });
  // Along the back wall on the left: a bookcase.
  F.bookcase({ put, x: 0.05, z: 0.32 });
  if (!hq)
    people.forEach((p, i) => {
      if (placeOf(p) !== 'sofa') return;
      const z = LOUNGE + Math.floor(i / (SEATS * pairs)) * SOFA_ROW - SOFA_SIT;
      const [g, k] = [Math.floor(i / SEATS) % pairs, i % SEATS];
      places.push({ person: p, x: lounge + g * PAIR + Math.floor(k / 2) * SOFA + 0.27 + (k % 2) * 0.48, z, how: 'sofa' });
    });

  const box = [...shell({ w, d, door, col }), ...rightRooms({ col, w, d, rest })];
  const all = [...box, ...blocks];
  const made = hq ? undefined : makingOf(put, box);
  return { w, d, wallH: WALL_H, people, blocks: all, places, entry: [door + DOOR_W / 2, d - SQUARE / 2], made };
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
