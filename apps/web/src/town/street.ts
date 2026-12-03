// The city in metres, built from boxes and cylinders as the office is (scene3d.ts draws it): city.ts's layout, a tile to U metres, with
// each workspace a building as wide as its team, a window per seat lit while that agent works and red while it is stopped on a fault, the
// town's own places (landmarks.ts), the building site where a new team is added (site.ts), and the street things between them.
import { BOARD, CITY_PITCH, HALL, HELP, HQ, MAIL, POWER, QUEUE, ROAD, SITE, type City, type Lot } from '#src/town/city.ts';
import { helpPost, mailbox, noticeBoard, powerStation, queueRope, townHall } from '#src/town/landmarks.ts';
import { SCREEN_DARK, STOPPED_GLOW } from '#src/town/palette.ts';
import { DOOR, pen, type Kind, type Put, type Room } from '#src/town/room.ts';
import { buildSite } from '#src/town/site.ts';

type RGB = [number, number, number];

export const U = 0.75; // metres a tile
/** A person's height in the city's pixels: smaller than in an office, so more of the town is in view. */
export const CITY_PERSON_PX = 28;
const FH = 1.1; // a storey
const DEPTH = 2.4; // a building, front to back
const CURB = 0.1;

const STONE: RGB = [226, 218, 200];
const FRAME: RGB = [240, 238, 232];
const DARK: RGB = [58, 62, 72];
const METAL: RGB = [76, 82, 94];
/** A glass door's own frame, light against the dark of its doorway as it swings. */
const RAIL: RGB = [172, 178, 188];
/** The HQ's screen's tag: what waits for the founder is written over it. */
export const HQ_SCREEN = 'waits:hq';
/** Brick and roof colours by a building's look; even looks are brick, odd ones painted render. */
const LOOKS: { wall: RGB; roof: RGB; brick: boolean }[] = [
  { wall: [176, 86, 70], roof: [104, 64, 58], brick: true },
  { wall: [210, 200, 178], roof: [120, 116, 112], brick: false },
  { wall: [150, 96, 78], roof: [86, 74, 70], brick: true },
  { wall: [186, 204, 196], roof: [110, 120, 124], brick: false },
];

/** What the city shows that changes as the founder works: the week's use left, in percent (null while not known), and whether any agent
 *  wrote to the founder unread. */
export type Live = { left: number | null; mail: boolean };

