// A team's office laid out wide: rooms each as big as what is in them, in rows of about the same length with a corridor across between
// them; the front row has the hall with the founder's desk and the door. fit.ts takes the number of rows whose picture comes nearest 4:3.
// Only a row's last room takes what the row lacks of the longest, so little floor stands bare.
import * as F from '#src/town/furniture.ts';
import * as G from '#src/town/furnish.ts';
import { makingOf, type Context } from '#src/town/pieces.ts';
import { layoutOf, type Colours, type Layout } from '#src/town/layout.ts';
import type { House, Person } from '#src/town/model.ts';
import { CORRIDOR, desks, DOORWAY, founderDesk, hasMeeting, HALL, PITCH, shell, SIDE, TILE, wall } from '#src/town/plan.ts';
import { bookcase, kit, type KitAt } from '#src/town/kit.ts';
import type { Facing } from '#src/town/poses.ts';
import { placeOf } from '#src/town/steady.ts';
import { crew, DOOR_W, FRONT, onSquare, pen, SQUARE, sq, WALL_H, WALL_T as T, type Place, type Put, type Room } from '#src/town/room.ts';

/** Desks to a team room at most, in one row. */
const DESKS = 6;
/** A team this big has a kitchen; a smaller one's office stays small. */
const KITCHEN_FROM = 4;
/** Every room's depth: a row of desks with their names, a lounge's sofas, a kitchen. */
const ROOM_D = sq(9);
/** A pair of desks' front, from a team room's back wall. */
const POD = sq(5);
const WIDTH = { meeting: sq(10), lounge: sq(10), kitchen: sq(12), hall: HALL };
type Kind = keyof typeof WIDTH | 'team';
/** Seats to a lounge group: a two-seat sofa on each side of a coffee table, facing it. */
const GROUP = 8;
/** A room: `w` wide; a team room's `desks`. */
type Item = { kind: Kind; w: number; desks?: number };
/** A room as drawn: `n` of its kind side by side as one (lounge groups). */
type Box = Item & { n: number };

/** The rooms of a team of `people`, in the order they fill the rows: team rooms of up to DESKS desks, the hire desk counted, the desks
 *  shared out evenly, each as wide as its desks; a meeting room once there are two team rooms; a lounge group of GROUP seats for every
 *  GROUP people, groups next to each other in a row one room; the kitchen once there are KITCHEN_FROM people. */
function roomsOf(people: number): Item[] {
  const seats = people + 1;
  const teams = Math.max(1, Math.ceil(seats / DESKS));
  const each = Math.ceil(seats / teams);
  const team = (t: number): Item => {
    const desks = Math.min(each, seats - t * each);
    return { kind: 'team', w: 2 * SIDE + Math.ceil(desks / 2) * PITCH, desks };
  };
  const one = (kind: keyof typeof WIDTH): Item => ({ kind, w: WIDTH[kind] });
  return [
    ...Array.from({ length: teams }, (_, t) => team(t)),
    ...(hasMeeting(people) ? [one('meeting')] : []),
    ...Array.from({ length: loungesOf(people) }, () => one('lounge')),
    ...(people >= KITCHEN_FROM ? [one('kitchen')] : []),
  ];
}

const loungesOf = (people: number) => Math.max(1, Math.ceil(people / GROUP));

const span = (items: Item[]) => items.reduce((a, k) => a + k.w, 0);

