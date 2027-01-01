// A team's office laid out wide: rooms each as big as what is in them, in rows of about the same length with a corridor across between
// them; the front row has the hall with the founder's desk and the door. fit.ts takes the number of rows whose picture comes nearest 4:3.
// Only a row's last room takes what the row lacks of the longest, so little floor stands bare.
import * as F from '#src/town/furniture.ts';
import * as G from '#src/town/furnish.ts';
import * as D from '#src/town/desks.ts';
import { makingOf, type Context, type Seat } from '#src/town/pieces.ts';
import { layoutOf, type Colours, type Layout } from '#src/town/layout.ts';
import type { House, Person } from '#src/town/model.ts';
import { CORRIDOR, desks, DOORWAY, HALL, PITCH, shell, SIDE, TILE, wall } from '#src/town/plan.ts';
import { bookcase, kit, kitTable, type KitAt } from '#src/town/kit.ts';
import { groupsOf, type Group } from '#src/town/byGroup.ts';
import type { Facing } from '#src/town/poses.ts';
import { placeOf } from '#src/town/steady.ts';
import type { GroupSign } from '#src/town/groupSigns.ts';
import {
  CHAIR_MID,
  crew,
  DOOR_W,
  FRONT,
  onSquare,
  pen,
  SQUARE,
  sq,
  WALL_H,
  WALL_T as T,
  type Place,
  type Put,
  type Room,
} from '#src/town/room.ts';

/** Desks to a room at most, laid out by head count, in one row. */
const DESKS = 6;
/** Desks to a team's room at most; a bigger team has two or more side by side, each with its name. */
const MOST = 12;
/** A team this big has a kitchen; a smaller one's office stays small. */
const KITCHEN_FROM = 4;
/** Every room's depth: a row of desks with their names, a lounge's sofas, a kitchen; one with a corridor before it has FRONT more. */
const ROOM_D = sq(9);
/** A pair of desks' front, from a team room's back wall. */
const POD = sq(5);
/** By team, every room is this much deeper, its desks as much farther from its back wall: the names over them leave the sign there clear. */
const SIGN_D = SQUARE;
/** The founder's desk's front, and the lead's beside it, from the hall's inner end: they face the door, their chairs clear of the corridor. */
const MINE_IN = sq(3);
/** The team's board's panel, before their desks' fronts: who reads it stands behind it, clear of the desks. */
const BOARD_OUT = sq(3);
const WIDTH = { meeting: sq(10), lounge: sq(10), kitchen: sq(12), hall: HALL };
type Kind = keyof typeof WIDTH | 'team';
/** Seats to a lounge group: a two-seat sofa on each side of a coffee table, facing it. */
const GROUP = 8;
/** A room: `w` wide. A team room's `seats`, whose desks it has in that order (the hire desk's is the number of people); `team`, which of
 *  the teams it is one of the rooms of, with its `name` for the sign on its wall; `beside`, in the front row beside the hall: those in no team. */
type Item = { kind: Kind; w: number; seats?: number[]; team?: number; name?: string; beside?: boolean };
/** A room as drawn: `n` of its kind side by side as one (lounge groups). */
type Box = Item & { n: number };

const range = (from: number, n: number) => Array.from({ length: n }, (_, i) => from + i);
/** A room of this many desks or fewer has them in one row, all facing the back wall: two face to face alone across a room looked odd. */
const ROW_UP_TO = 3;
const inRow = (desks: number) => desks <= ROW_UP_TO;
const teamRoom = (seats: number[]): Item => {
  const across = inRow(seats.length) ? seats.length : Math.ceil(seats.length / 2);
  return { kind: 'team', w: 2 * SIDE + across * PITCH, seats };
};