/** A building on a lot, its front at z = `front`, named `name` on the sign over its door; `lit[k]` lights window k. */
function building({ put, lot, front, live }: { put: Put; lot: Lot; front: number; live: Live }) {
  const hq = lot.key === HQ;
  const place = lot.key === HALL || lot.key === POWER;
  const look = LOOKS[lot.look % LOOKS.length];
  const [x0, x1] = [lot.x * U + 0.06, (lot.x + lot.w) * U - 0.06];
  const z0 = front - DEPTH;
  const floors = hq ? 4 : lot.h - 2;
  const top = floors * FH;
  const part = `b:${lot.key}`;
  const tag = `house:${lot.key}`;
  const wall = hq
    ? ([196, 220, 236] as RGB)
    : lot.key === HALL
      ? ([238, 234, 224] as RGB)
      : lot.key === POWER
        ? ([160, 166, 176] as RGB)
        : lot.empty
          ? ([168, 168, 168] as RGB)
          : look.wall;
  put({
    from: [x0, 0, z0],
    to: [x1, top, front],
    kind: 'wall',
    solid: true,
    part,
    tag,
    colour: wall,
    top: look.roof,
    pattern: hq ? 7 : !place && look.brick ? 4 : 0,
  });
  // The parapet round the roof, and a cornice over the front.
  const p = 0.12;
  put({ from: [x0, top, z0], to: [x1, top + 0.2, z0 + p], kind: 'side', part: `${part}:roof`, colour: STONE });
  put({ from: [x0, top, front - p], to: [x1, top + 0.2, front], kind: 'side', part: `${part}:roof`, colour: STONE });
  put({ from: [x0, top, z0], to: [x0 + p, top + 0.2, front], kind: 'side', part: `${part}:roof`, colour: STONE });
  put({ from: [x1 - p, top, z0], to: [x1, top + 0.2, front], kind: 'side', part: `${part}:roof`, colour: STONE });
  put({ from: [x0 - 0.04, top - 0.12, front], to: [x1 + 0.04, top, front + 0.08], kind: 'side', colour: STONE, tag: `eave:${lot.key}` });
  // On the roof: an air unit with its fan, and a vent.
  const ax = x0 + 0.35 + (lot.look % 3) * 0.3;
  put({ from: [ax, top, z0 + 0.5], to: [ax + 0.6, top + 0.42, z0 + 1.1], kind: 'side', colour: [196, 200, 206] });
  put({ from: [ax + 0.12, top + 0.42, z0 + 0.62], to: [ax + 0.48, top + 0.46, z0 + 0.98], kind: 'side', colour: DARK, round: 'y' });
  put({ from: [x1 - 0.6, top, z0 + 0.6], to: [x1 - 0.45, top + 0.5, z0 + 0.75], kind: 'side', colour: METAL, round: 'y' });

  const mid = (x0 + x1) / 2;
  const f = { key: lot.key, x0, x1, front, top, storey: FH };
  if (lot.key === HALL) return townHall(put, f);
  if (lot.key === POWER) return powerStation(put, f, live.left);
  if (hq) {
    // Glass doors, and the name over them.
    const tag = `${DOOR}:${lot.key}`;
    put({ from: [mid - 0.6, 0, front], to: [mid + 0.6, 0.95, front + 0.04], kind: 'frame', colour: METAL });
    put({
      from: [mid - 0.55, 0, front + 0.01],
      to: [mid - 0.02, 0.9, front + 0.05],
      kind: 'glass',
      colour: [150, 190, 220],
      pattern: 0,
      tag,
    });
    put({
      from: [mid + 0.02, 0, front + 0.01],
      to: [mid + 0.55, 0.9, front + 0.05],
      kind: 'glass',
      colour: [150, 190, 220],
      pattern: 0,
      tag,
    });
    // Each leaf's frame along its free edge and its foot, turning with it.
    const rail = { colour: RAIL, tag };
    put({ from: [mid - 0.055, 0.03, front + 0.01], to: [mid - 0.02, 0.9, front + 0.055], kind: 'frame', ...rail });
    put({ from: [mid + 0.02, 0.03, front + 0.01], to: [mid + 0.055, 0.9, front + 0.055], kind: 'frame', ...rail });
    put({ from: [mid - 0.55, 0, front + 0.01], to: [mid - 0.02, 0.03, front + 0.055], kind: 'frame', ...rail });
    put({ from: [mid + 0.02, 0, front + 0.01], to: [mid + 0.55, 0.03, front + 0.055], kind: 'frame', ...rail });
    put({ from: [mid - 0.7, 1.12, front], to: [mid + 0.7, 1.36, front + 0.06], kind: 'side', colour: DARK, tag: `sign:${lot.key}` });
    // The screen over them, across the storeys above, where what waits for the founder shows (WaitsBoard.tsx).
    put({ from: [x0 + 0.22, 1.52, front], to: [x1 - 0.22, top - 0.22, front + 0.06], kind: 'frame', colour: METAL });
    put({ from: [x0 + 0.27, 1.57, front], to: [x1 - 0.27, top - 0.27, front + 0.08], kind: 'side', colour: SCREEN_DARK, tag: HQ_SCREEN });
    return;
  }
  // Floor bands between the storeys.
  for (let f = 1; f < floors; f++)
    put({ from: [x0, f * FH - 0.04, front], to: [x1, f * FH + 0.04, front + 0.05], kind: 'side', colour: STONE });
  // A window per seat over the ground floor, the top storey first: frame, glass (lit while its agent works, a dim red while it is
  // stopped on a fault) and a sill.
  const across = lot.w - 2;
  for (let r = 0; r < floors - 1; r++)
    for (let c = 0; c < across; c++) {
      const k = r * across + c;
      const cx = (lot.x + 1.5 + c) * U;
      const y = (floors - 1 - r) * FH + 0.28;
      const lit = lot.seats[k] === 'working' || lot.seats[k] === 'waking';
      // The glass stands out from the wall inside a frame of four bars standing farther out, so no two faces meet.
      const part = `win:${lot.key}:${k}`;
      const stopped = lot.seats[k] === 'error';
      put({
        from: [cx - 0.17, y + 0.05, front],
        to: [cx + 0.17, y + 0.57, front + 0.025],
        kind: lit || stopped ? 'lit' : 'win',
        ...(stopped ? { colour: STOPPED_GLOW } : {}),
      });
      put({ from: [cx - 0.22, y, front], to: [cx - 0.17, y + 0.62, front + 0.06], kind: 'frame', part, colour: FRAME });
      put({ from: [cx + 0.17, y, front], to: [cx + 0.22, y + 0.62, front + 0.06], kind: 'frame', part, colour: FRAME });
      put({ from: [cx - 0.17, y + 0.57, front], to: [cx + 0.17, y + 0.62, front + 0.06], kind: 'frame', part, colour: FRAME });
      put({ from: [cx - 0.17, y, front], to: [cx + 0.17, y + 0.05, front + 0.06], kind: 'frame', part, colour: FRAME });
      put({ from: [cx - 0.012, y + 0.05, front], to: [cx + 0.012, y + 0.57, front + 0.04], kind: 'frame', colour: FRAME });
      put({ from: [cx - 0.26, y - 0.06, front], to: [cx + 0.26, y, front + 0.1], kind: 'side', colour: STONE });
    }
  // The ground floor: a shop window each side of a glass door, the sign on the wall over them. Nothing stands out from the front, so
  // seen from high nothing hides the door or the sign.
  put({ from: [x0 + 0.15, 0.08, front], to: [x1 - 0.15, 0.76, front + 0.03], kind: 'frame', colour: DARK });
  put({ from: [x0 + 0.2, 0.13, front + 0.01], to: [mid - 0.3, 0.71, front + 0.035], kind: 'win', colour: [120, 150, 176] });
  put({ from: [mid + 0.3, 0.13, front + 0.01], to: [x1 - 0.2, 0.71, front + 0.035], kind: 'win', colour: [120, 150, 176] });
  const door = `${DOOR}:${lot.key}`;
  put({ from: [mid - 0.25, 0, front + 0.01], to: [mid + 0.25, 0.76, front + 0.04], kind: 'door', colour: [150, 100, 64], tag: door });
  put({ from: [mid - 0.18, 0.36, front + 0.04], to: [mid + 0.18, 0.68, front + 0.05], kind: 'win', colour: [120, 150, 176], tag: door });
  put({ from: [mid - 0.7, 0.8, front], to: [mid + 0.7, 1.02, front + 0.06], kind: 'side', colour: DARK, tag: `sign:${lot.key}` });
}