/** The rooms in `rows` rows of about the same length, filled in order. */
function rowsOf(people: number, rows: number): Item[][] {
  const rooms = roomsOf(people);
  rows = Math.min(rows, rooms.length);
  const long = (span(rooms) + HALL) / rows;
  const out: Item[][] = [[]];
  for (const room of rooms) {
    const row = out[out.length - 1];
    if (row.length && span(row) + room.w / 2 > long && out.length < rows) out.push([room]);
    else row.push(room);
  }
  // The hall in the front row; in every row between, a way through in its middle, so each corridor is reached from the door.
  out.forEach((row, r) => (r || out.length === 1) && row.splice(Math.floor(row.length / 2), 0, { kind: 'hall', w: HALL }));
  return out;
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
  const kinds = rowsOf(people.length, rows);
  rows = kinds.length;
  const w = Math.max(...kinds.map(span));
  const pitch = ROOM_D + CORRIDOR;
  // A corridor after every row but the last, which reaches the front wall; one row alone has the corridor before the front wall.
  const floor = rows === 1 ? pitch : (rows - 1) * pitch + ROOM_D;
  const d = floor + FRONT;
  const places: Place[] = [];
  const ctx: Context = { people, dark, places, decisions: house.turn };
  const { blocks, put } = pen(ctx, { record: true });
  let door = 0;
  const teams: { x: number; z: number; desks: number }[] = [];
  let lounges = 0;

  kinds.forEach((row, r) => {
    const z = r * pitch;
    const last = rows > 1 && r === rows - 1;
    const onto = last ? z : z + ROOM_D; // the wall onto the corridor
    let x = 0;
    boxesOf(row, w).forEach((box, i) => {
      let doorway: number | undefined;
      if (i) wall({ put, along: 'z', at: x, a: last ? z - T / 2 : z, b: last ? floor + FRONT - T : z + ROOM_D });
      if (box.kind === 'hall') {
        if (r === rows - 1) {
          door = onSquare(x + box.w / 2) - DOOR_W / 2;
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
      if (box.kind === 'team') teams.push({ x, z, desks: box.desks ?? 0 });
      for (let g = 0; g < box.n; g++) {
        const at = box.kind === 'lounge' ? x + g * WIDTH.lounge : x;
        const k = box.kind === 'lounge' ? lounges++ : teams.length - 1;
        const room = {
          kind: box.kind,
          x: at,
          z,
          w: box.kind === 'lounge' ? WIDTH.lounge : box.w,
          front: last,
          doorway,
        };
        furnish({ put, places, people, at: room, colours: layout.colours, k });
      }
      x += box.w;
    });
  });
  // Each person's desk in turn, the team rooms filled one after another.
  const spot = (i: number) => {
    let t = 0;
    for (; t < teams.length - 1 && i >= teams[t].desks; t++) i -= teams[t].desks;
    // Desks in pairs face to face: one across the pair facing the camera, the next facing the back wall. So the hire desk, after the last,
    // faces the back wall before someone's, or stands alone facing the camera; its sign never stands over a sitter.
    const x = teams[t].x + SIDE + Math.floor(i / 2) * PITCH;
    return i % 2 ? { x, z: teams[t].z + POD } : { x, z: teams[t].z + POD - SQUARE, down: true };
  };
  desks({ put, people, spot });
  founderDesk({ put, at: { door, floor } });
  const box = shell(w, d, door);
  const made = makingOf(put, box);
  return { w, d, wallH: WALL_H, people, blocks: [...box, ...blocks], places, entry: [door + DOOR_W / 2, d - SQUARE / 2], made };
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
  at: { kind: Kind; x: number; z: number; w: number; front: boolean; doorway?: number };
  colours: Colours;
  k: number;
}) {
  const { kind, x, z, w, front, doorway } = at;
  const cols = Math.round(w / SQUARE);
  const back = ROOM_D / SQUARE - 1;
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
    F.carpet({ put, x0: x + 0.2, z0: z + 0.45, x1: x + w - 0.2, z1: z + ROOM_D - 0.15, colour: colours.rugs[k % colours.rugs.length] });
    place({ name: 'bookcaseOpenLow', col: 0, row: 0, size: [2, 1], tall: 0.55, draw: bookcase });
    place({ name: 'pottedPlant', col: -1, row: 0, size: [1, 1], tall: 0.9 });
    if (front) {
      place({ name: 'trashcan', col: 0, row: back, size: [1, 1], tall: 0.3 });
      place({ name: 'plantSmall2', col: -1, row: back, size: [1, 1], tall: 0.55 });
    }
  } else if (kind === 'meeting') {
    F.carpet({ put, x0: x + 0.3, z0: z + 0.45, x1: x + w - 0.3, z1: z + ROOM_D - 0.2, colour: colours.meeting });
    G.table({ put, x: x + (w - sq(5)) / 2, z: z + sq(5), len: sq(5), deep: 0.6, per: 3 });
    // The screen on the back wall, centred over the table (on half squares then, in an odd width), or beside the doorway when that is there.
    const tv = doorway === undefined ? cols / 2 - 1 : Math.floor((doorway - DOORWAY / 2 - x) / SQUARE + 1e-6) - 2;
    place({ name: 'sideTable', col: tv, row: 0, size: [2, 1], tall: 0.4 });
    place({ name: 'televisionModern', col: tv, row: 0, size: [2, 1], tall: 0.5, y: 0.4 });
    place({ name: 'pottedPlant', col: 0, row: 0, size: [1, 1], tall: 0.9 });
    place({ name: 'pottedPlant', col: -1, row: 0, size: [1, 1], tall: 0.9 });
  } else if (kind === 'kitchen') {
    F.carpet({ put, x0: x, z0: z, x1: x + w, z1: z + ROOM_D, colour: TILE });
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
    loungeGroup({ put, places, people, x, z, colours, k });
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
  colours,
  k,
}: {
  put: Put;
  places: Place[];
  people: Person[];
  x: number;
  z: number;
  colours: Colours;
  k: number;
}) {
  const groups = loungesOf(people.length);
  F.carpet({ put, x0: x + 0.2, z0: z + 0.4, x1: x + WIDTH.lounge - 0.2, z1: z + ROOM_D - 0.15, colour: colours.lounge });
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