/** Rooms by head count: up to DESKS desks each, the hire desk counted, the desks shared out evenly. */
function byHeads(people: number): Item[] {
  const seats = people + 1;
  const teams = Math.max(1, Math.ceil(seats / DESKS));
  const each = Math.ceil(seats / teams);
  return Array.from({ length: teams }, (_, t) => {
    const desks = Math.min(each, seats - t * each);
    return teamRoom(range(t * each, desks));
  });
}

/** A room per team (a team with no name has no sign), as wide as its desks across, MOST desks at most to one, the desks shared out evenly; those in no team last, with the
 *  hire desk, to stand beside the hall. */
function byGroups(groups: Group[], people: number): Item[] {
  return groups.flatMap((g, team) => {
    const seats = g.name === null ? [...g.seats, people] : g.seats;
    const rooms = Math.ceil(seats.length / MOST);
    const each = Math.ceil(seats.length / rooms);
    return Array.from({ length: rooms }, (_, k): Item => {
      const room = { ...teamRoom(seats.slice(k * each, (k + 1) * each)), team };
      return g.name === null ? { ...room, beside: true } : { ...room, name: g.name };
    });
  });
}

/** The rooms of a team of `people`, in the order they fill the rows: its desks' rooms, by team when `groups`, else by head count; a
 *  meeting room once there are two of those; a lounge group of GROUP seats for every GROUP people, groups next to each other in a row one
 *  room; the kitchen once there are KITCHEN_FROM people. */
function roomsOf(people: number, groups: Group[] | null): Item[] {
  const desks = groups ? byGroups(groups, people) : byHeads(people);
  const one = (kind: keyof typeof WIDTH): Item => ({ kind, w: WIDTH[kind] });
  return [
    ...desks,
    ...(desks.length > 1 ? [one('meeting')] : []),
    ...Array.from({ length: loungesOf(people) }, () => one('lounge')),
    ...(people >= KITCHEN_FROM ? [one('kitchen')] : []),
  ];
}

const loungesOf = (people: number) => Math.max(1, Math.ceil(people / GROUP));

/** The carpet of the `k`th team room. */
const rugOf = ({ rugs }: Colours, k: number) => rugs[k % rugs.length];

const span = (items: Item[]) => items.reduce((a, k) => a + k.w, 0);

/** `all` in `rows` rows, filled in order; the front row has the hall, `more` wider, with those `beside` it, and every row between a way
 *  through. */
function rowsOf(all: Item[], rows: number, more = 0): Item[][] {
  const beside = all.filter((r) => r.beside);
  const rooms = all.filter((r) => !r.beside);
  rows = Math.min(rows, rooms.length);
  const out = beside.length ? balanced(rooms, rows, span(beside) + more) : filled(rooms, rows);
  // The hall in the front row; in every row between, a way through in its middle, so each corridor is reached from the door. Neither
  // parts a team's rooms, which stand side by side.
  out.forEach((row, r) => {
    const front = r === out.length - 1;
    if (r || out.length === 1) row.splice(middleGap(row), 0, ...(front ? beside : []), { kind: 'hall', w: HALL + (front ? more : 0) });
  });
  return out;
}

/** The place between `row`'s rooms nearest its middle that is not inside a team. */
function middleGap(row: Item[]): number {
  const mid = Math.floor(row.length / 2);
  const apart = (c: number) => c === 0 || c === row.length || row[c].team === undefined || row[c].team !== row[c - 1].team;
  const gaps = range(0, row.length + 1).filter(apart);
  return gaps.reduce((a, c) => (Math.abs(c - mid) < Math.abs(a - mid) ? c : a));
}

/** `rooms` in rows of about the same length, each filled in turn. */
function filled(rooms: Item[], rows: number): Item[][] {
  const long = (span(rooms) + HALL) / rows;
  const out: Item[][] = [[]];
  for (const room of rooms) {
    const row = out[out.length - 1];
    if (row.length && span(row) + room.w / 2 > long && out.length < rows) out.push([room]);
    else row.push(room);
  }
  return out;
}