/** A street lamp at (x, z), its arm reaching toward +z. */
function lamp(put: Put, x: number, z: number) {
  const part = `lamp:${x},${z}`;
  put({ from: [x - 0.09, 0, z - 0.09], to: [x + 0.09, 0.14, z + 0.09], kind: 'side', part, colour: DARK, round: 'y', solid: true });
  put({ from: [x - 0.04, 0, z - 0.04], to: [x + 0.04, 2.2, z + 0.04], kind: 'side', part, colour: DARK, round: 'y' });
  put({ from: [x - 0.03, 2.14, z - 0.03], to: [x + 0.03, 2.2, z + 0.4], kind: 'side', part, colour: DARK });
  put({ from: [x - 0.15, 2.04, z + 0.22], to: [x + 0.15, 2.18, z + 0.52], kind: 'side', part, colour: DARK });
  put({ from: [x - 0.12, 1.96, z + 0.25], to: [x + 0.12, 2.04, z + 0.49], kind: 'lit', colour: [255, 232, 160] });
}

/** A tree in a square of soil at (x, z): a trunk under three tiers of leaves. */
function tree(put: Put, x: number, z: number) {
  put({ from: [x - 0.2, CURB, z - 0.2], to: [x + 0.2, CURB + 0.01, z + 0.2], kind: 'side', colour: [96, 74, 56] });
  put({ from: [x - 0.06, CURB, z - 0.06], to: [x + 0.06, 1.0, z + 0.06], kind: 'trunk', round: 'y', solid: true });
  const part = `tree:${x},${z}`;
  put({ from: [x - 0.46, 0.85, z - 0.46], to: [x + 0.46, 1.3, z + 0.46], kind: 'leaf', part, colour: [70, 132, 64], round: 'y' });
  put({ from: [x - 0.38, 1.3, z - 0.38], to: [x + 0.38, 1.7, z + 0.38], kind: 'leaf', part, colour: [84, 150, 70], round: 'y' });
  put({ from: [x - 0.22, 1.7, z - 0.22], to: [x + 0.22, 1.95, z + 0.22], kind: 'leaf', part, colour: [104, 168, 82], round: 'y' });
}

