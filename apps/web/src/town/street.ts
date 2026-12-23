// The city in metres, built from boxes and cylinders as the office is (scene3d.ts draws it): city.ts's layout, a tile to U metres, with
// each workspace a building as wide as its team, a window per seat lit while that agent works and red while it is stopped on a fault, the
// town's own places (landmarks.ts), the building site where a new team is added (site.ts), and the street things between them.
import { BOARD, CITY_PITCH, footprint, HELP, HQ, MAIL, SETTINGS, SITE, type Area, type City, type Lot, type Turn } from '#src/town/city.ts';
import { helpPost, mailbox, noticeBoard, settingsPost } from '#src/town/landmarks.ts';
import { SCREEN_DARK, STOPPED_GLOW } from '#src/town/palette.ts';
import { DOOR, pen, SQUARE, type Kind, type Put, type Room } from '#src/town/room.ts';
import { buildSite } from '#src/town/site.ts';
import { hollowed } from '#src/town/doorway.ts';
import { awning, cottage, flowerBox, roofGarden, shapeOf } from '#src/town/houses.ts';
import { STREET_LIGHT } from '#src/town/nightLight.ts';
import { planDeco, planGround } from '#src/town/roadsArt.ts';

type RGB = [number, number, number];

export const U = 0.75; // metres a tile
/** A person's height in the city's pixels: smaller than in an office, so more of the town is in view. */
export const CITY_PERSON_PX = 28;
const FH = 1.1; // a storey
export const DEPTH = 2.4; // a building, front to back
const CURB = 0.1;

const WARM_BRICK: RGB = [176, 86, 70];
const STONE: RGB = [226, 218, 200];
const FRAME: RGB = [240, 238, 232];
const DARK: RGB = [58, 62, 72];
const METAL: RGB = [76, 82, 94];
/** A glass door's own frame, light against the dark of its doorway as it opens. */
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

/** What the city shows that changes as the founder works: whether any agent wrote to the founder unread. */
export type Live = { mail: boolean };

/** A building on a lot, its front at z = `front`, named `name` on the sign over its door; `lit[k]` lights window k. */
function building({ put, lot, front }: { put: Put; lot: Lot; front: number }) {
  const hq = lot.key === HQ;
  const shape = hq ? 'building' : shapeOf(lot.seats.length);
  if (shape === 'cottage') return cottage({ put, lot, front });
  const look = LOOKS[lot.look % LOOKS.length];
  const [x0, x1] = [lot.x * U + 0.06, (lot.x + lot.w) * U - 0.06];
  const z0 = front - DEPTH;
  const floors = hq ? 4 : lot.h - 2;
  const top = floors * FH;
  const part = `b:${lot.key}`;
  const tag = `house:${lot.key}`;
  const wall = hq ? ([196, 220, 236] as RGB) : lot.empty ? ([168, 168, 168] as RGB) : WARM_BRICK;
  put({
    from: [x0, 0, z0],
    to: [x1, top, front],
    kind: 'wall',
    solid: true,
    part,
    tag,
    colour: wall,
    top: look.roof,
    pattern: hq ? 7 : 4,
  });
  // The parapet round the roof, and a cornice over the front.
  const p = 0.12;
  put({ from: [x0, top, z0], to: [x1, top + 0.2, z0 + p], kind: 'side', part: `${part}:roof`, colour: STONE });
  put({ from: [x0, top, front - p], to: [x1, top + 0.2, front], kind: 'side', part: `${part}:roof`, colour: STONE });
  put({ from: [x0, top, z0], to: [x0 + p, top + 0.2, front], kind: 'side', part: `${part}:roof`, colour: STONE });
  put({ from: [x1 - p, top, z0], to: [x1, top + 0.2, front], kind: 'side', part: `${part}:roof`, colour: STONE });
  put({ from: [x0 - 0.04, top - 0.12, front], to: [x1 + 0.04, top, front + 0.08], kind: 'side', colour: STONE, tag: `eave:${lot.key}` });
  // On the roof: a garden, or on the HQ an air unit with its fan, and a vent.
  if (!hq) roofGarden(put, { x0: x0 + p, x1: x1 - p, z0: z0 + p, z1: front - p, top });
  const ax = x0 + 0.35 + (lot.look % 3) * 0.3;
  if (hq) {
    put({ from: [ax, top, z0 + 0.5], to: [ax + 0.6, top + 0.42, z0 + 1.1], kind: 'side', colour: [196, 200, 206] });
    put({ from: [ax + 0.12, top + 0.42, z0 + 0.62], to: [ax + 0.48, top + 0.46, z0 + 0.98], kind: 'side', colour: DARK, round: 'y' });
    put({ from: [x1 - 0.6, top, z0 + 0.6], to: [x1 - 0.45, top + 0.5, z0 + 0.75], kind: 'side', colour: METAL, round: 'y' });
  }

  const mid = (x0 + x1) / 2;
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
      flowerBox(put, { cx, y: y - 0.06, front, part: `box:${lot.key}:${k}` });
    }
  // The ground floor: a shop window each side of a glass door, the sign on the wall over them. Nothing stands out from the front, so
  // seen from high nothing hides the door or the sign.
  put({ from: [x0 + 0.15, 0.08, front], to: [x1 - 0.15, 0.76, front + 0.03], kind: 'frame', colour: DARK });
  put({ from: [x0 + 0.2, 0.13, front + 0.01], to: [mid - 0.3, 0.71, front + 0.035], kind: 'win', colour: [120, 150, 176] });
  put({ from: [mid + 0.3, 0.13, front + 0.01], to: [x1 - 0.2, 0.71, front + 0.035], kind: 'win', colour: [120, 150, 176] });
  const door = `${DOOR}:${lot.key}`;
  put({ from: [mid - 0.25, 0, front + 0.01], to: [mid + 0.25, 0.76, front + 0.04], kind: 'door', colour: [150, 100, 64], tag: door });
  put({ from: [mid - 0.18, 0.36, front + 0.04], to: [mid + 0.18, 0.68, front + 0.05], kind: 'win', colour: [120, 150, 176], tag: door });
  awning(put, { x0: x0 + 0.15, x1: x1 - 0.15, front });
  put({ from: [mid - 0.7, 0.86, front], to: [mid + 0.7, 1.04, front + 0.06], kind: 'side', colour: DARK, tag: `sign:${lot.key}` });
}