/** `rooms` in order in `rows` rows (fewer when a team's rooms, kept in one row, leave no way to make that many), broken where the
 *  longest row is shortest, each counted with its way through and the front row with `front` more beside its hall. */
function balanced(rooms: Item[], rows: number, front: number): Item[][] {
  const more = (r: number, of: number) => (r || of === 1 ? HALL : 0) + (r === of - 1 ? front : 0);
  const apart = (c: number) => rooms[c].team === undefined || rooms[c].team !== rooms[c - 1].team;
  const best = { ends: [] as number[], long: Infinity };
  const tryFrom = (ends: number[], of: number) => {
    if (ends.length === of - 1) {
      const cuts = [0, ...ends, rooms.length];
      const long = Math.max(...cuts.slice(1).map((e, r) => span(rooms.slice(cuts[r], e)) + more(r, of)));
      if (long < best.long - 1e-6) Object.assign(best, { ends, long });
      return;
    }
    const from = (ends.at(-1) ?? 0) + 1;
    for (let c = from; c <= rooms.length - (of - 1 - ends.length); c++) if (apart(c)) tryFrom([...ends, c], of);
  };
  for (let of = rows; of >= 1 && best.long === Infinity; of--) tryFrom([], of);
  const cuts = [0, ...best.ends, rooms.length];
  return cuts.slice(1).map((e, r) => rooms.slice(cuts[r], e));
}

/** A row's rooms, lounge groups side by side made one, what the row lacks of the office's width `w` shared out over them on whole squares. */
function boxesOf(items: Item[], w: number): Box[] {
  const out: Box[] = [];
  for (const item of items) {
    const last = out.at(-1);
    if (item.kind === 'lounge' && last?.kind === 'lounge') {
      last.n++;
      last.w += item.w;
    } else out.push({ ...item, n: 1 });
  }
  const more = Math.floor((w - span(out)) / SQUARE / out.length + 1e-6) * SQUARE;
  out.forEach((b) => (b.w += more));
  out[out.length - 1].w += w - span(out);
  return out;
}