/** A bench along x at (x, z), facing +z: legs, three seat slats, a back of two slats and arms. */
function bench(put: Put, x: number, z: number) {
  const part = `bench:${x},${z}`;
  const wood: RGB = [176, 120, 74];
  for (const dx of [-0.55, 0.49]) {
    put({ from: [x + dx, CURB, z - 0.18], to: [x + dx + 0.06, CURB + 0.26, z + 0.18], kind: 'side', part, colour: DARK });
    put({ from: [x + dx, CURB + 0.26, z - 0.2], to: [x + dx + 0.06, CURB + 0.6, z - 0.14], kind: 'side', part, colour: DARK });
    put({ from: [x + dx, CURB + 0.38, z - 0.16], to: [x + dx + 0.06, CURB + 0.42, z + 0.16], kind: 'side', part, colour: DARK });
  }
  for (let i = 0; i < 3; i++)
    put({
      from: [x - 0.6, CURB + 0.26, z - 0.15 + i * 0.11],
      to: [x + 0.6, CURB + 0.3, z - 0.07 + i * 0.11],
      kind: 'side',
      part,
      colour: wood,
      solid: true,
    });
  for (const y of [0.38, 0.5])
    put({ from: [x - 0.6, CURB + y, z - 0.2], to: [x + 0.6, CURB + y + 0.07, z - 0.16], kind: 'side', part, colour: wood });
}

/** A litter bin at (x, z): a green drum with a lid and a band. */
function bin(put: Put, x: number, z: number) {
  const part = `bin:${x},${z}`;
  put({
    from: [x - 0.14, CURB, z - 0.14],
    to: [x + 0.14, CURB + 0.46, z + 0.14],
    kind: 'side',
    part,
    colour: [52, 104, 80],
    round: 'y',
    solid: true,
  });
  put({
    from: [x - 0.16, CURB + 0.46, z - 0.16],
    to: [x + 0.16, CURB + 0.5, z + 0.16],
    kind: 'side',
    part,
    colour: [40, 80, 62],
    round: 'y',
  });
  put({
    from: [x - 0.15, CURB + 0.3, z - 0.15],
    to: [x + 0.15, CURB + 0.33, z + 0.15],
    kind: 'side',
    part,
    colour: [40, 80, 62],
    round: 'y',
  });
}

/** Traffic lights at (x, z) facing +z: a pole, a dark head, red lit and the others dim. */
function lights(put: Put, x: number, z: number) {
  const part = `lights:${x},${z}`;
  put({ from: [x - 0.045, 0, z - 0.045], to: [x + 0.045, 2.0, z + 0.045], kind: 'side', part, colour: DARK, round: 'y', solid: true });
  put({ from: [x - 0.1, 1.45, z - 0.04], to: [x + 0.1, 2.0, z + 0.1], kind: 'side', part, colour: [40, 42, 48] });
  [
    ['lit', [240, 72, 60]],
    ['side', [110, 96, 50]],
    ['side', [50, 100, 64]],
  ].forEach(([kind, colour], i) =>
    put({
      from: [x - 0.055, 1.86 - i * 0.16, z + 0.1],
      to: [x + 0.055, 1.97 - i * 0.16, z + 0.13],
      kind: kind as Kind,
      colour: colour as RGB,
      round: 'z',
    }),
  );
}