/** A street lamp at (x, z), its arm reaching toward +z. */
export function lamp(put: Put, x: number, z: number) {
  const part = `lamp:${x},${z}`;
  put({ from: [x - 0.09, 0, z - 0.09], to: [x + 0.09, 0.14, z + 0.09], kind: 'side', part, colour: DARK, round: 'y', solid: true });
  put({ from: [x - 0.04, 0, z - 0.04], to: [x + 0.04, 2.2, z + 0.04], kind: 'side', part, colour: DARK, round: 'y' });
  put({ from: [x - 0.03, 2.14, z - 0.03], to: [x + 0.03, 2.2, z + 0.4], kind: 'side', part, colour: DARK });
  put({ from: [x - 0.15, 2.04, z + 0.22], to: [x + 0.15, 2.18, z + 0.52], kind: 'side', part, colour: DARK });
  put({
    from: [x - 0.12, 1.96, z + 0.25],
    to: [x + 0.12, 2.04, z + 0.49],
    kind: 'lit',
    colour: [255, 232, 160],
    light: { ...STREET_LIGHT, off: [-0.1, 0] },
  });
}

/** A bench along x at (x, z), facing +z: legs, three seat slats, a back of two slats and arms. */
export function bench(put: Put, x: number, z: number) {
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

/** Where a building is entered: the spot on the pavement at its door, the one in its doorway, the one past the doorstep that one coming
 *  out walks to, and its front's span. */
export type Door = {
  key: string;
  at: [number, number];
  /** On its doorstep; `inside`, in its doorway, behind the open door, where the founder goes in and comes out; `out`, one square out. */
  in: [number, number];
  inside: [number, number];
  out: [number, number];
  x0: number;
  x1: number;
  front: number;
  /** Which way its front faces, in quarter turns from the camera's (city.ts). */
  turn?: Turn;
  /** The row of buildings its sign stands in, when not the one its front is: a thing on a building's pavement is named in that
   *  building's row, so their names make room for each other. */
  row?: number;
};
/** `stops`: where the founder stands before what has no doorway to go through (the building site's board, the HQ's mailbox, notice
 *  board, help post and Settings post), as before a door. */
export type CityRoom = Room & { doors: Door[]; stops: Door[] };

/** How far into its doorway (doorway.ts) the founder stands, in metres, between going in and coming out. */
const INSIDE = 0.3;

/** The spot before a thing standing at x whose front is at z: where the founder stands to use it. */
const stopAt = ({ key, x, z, half, row }: { key: string; x: number; z: number; half: number; row?: number }): Door => {
  const at: [number, number] = [x, z + 0.45];
  return { key, at, in: at, inside: at, out: at, x0: x - half, x1: x + half, front: z, row };
};

/** On the HQ's pavement, its front at z = `front`, from x0 to x1: the help post left of its door and the mailbox right of it, so their
 *  signs and the mailbox's count stand clear of each other; and the Settings post and the notice board before its square, past the
 *  HQ's right end. */
function hqPavement({ put, span: [x0, x1], front, live }: { put: Put; span: [number, number]; front: number; live: Live }): Door[] {
  const mid = (x0 + x1) / 2;
  const z = front + 0.85;
  const [help, mail, settings, board] = [mid - 1.2, mid + 1.1, x1 + 0.6, x1 + 3.5];
  helpPost({ put, key: HELP, at: [help, z], y: CURB });
  settingsPost({ put, key: SETTINGS, at: [settings, z], y: CURB });
  mailbox({ put, key: MAIL, at: [mail, z], y: CURB, flag: live.mail });
  noticeBoard({ put, key: BOARD, at: [board, z], y: CURB });
  return [
    stopAt({ key: HELP, x: help, z: z + 0.09, half: 0.3, row: front }),
    stopAt({ key: MAIL, x: mail, z: z + 0.13, half: 0.2, row: front }),
    stopAt({ key: SETTINGS, x: settings, z: z + 0.09, half: 0.3, row: front }),
    stopAt({ key: BOARD, x: board, z: z + 0.06, half: 0.6, row: front }),
  ];
}

const PAVING: RGB = [150, 152, 160];
const STONE_RIM: RGB = [196, 198, 204];

/** `put` with everything drawn turned `turn` quarters about the vertical line through (cx, cz): a house built facing +z, standing as
 *  the founder turned it. A quarter takes the front from +z to -x. */
export function turned(put: Put, { cx, cz, turn }: { cx: number; cz: number; turn: Turn }): Put {
  if (turn === 0) return put;
  const at = ([x, y, z]: [number, number, number]): [number, number, number] => {
    const [dx, dz] = [x - cx, z - cz];
    const [rx, rz] = turn === 1 ? [-dz, dx] : turn === 2 ? [-dx, -dz] : [dz, -dx];
    return [cx + rx, y, cz + rz];
  };
  const out = (block: Parameters<Put>[0]) => {
    const [a, b] = [at(block.from), at(block.to)];
    const round = block.round && turn % 2 ? ({ x: 'z', z: 'x', y: 'y' } as const)[block.round] : block.round;
    put({
      ...block,
      ...(round ? { round } : {}),
      from: [Math.min(a[0], b[0]), a[1], Math.min(a[2], b[2])],
      to: [Math.max(a[0], b[0]), b[1], Math.max(a[2], b[2])],
    });
  };
  return Object.assign(out, { blocks: put.blocks, rec: put.rec, ctx: put.ctx });
}

/** A campfire of stones, crossed logs and a flame at (x, z), with a log to sit on at each side. */
export function campfire(put: Put, { x, z, burning }: { x: number; z: number; burning: boolean }) {
  const part = 'campfire';
  put({ from: [x - 0.32, CURB, z - 0.32], to: [x + 0.32, CURB + 0.1, z + 0.32], kind: 'side', colour: [150, 150, 154], round: 'y', part });
  put({ from: [x - 0.28, CURB + 0.1, z - 0.04], to: [x + 0.28, CURB + 0.2, z + 0.04], kind: 'trunk', round: 'x', part });
  put({ from: [x - 0.04, CURB + 0.1, z - 0.28], to: [x + 0.04, CURB + 0.2, z + 0.28], kind: 'trunk', round: 'z', part });
  put({
    from: [x - 0.14, CURB + 0.14, z - 0.14],
    to: [x + 0.14, CURB + 0.6, z + 0.14],
    kind: 'lit',
    colour: burning ? [255, 150, 48] : [120, 110, 104],
    round: 'y',
  });
  for (const [dx, dz] of [
    [-1.0, 0],
    [1.0, 0],
    [0, 1.0],
  ])
    put({
      from: [x + dx - (dz ? 0.4 : 0.12), CURB, z + dz - (dz ? 0.12 : 0.4)],
      to: [x + dx + (dz ? 0.4 : 0.12), CURB + 0.24, z + dz + (dz ? 0.12 : 0.4)],
      kind: 'trunk',
      round: dz ? 'x' : 'z',
      part,
    });
}

/** A round fountain at (x, z): a stone basin, water, a pillar with a bowl and a jet. */
export function fountain(put: Put, x: number, z: number) {
  const part = 'fountain';
  const disc = (r: number, [y0, y1]: [number, number], look: [Kind, RGB]) =>
    put({ from: [x - r, y0, z - r], to: [x + r, y1, z + r], kind: look[0], colour: look[1], round: 'y', part, solid: true });
  disc(1.9, [CURB, CURB + 0.06], ['walk', STONE_RIM]);
  disc(1.4, [CURB + 0.06, CURB + 0.42], ['side', [214, 212, 204]]);
  disc(1.22, [CURB + 0.3, CURB + 0.44], ['win', [96, 160, 214]]);
  disc(0.22, [CURB + 0.4, CURB + 1.0], ['side', [214, 212, 204]]);
  disc(0.62, [CURB + 0.95, CURB + 1.1], ['side', [214, 212, 204]]);
  disc(0.5, [CURB + 1.08, CURB + 1.14], ['win', [96, 160, 214]]);
  disc(0.07, [CURB + 1.1, CURB + 1.7], ['lit', [190, 226, 250]]);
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

/** `tiles` as runs along x, a block each. */
function runs(tiles: Area[]): Area[] {
  const key = (t: Area) => t.y * 4096 + t.x;
  const have = new Set(tiles.map(key));
  return tiles
    .filter((t) => !have.has(key(t) - 1))
    .map((t) => {
      let w = 1;
      while (have.has(key(t) + w)) w++;
      return { ...t, w };
    });
}

/** The whole city: grass under everything, the roads (roadsArt.ts) and a path to each door, the HQ and the houses where they stand and
 *  turned as they are, the squares' fountains, the hamlets' campfires, lamps, and benches. Trees stand round the rim (yard.ts). */
export function cityRoom(city: City, live: Live = { mail: false }): CityRoom {
  const { blocks, put } = pen();
  const [W, D] = [city.w * U, city.h * U];
  put({ from: [0, -0.02, 0], to: [W, CURB + 0.02, D], kind: 'grass' });
  const plan = city.plan;
  const helpers = { fountain, bench, lamp, campfire, car, turned };
  planGround(put, plan, helpers);
  const paving = (a: Area, colour?: RGB) =>
    put({
      from: [a.x * U, 0, a.y * U],
      to: [(a.x + a.w) * U, 0.17, (a.y + a.h) * U],
      kind: 'walk',
      pattern: 5,
      ...(colour ? { colour } : {}),
    });
  for (const a of plan.paved) paving(a);
  for (const a of runs(city.paths)) paving(a, PAVING);
  const doors: Door[] = [];
  const stops: Door[] = [];
  for (const l of city.lots) {
    const f = footprint(l);
    const [cx, cz] = [(f.x + f.w / 2) * U, (f.y + f.h / 2) * U];
    // Built facing +z on a footprint of its own centre, then turned.
    const front = cz + (l.d / 2) * U;
    const local: Lot = { ...l, x: cx / U - l.w / 2, y: cz / U - l.d / 2 };
    building({ put: turned(put, { cx, cz, turn: l.turn }), lot: local, front });
    // A point `d` metres from the front outward, turned with the house.
    const out = (d: number): [number, number] => {
      const e = front - cz + d;
      return l.turn === 0 ? [cx, cz + e] : l.turn === 1 ? [cx - e, cz] : l.turn === 2 ? [cx, cz - e] : [cx + e, cz];
    };
    doors.push({
      key: l.key,
      at: out(0.5),
      in: out(0.05),
      inside: out(-INSIDE),
      out: out(SQUARE),
      x0: cx - 0.4,
      x1: cx + 0.4,
      front,
      turn: l.turn,
    });
    if (l.key === HQ) stops.push(...hqPavement({ put, span: [l.x * U, (l.x + l.w) * U], front, live }));
  }
  const site = city.site;
  const [sx0, sx1] = [site.x * U + 0.15, (site.x + site.w) * U - 0.15];
  const siteFront = (site.y + site.h) * U;
  buildSite({ put, across: [sx0, sx1], depth: [siteFront - DEPTH, siteFront], curb: CURB });
  {
    const at: [number, number] = [(sx0 + sx1) / 2, siteFront + 0.5];
    stops.push({ key: SITE, at, in: at, inside: at, out: at, x0: at[0] - 0.4, x1: at[0] + 0.4, front: siteFront });
  }
  const working = city.lots.some((l) => l.seats.some((s) => s === 'working' || s === 'waking'));
  planDeco(put, plan, { ...helpers, burning: working });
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
    // A doorway is opened only into a front that faces the camera: a house turned away has its door shut.
    blocks: hollowed(
      blocks,
      doors.filter((d) => d.turn === 0).map((d) => `${DOOR}:${d.key}`),
      CURB,
    ),
    places: [],
    entry: hq?.at ?? [W / 2, D / 2],
    doors,
    stops,
  };
}