/** `rows`: how many rows of rooms (fit.ts picks the one whose picture comes nearest 4:3). */
export function planWide({
  house,
  dark = new Set(),
  layout = layoutOf(0),
  rows = 2,
}: {
  house: House;
  dark?: ReadonlySet<string>;
  layout?: Layout;
  rows?: number;
}): Room {
  const people = crew(house);
  const groups = groupsOf(house, people);
  // The lead, first of the crew, in no team sits at a desk beside the founder's in the hall, not alone in the room of those in no team.
  const hallLead = !!house.lead && !!groups?.at(-1)?.seats.includes(0);
  const roomed = hallLead ? groups?.map((g) => (g.name === null ? { ...g, seats: g.seats.filter((s) => s !== 0) } : g)) : groups;
  const kinds = rowsOf(roomsOf(people.length, roomed ?? null), rows, hallLead ? PITCH : 0);
  rows = kinds.length;
  const w = Math.max(...kinds.map(span));
  const deep = ROOM_D + (groups ? SIGN_D : 0);
  // A room with a corridor before it has its wall onto that standing over its floor's front as the front wall does: it is that much
  // deeper, so its desks' front chairs stand clear of that wall with the way past them, as in the front row.
  const inner = deep + FRONT;
  const pitch = inner + CORRIDOR;
  // A corridor after every row but the last, which reaches the front wall; one row alone has the corridor before the front wall.
  const floor = rows === 1 ? pitch : (rows - 1) * pitch + deep;
  const d = floor + FRONT;
  const places: Place[] = [];
  const seats: Seat[] = [];
  const ctx: Context = { people, dark, places, decisions: house.turn, seats };
  const { blocks, put } = pen(ctx, { record: true });
  let door = 0;
  let hallTop = 0;
  const teams: { x: number; z: number; seats: number[] }[] = [];
  const signs: GroupSign[] = [];
  let lounges = 0;

  kinds.forEach((row, r) => {
    const z = r * pitch;
    const last = rows > 1 && r === rows - 1;
    const roomD = last ? deep : inner;
    const onto = last ? z : z + roomD; // the wall onto the corridor
    let x = 0;
    boxesOf(row, w).forEach((box, i) => {
      let doorway: number | undefined;
      if (i) wall({ put, along: 'z', at: x, a: last ? z - T / 2 : z, b: last ? floor + FRONT - T : z + roomD });
      if (box.kind === 'hall') {
        if (r === rows - 1) {
          door = onSquare(x + box.w / 2) - DOOR_W / 2;
          hallTop = z;
          F.carpet({ put, x0: x + 0.15, z0: floor - 0.6, x1: x + box.w - 0.15, z1: d, colour: TILE });
        }
      } else {
        // A row between two corridors has its back wall on the one behind it.
        if (r && !last) wall({ put, along: 'x', at: z, a: x - (i ? T / 2 : 0), b: x + box.w + T / 2 });
        // A kitchen's counter runs along its back wall: one facing the corridor that way has its doorway past the counter's end.
        const gap = box.kind === 'kitchen' && last ? x + sq(9.5) : x + box.w / 2;
        wall({ put, along: 'x', at: onto, a: x - (i ? T / 2 : 0), b: x + box.w + T / 2, gap: onSquare(gap) });
        if (last) doorway = onSquare(gap);
      }
      if (box.kind === 'team') teams.push({ x, z, seats: box.seats ?? [] });
      if (box.name) {
        // Clear of the walls at its sides, on the inner face of the one behind: no team sits in the front row, whose doorways are in that one.
        const rug = rugOf(layout.colours, teams.length - 1);
        signs.push({ text: box.name, mid: x + box.w / 2, w: box.w - T, z: r ? z + T / 2 : z, rug });
      }
      for (let g = 0; g < box.n; g++) {
        const at = box.kind === 'lounge' ? x + g * WIDTH.lounge : x;
        const k = box.kind === 'lounge' ? lounges++ : teams.length - 1;
        const room = {
          kind: box.kind,
          x: at,
          z,
          w: box.kind === 'lounge' ? WIDTH.lounge : box.w,
          deep: roomD,
          front: last,
          doorway,
        };
        furnish({ put, places, people, at: room, colours: layout.colours, k });
      }
      x += box.w;
    });
  });
  // The founder's desk at the hall's inner end, its left square the door's, facing the door, the lead's on its left: the two see who comes
  // in and nobody walks into their chairs.
  const mine = { x: door + DOOR_W / 2 - CHAIR_MID / 2, z: hallTop + MINE_IN };
  // Each person's desk in turn, the team rooms filled one after another.
  const spot = (seat: number) => {
    if (hallLead && !seat) return { x: mine.x - PITCH, z: mine.z, down: true };
    const t = teams.find((r) => r.seats.includes(seat)) ?? teams[teams.length - 1];
    const i = t.seats.indexOf(seat);
    // Desks in pairs face to face: one across the pair facing the camera, the next facing the back wall. So the hire desk, after the last,
    // faces the back wall before someone's, or stands alone facing the camera; its sign never stands over a sitter. A small room's row
    // all face the back wall from the pairs' middle, so no more floor stands bare before them than behind.
    const row = inRow(t.seats.length);
    const [x, front] = [t.x + SIDE + (row ? i : Math.floor(i / 2)) * PITCH, t.z + POD + deep - ROOM_D];
    if (row) return { x, z: front - SQUARE };
    return i % 2 ? { x, z: front } : { x, z: front - SQUARE, down: true };
  };
  desks({ put, people, spot });
  D.founderDesk({ put, ...mine, down: true });
  // Before the lead's desk, on the founder's left, so the way from the door to the founder stays open.
  D.teamBoard({ put, ...D.boardAt(mine.x - PITCH / 2, mine.z + BOARD_OUT) });
  const box = shell(w, d, door);
  const made = makingOf(put, box);
  const entry: [number, number] = [door + DOOR_W / 2, d - SQUARE / 2];
  return { w, d, wallH: WALL_H, people, blocks: [...box, ...blocks], places, seats, entry, made, ...(signs.length ? { signs } : {}) };
}