/** A small car along x at (x, z): body, cabin with glass all round, four wheels, head and tail lights. */
function car({ put, x, z, colour, facing }: { put: Put; x: number; z: number; colour: RGB; facing: 1 | -1 }) {
  const part = `car:${x},${z}`;
  const [l, w] = [1.5, 0.74];
  put({ from: [x - l / 2, 0.14, z - w / 2], to: [x + l / 2, 0.46, z + w / 2], kind: 'side', part, colour, solid: true });
  const cab = x - facing * 0.12;
  put({ from: [cab - 0.42, 0.46, z - w / 2 + 0.05], to: [cab + 0.42, 0.74, z + w / 2 - 0.05], kind: 'side', part, colour });
  put({ from: [cab - 0.36, 0.5, z + w / 2 - 0.05], to: [cab - 0.02, 0.7, z + w / 2 - 0.03], kind: 'win', colour: [92, 120, 150] });
  put({ from: [cab + 0.02, 0.5, z + w / 2 - 0.05], to: [cab + 0.36, 0.7, z + w / 2 - 0.03], kind: 'win', colour: [92, 120, 150] });
  put({ from: [cab - 0.36, 0.5, z - w / 2 + 0.03], to: [cab + 0.36, 0.7, z - w / 2 + 0.05], kind: 'win', colour: [92, 120, 150] });
  // Bumpers front and back.
  put({
    from: [x - l / 2 - 0.03, 0.14, z - w / 2 + 0.04],
    to: [x + l / 2 + 0.03, 0.22, z + w / 2 - 0.04],
    kind: 'side',
    colour: [60, 62, 70],
  });
  put({
    from: [cab + facing * 0.42 - 0.02, 0.5, z - w / 2 + 0.08],
    to: [cab + facing * 0.42 + 0.02, 0.7, z + w / 2 - 0.08],
    kind: 'win',
    colour: [92, 120, 150],
  });
  for (const dx of [-0.48, 0.48])
    for (const dz of [-w / 2, w / 2 - 0.1])
      put({ from: [x + dx - 0.15, 0, z + dz], to: [x + dx + 0.15, 0.3, z + dz + 0.1], kind: 'side', colour: [30, 30, 34], round: 'z' });
  const head = x + (facing * l) / 2;
  put({ from: [head - 0.03, 0.3, z - w / 2 + 0.06], to: [head + 0.03, 0.38, z - w / 2 + 0.18], kind: 'lit', colour: [255, 246, 210] });
  put({ from: [head - 0.03, 0.3, z + w / 2 - 0.18], to: [head + 0.03, 0.38, z + w / 2 - 0.06], kind: 'lit', colour: [255, 246, 210] });
  const tail = x - (facing * l) / 2;
  put({ from: [tail - 0.03, 0.3, z - w / 2 + 0.06], to: [tail + 0.03, 0.38, z - w / 2 + 0.16], kind: 'side', colour: [200, 60, 56] });
  put({ from: [tail - 0.03, 0.3, z + w / 2 - 0.16], to: [tail + 0.03, 0.38, z + w / 2 - 0.06], kind: 'side', colour: [200, 60, 56] });
}

/** Zebra stripes across a road from (x0, z) to (x1, z), each running along z for `long`. */
function zebra({ put, x0, x1, z, long }: { put: Put; x0: number; x1: number; z: number; long: number }) {
  for (let x = x0; x + 0.25 <= x1; x += 0.45) put({ from: [x, 0, z], to: [x + 0.25, 0.004, z + long], kind: 'lane' });
}

/** Where a building is entered: the spot on the pavement at its door, the one in its doorway, the one past the doorstep that one coming
 *  out walks to, and its front's span. */
export type Door = {
  key: string;
  at: [number, number];
  in: [number, number];
  out: [number, number];
  x0: number;
  x1: number;
  front: number;
  /** The row of buildings its sign stands in, when not the one its front is: a thing on a building's pavement is named in that
   *  building's row, so their names make room for each other. */
  row?: number;
};
/** `stops`: where the founder stands before what has no doorway to go through (the building site's board, the HQ's mailbox, queue,
 *  notice board and help post), as before a door. */
export type CityRoom = Room & { doors: Door[]; stops: Door[] };

/** Where those waiting for the founder stand in line at the HQ's door: how far right of its middle the first stands, how far apart, and
 *  how many at most. */
export const QUEUE_FROM = 0.8;
export const QUEUE_STEP = 0.32;
export const QUEUE_MOST = 4;
/** Where the `k`th in the queue stands before the HQ whose door spot is `door`. */
export const inQueue = (door: Door, k: number): [number, number] => [door.at[0] + QUEUE_FROM + k * QUEUE_STEP, door.front + 0.4];

/** The spot before a thing standing at x whose front is at z: where the founder stands to use it. */
const stopAt = ({ key, x, z, half, row }: { key: string; x: number; z: number; half: number; row?: number }): Door => {
  const at: [number, number] = [x, z + 0.45];
  return { key, at, in: at, out: at, x0: x - half, x1: x + half, front: z, row };
};

/** On the HQ's pavement, its front at z = `front`, from x0 to x1: the help post and the mailbox left of its door, the queue's rope right
 *  of it; and the notice board on the town hall's, past the HQ's right end. */
function hqPavement({ put, span: [x0, x1], front, live }: { put: Put; span: [number, number]; front: number; live: Live }): Door[] {
  const mid = (x0 + x1) / 2;
  const z = front + 0.85;
  // The board stands before the town hall's right end, clear of its door.
  const [help, mail, board] = [mid - 1.7, mid - 0.95, x1 + 3.05];
  helpPost({ put, key: HELP, at: [help, z], y: CURB });
  mailbox({ put, key: MAIL, at: [mail, z], y: CURB, flag: live.mail });
  noticeBoard({ put, key: BOARD, at: [board, z], y: CURB });
  const rope: [number, number] = [mid + QUEUE_FROM - 0.15, mid + QUEUE_FROM + (QUEUE_MOST - 1) * QUEUE_STEP + 0.15];
  queueRope({ put, key: QUEUE, span: rope, z: front + 0.75, y: CURB });
  return [
    stopAt({ key: HELP, x: help, z: z + 0.09, half: 0.3, row: front }),
    stopAt({ key: MAIL, x: mail, z: z + 0.13, half: 0.2, row: front }),
    // The queue's sign stands high over it, clear of the HQ's: named in a row of its own.
    stopAt({ key: QUEUE, x: (rope[0] + rope[1]) / 2, z: front + 0.77, half: (rope[1] - rope[0]) / 2 }),
    stopAt({ key: BOARD, x: board, z: z + 0.06, half: 0.6, row: front }),
  ];
}

const CAR_COLOURS: RGB[] = [
  [70, 120, 200],
  [220, 96, 72],
  [240, 196, 80],
  [96, 170, 120],
  [230, 230, 226],
];

/** The whole city: asphalt under everything, each block's pavement, buildings, parks and street things, lane marks and a crossing at every
 *  corner, lights where streets meet, and `cars` cars on the roads. */