/** What stands in a room of `kind` at x, its top at z, w wide; `k`, which of its kind it is. A team room's desks come after (desks).
 * `front`: in the front row, what stands at its front shows, no corridor wall before it; `doorway`: where the doorway in its back wall is,
 * which nothing stands in. Every piece stands on whole squares, counted from the room's corner, a negative column from its right. */
function furnish({
  put,
  places,
  people,
  at,
  colours,
  k,
}: {
  put: Put;
  places: Place[];
  people: Person[];
  at: { kind: Kind; x: number; z: number; w: number; deep: number; front: boolean; doorway?: number };
  colours: Colours;
  k: number;
}) {
  const { kind, x, z, w, deep, front, doorway } = at;
  const cols = Math.round(w / SQUARE);
  const back = Math.round(deep / SQUARE) - 1;
  const place = ({
    name,
    col,
    row,
    size,
    tall,
    y,
    draw = kit,
  }: {
    name: string;
    col: number;
    row: number;
    size: [number, number];
    tall: number;
    y?: number;
    draw?: (place: KitAt) => unknown;
  }) => {
    const x0 = x + sq(col < 0 ? cols + col : col);
    const open = doorway === undefined || row > 0 || x0 + sq(size[0]) <= doorway - DOORWAY / 2 + 1e-6 || x0 >= doorway + DOORWAY / 2 - 1e-6;
    if (open) draw({ put, name, x: x0, z: z + sq(row), size, tall, back: row === 0, y });
  };
  if (kind === 'team') {
    F.carpet({ put, x0: x + 0.2, z0: z + 0.45, x1: x + w - 0.2, z1: z + deep - 0.15, colour: rugOf(colours, k) });
    place({ name: 'bookcaseOpenLow', col: 0, row: 0, size: [2, 1], tall: 0.55, draw: bookcase });
    place({ name: 'pottedPlant', col: -1, row: 0, size: [1, 1], tall: 0.9 });
    if (front) {
      place({ name: 'trashcan', col: 0, row: back, size: [1, 1], tall: 0.3 });
      place({ name: 'plantSmall2', col: -1, row: back, size: [1, 1], tall: 0.55 });
    }
  } else if (kind === 'meeting') {
    F.carpet({ put, x0: x + 0.3, z0: z + 0.45, x1: x + w - 0.3, z1: z + deep - 0.2, colour: colours.meeting });
    G.table({ put, x: x + (w - sq(5)) / 2, z: z + sq(5), len: sq(5), deep: 0.6, per: 3 });
    // The screen on the back wall, centred over the table (on half squares then, in an odd width), or beside the doorway when that is there.
    const tv = doorway === undefined ? cols / 2 - 1 : Math.floor((doorway - DOORWAY / 2 - x) / SQUARE + 1e-6) - 2;
    place({ name: 'televisionModern', col: tv, row: 0, size: [2, 1], tall: 0.5, draw: kitTable });
    place({ name: 'pottedPlant', col: 0, row: 0, size: [1, 1], tall: 0.9 });
    place({ name: 'pottedPlant', col: -1, row: 0, size: [1, 1], tall: 0.9 });
  } else if (kind === 'kitchen') {
    F.carpet({ put, x0: x, z0: z, x1: x + w, z1: z + deep, colour: TILE });
    G.counter({ put, x: x + sq(1), z: z + sq(1) + 0.02, len: sq(5) });
    // On the counter's top, clear of its fruit bowl, sink and kettle.
    place({ name: 'kitchenCoffeeMachine', col: 2, row: 0, size: [1, 1], tall: 0.3, y: 0.45 });
    place({ name: 'kitchenMicrowave', col: 3, row: 0, size: [1, 1], tall: 0.25, y: 0.45 });
    G.fridge({ put, x: x + sq(7), z: z + sq(1) + 0.02 });
    G.cooler({ put, x: x + w - sq(1) + 0.08, z: z + sq(1) - 0.05 });
    G.table({ put, x: x + sq(2), z: z + sq(6), len: sq(4), deep: 0.55, per: 2 });
    G.table({ put, x: x + sq(7), z: z + sq(6), len: sq(4), deep: 0.55, per: 2 });
    if (front) place({ name: 'plantSmall2', col: 0, row: back, size: [1, 1], tall: 0.55 });
  } else if (kind === 'lounge') {
    loungeGroup({ put, places, people, x, z, deep, colours, k });
    place({ name: 'pottedPlant', col: 0, row: 0, size: [1, 1], tall: 0.9 });
    place({ name: 'bookcaseOpen', col: 2, row: 0, size: [2, 1], tall: 1.0, draw: bookcase });
    // In the corner between the back sofa and the right one, clear of the way in to the table beside it.
    place({ name: 'lampRoundFloor', col: 8, row: 2, size: [1, 1], tall: 1.1 });
    if (front) place({ name: 'pottedPlant', col: -1, row: back, size: [1, 1], tall: 0.9 });
  } else if (kind === 'hall' && front) place({ name: 'coatRackStanding', col: 0, row: back, size: [1, 1], tall: 1.1 });
}