export function cityRoom(city: City, cars: number, live: Live = { left: null, mail: false }): CityRoom {
  const { blocks, put } = pen();
  const [W, D] = [city.w * U, city.h * U];
  const road = ROAD * U;
  put({ from: [0, -0.02, 0], to: [W, 0, D], kind: 'road', pattern: 6 });
  const onRoad = (z: number) => city.roads.some((r) => z > r * U - 0.1 && z < (r + ROAD) * U + 0.1);
  const onAvenue = (x: number) => city.avenues.some((a) => x > a * U - 0.1 && x < (a + ROAD) * U + 0.1);
  for (const r of city.roads) {
    const z = (r + ROAD / 2) * U;
    for (let x = 0.3; x < W - 0.6; x += 1.2)
      if (!onAvenue(x) && !onAvenue(x + 0.6)) put({ from: [x, 0, z - 0.04], to: [x + 0.6, 0.004, z + 0.04], kind: 'lane' });
    // A crossing just past each avenue, where people step off the corner.
    for (const a of city.avenues)
      if ((a + ROAD) * U + 2.2 <= W) zebra({ put, x0: (a + ROAD) * U + 0.2, x1: (a + ROAD) * U + 2.2, z: r * U + 0.2, long: road - 0.4 });
  }
  for (const a of city.avenues) {
    const x = (a + ROAD / 2) * U;
    for (let z = 0.3; z < D - 0.6; z += 1.2)
      if (!onRoad(z) && !onRoad(z + 0.6)) put({ from: [x - 0.04, 0, z], to: [x + 0.04, 0.004, z + 0.6], kind: 'lane' });
  }
  const doors: Door[] = [];
  const stops: Door[] = [];
  for (const b of city.blocks) {
    const [bx0, bz0, bx1, bz1] = [b.x * U, b.y * U, (b.x + b.w) * U, (b.y + b.h) * U];
    put({ from: [bx0, 0, bz0], to: [bx1, CURB, bz1], kind: 'walk', pattern: 5 });
    put({ from: [bx0 - 0.08, 0, bz1 - 0.08], to: [bx1 + 0.08, CURB, bz1 + 0.04], kind: 'walk', colour: [176, 178, 184] });
    const inside = (x: number, y: number) => x >= b.x && x < b.x + b.w && y >= b.y && y < b.y + b.h;
    const lots = city.lots.filter((l) => inside(l.x, l.y));
    const front = (b.y + b.h - 2) * U;
    for (const l of lots) {
      building({ put, lot: l, front, live });
      const mid = (l.x + l.w / 2) * U;
      doors.push({
        key: l.key,
        at: [mid, front + 0.5],
        in: [mid, front + 0.05],
        out: [mid, front + 1],
        x0: mid - 0.4,
        x1: mid + 0.4,
        front,
      });
    }
    if (inside(city.site.x, city.site.y)) {
      const [sx0, sx1] = [city.site.x * U + 0.15, (city.site.x + city.site.w) * U - 0.15];
      buildSite({ put, across: [sx0, sx1], depth: [front - DEPTH, front], curb: CURB });
      const mid = (sx0 + sx1) / 2;
      const at: [number, number] = [mid, front + 0.5];
      stops.push({ key: SITE, at, in: at, out: at, x0: mid - 0.4, x1: mid + 0.4, front });
    }
    // A park where the buildings leave room: grass, rows of trees, a bench facing the street.
    for (const p of city.parks.filter((p) => inside(p.x, p.y))) {
      const [px0, px1] = [p.x * U, (p.x + p.w) * U];
      put({ from: [px0, CURB, front - DEPTH - 0.6], to: [px1, CURB + 0.02, front], kind: 'grass' });
      for (let x = px0 + 0.7; x < px1 - 0.5; x += 1.4) {
        tree(put, x, front - 2.5);
        tree(put, x + 0.7, front - 1.0);
      }
      if (px1 - px0 > 2) bench(put, (px0 + px1) / 2, front + 0.5);
    }
    // Along the curb: lamps at the ends, bins between the buildings, lights at the corner; no tree, which seen from high would hide a
    // front. Before the HQ, its own things (hqPavement).
    const curbZ = bz1 - 0.35;
    lamp(put, bx0 + 0.9, curbZ);
    lamp(put, bx1 - 0.35, curbZ);
    lights(put, bx0 + 0.25, bz1 - 0.2);
    lots.forEach((l, i) => {
      if (l.key === HQ) stops.push(...hqPavement({ put, span: [l.x * U, (l.x + l.w) * U], front, live }));
      else if (l.key !== HALL && i % 2 === 0) bin(put, (l.x + l.w) * U - 0.5, curbZ);
    });
  }
  // Cars, a road each in turn, spread along it, the near lane driving right and the far one left.
  for (let i = 0; i < cars; i++) {
    const r = city.roads[i % city.roads.length];
    const near = i % 2 === 0;
    const x = ((i * 7.3 + 3) % (W - 4)) + 2;
    // Clear of the avenues and the crossing just past each.
    if (!onAvenue(x - 0.9) && !onAvenue(x + 0.9) && !onAvenue(x - 3.2))
      car({ put, x, z: (r + (near ? 0.72 : 0.3) * ROAD) * U, colour: CAR_COLOURS[i % CAR_COLOURS.length], facing: near ? 1 : -1 });
  }
  const tallest = Math.max(1, ...city.lots.map((l) => (l.key === HQ ? 4 : l.h - 2) * FH + 0.2));
  const hq = doors.find((d) => d.key === HQ);
  return {
    // As low as the offices are seen, so the buildings' fronts, windows and signs show.
    distance: 90,
    personPx: CITY_PERSON_PX,
    pitch: CITY_PITCH,
    w: W,
    d: D,
    wallH: tallest,
    people: [],
    blocks,
    places: [],
    entry: hq?.at ?? [W / 2, D / 2],
    doors,
    stops,
  };
}