/** The `k`th group of a lounge at x, its top at z: a coffee table with a sofa facing it on each side, its corners open to walk in by. The
 *  team's people are dealt round the office's groups in turn, so those resting with no prompt cache sit spread over every group and no
 *  group stands empty while another fills. */
function loungeGroup({
  put,
  places,
  people,
  x,
  z,
  deep,
  colours,
  k,
}: {
  put: Put;
  places: Place[];
  people: Person[];
  x: number;
  z: number;
  deep: number;
  colours: Colours;
  k: number;
}) {
  const groups = loungesOf(people.length);
  F.carpet({ put, x0: x + 0.2, z0: z + 0.4, x1: x + WIDTH.lounge - 0.2, z1: z + deep - 0.15, colour: colours.lounge });
  // The floor round the table: columns 3 to 7, rows 3 to 5; the sofas' fronts along its edges.
  const [mid, across, middle] = [x + sq(5.5), x + sq(5.5) - F.SOFA_W / 2, z + sq(4.5)];
  const sofas: { x: number; z: number; facing: Facing }[] = [
    { x: across, z: z + sq(3), facing: 'down' },
    { x: x + sq(3) - F.SOFA_D, z: middle + F.SOFA_W / 2, facing: 'right' },
    { x: x + sq(8), z: middle + F.SOFA_W / 2, facing: 'left' },
    { x: across, z: z + sq(6) + F.SOFA_D, facing: 'up' },
  ];
  // A side sofa's two sit one behind the other as the camera sees them: each side takes its far seat before the front sofa fills, its
  // near one last, so a group not full shows nobody half hidden.
  const all = sofas.map((s) => F.sofaSeats(s));
  const [top, left, right, front] = all.map((two) => [...two].sort((a, b) => a.z - b.z || a.x - b.x));
  const seats = [...top, left[0], right[0], ...front, left[1], right[1]];
  sofas.forEach((s, i) => {
    const [a, b] = all[i].map((seat) => seats.indexOf(seat) * groups + k);
    F.sofa({ put, ...s, fabric: colours.sofa, seat: [a, b] });
  });
  F.coffeeTable({ put, x: mid - 0.33, z: middle + 0.2 });
  people.forEach((p, i) => {
    const seat = i % groups === k ? seats[Math.floor(i / groups)] : undefined;
    if (placeOf(p) === 'sofa' && seat) places.push({ person: p, ...seat, how: 'sofa' });
  });
}
