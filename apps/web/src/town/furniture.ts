// The office's furniture, built from boxes and cylinders as the city is (street.ts). A piece stands with its left front corner at (x, z)
// and reaches right along x and back along -z, facing the camera; a plant is centred on (x, z). The boxes of one piece are one part,
// outlined only around the whole, and a piece's `tag` names it for the pixels that show it.
import { piece } from '#src/town/pieces.ts';
import { SOFA_SIT, type Block, type Put } from '#src/town/room.ts';
import type { Facing } from '#src/town/poses.ts';
import { DESK_LAMP_LIGHT, SCREEN_LIGHT, TABLE_LAMP_LIGHT, type LightKind } from '#src/town/nightLight.ts';

type RGB = [number, number, number];

export const DESK_TOP = 0.384;
/** A desk's width, and its depth, front to back. */
export const DESK_W = 0.734;
export const DESK_D = 0.39;
const DESK: RGB = [236, 236, 232];
const STEEL: RGB = [176, 182, 192];
const INK: RGB = [52, 56, 70];
const CHAIR_LEG: RGB = [150, 154, 166];
const CUSHION: RGB = [210, 212, 218];
/** A turned-out chair's, darker, to stand out from the white desk behind it. */
const CUSHION_SHADE: RGB = [178, 182, 200];
export const SCREEN_LIT: RGB = [150, 190, 235];
const SCREEN_DARK: RGB = [58, 62, 78];
const POT: RGB = [240, 238, 232];
const SOIL: RGB = [110, 78, 56];
const LEAVES: RGB[] = [
  [72, 140, 64],
  [88, 162, 72],
  [108, 180, 86],
];
const WOOD: RGB = [196, 132, 80];
const BOOKS: RGB[] = [
  [70, 110, 190],
  [240, 236, 224],
  [230, 170, 60],
  [200, 80, 80],
  [90, 150, 100],
  [130, 90, 160],
];

/** A desk 0.73 m wide and 0.39 m deep: a white top on four square steel legs, a panel across the back between them. */
export function desk({ put, x, z, tag }: { put: Put; x: number; z: number; tag: string }) {
  const part = `desk:${x},${z}`;
  const [x0, x1, z0, z1] = [x, x + DESK_W, z - DESK_D, z];
  put({ from: [x0, DESK_TOP - 0.03, z0], to: [x1, DESK_TOP, z1], kind: 'thing', part, tag, colour: DESK, solid: true });
  for (const lx of [x0 + 0.02, x1 - 0.08])
    for (const lz of [z0 + 0.02, z1 - 0.08])
      put({ from: [lx, 0, lz], to: [lx + 0.06, DESK_TOP - 0.03, lz + 0.06], kind: 'thing', part, colour: STEEL });
  put({ from: [x0 + 0.05, 0.12, z0 + 0.03], to: [x1 - 0.05, DESK_TOP - 0.03, z0 + 0.05], kind: 'thing', part, colour: STEEL });
}

/** How high the seat of a desk chair turned out to the camera is, in metres: its sitter's feet reach the floor. */
export const OUT_SEAT = 0.2;

/** A desk chair 0.3 m across: legs on castors, a seat, a back and two arms, its back toward the camera; `turned`, its back to the desk;
 *  `out`, with no desk between us and the sitter, lower and wider than them, so it shows round them; `pulled`, drawn that far back (-z)
 *  from where it stands, still taking the floor there. */
export function chair({
  put: draw,
  x,
  z: stands,
  tag,
  turned = false,
  out = false,
  pulled = 0,
}: {
  put: Put;
  x: number;
  z: number;
  tag: string;
  turned?: boolean;
  out?: boolean;
  pulled?: number;
}) {
  const part = `chair:${x},${stands}`;
  const z = stands - pulled;
  const put = (b: Block) => draw(pulled ? { ...b, pulled } : b);
  const [cx, cz] = [x + 0.142, z - 0.13];
  const cloth = out ? CUSHION_SHADE : CUSHION;
  put({ from: [cx - 0.13, 0.02, cz - 0.02], to: [cx + 0.13, 0.05, cz + 0.02], kind: 'thing', part, tag, colour: CHAIR_LEG });
  put({ from: [cx - 0.02, 0.02, cz - 0.13], to: [cx + 0.02, 0.05, cz + 0.13], kind: 'thing', part, colour: CHAIR_LEG });
  for (const [dx, dz] of [
    [-0.12, 0],
    [0.12, 0],
    [0, -0.12],
    [0, 0.12],
  ])
    put({
      from: [cx + dx - 0.02, 0, cz + dz - 0.02],
      to: [cx + dx + 0.02, 0.03, cz + dz + 0.02],
      kind: 'thing',
      part,
      colour: CHAIR_LEG,
      round: 'x',
    });
  const wide = out ? 0.07 : 0;
  const seat = out ? OUT_SEAT : 0.25;
  const top = out ? 0.57 : 0.6;
  const inset = out ? 0 : 0.02;
  const [x0, x1] = [x - wide, x + 0.285 + wide];
  put({
    from: [cx - 0.022, 0.05, cz - 0.022],
    to: [cx + 0.022, seat - 0.05, cz + 0.022],
    kind: 'thing',
    part,
    colour: STEEL,
    round: 'y',
  });
  const cushion = (from: number, to: number, more?: Pick<Block, 'solid'>) =>
    put({ from: [from, seat - 0.05, z - 0.27], to: [to, seat, z - 0.02], kind: 'thing', part, colour: cloth, ...more });
  // The floor it takes is the same turned out or pulled back, so neither the walks nor a layout (offer.ts) change as its sitter rests.
  cushion(x, x + 0.285, { solid: true });
  if (out) {
    cushion(x0, x);
    cushion(x + 0.285, x1);
  }
  const back = turned ? z - 0.27 : z - 0.06;
  put({ from: [x0 + inset, seat - 0.03, back], to: [x1 - inset, top, back + 0.06], kind: 'thing', part, colour: cloth });
  for (const ax of [x0 - 0.01, x1 - 0.02]) {
    put({ from: [ax, seat, z - 0.2], to: [ax + 0.03, seat + 0.04, z - 0.06], kind: 'thing', part, colour: CHAIR_LEG });
    put({ from: [ax + 0.005, seat - 0.05, z - 0.15], to: [ax + 0.025, seat, z - 0.12], kind: 'thing', part, colour: CHAIR_LEG });
  }
}

/** A screen on a desk at height y, facing the camera: a foot, a neck and the panel, its picture lit (with lines of text) while `lit`;
 *  `tag` names the lit picture, a piece of its own then, for one that moves (monitors.tsx), and `beat` the working agent its light
 *  brightens and dims with. */
export function screen(at: { put: Put; x: number; z: number; y: number; lit: boolean; tag?: string; beat?: string }) {
  const { put, x, z, y, lit, tag, beat } = at;
  const part = `screen:${x},${z}`;
  const mid = x + 0.197;
  put({ from: [mid - 0.07, y, z - 0.1], to: [mid + 0.07, y + 0.01, z - 0.02], kind: 'thing', part, colour: INK });
  put({ from: [mid - 0.018, y, z - 0.09], to: [mid + 0.018, y + 0.1, z - 0.06], kind: 'thing', part, colour: INK });
  put({ from: [x, y + 0.08, z - 0.06], to: [x + 0.393, y + 0.294, z - 0.03], kind: 'thing', part, colour: INK });
  if (lit)
    put({
      from: [x + 0.02, y + 0.1, z - 0.03],
      to: [x + 0.373, y + 0.274, z - 0.022],
      kind: 'lit',
      part: tag ?? part,
      tag,
      colour: SCREEN_LIT,
      pattern: 3,
      light: { ...SCREEN_LIGHT, off: [0, 0.086], on: y, beat },
    });
  else put({ from: [x + 0.02, y + 0.1, z - 0.03], to: [x + 0.373, y + 0.274, z - 0.022], kind: 'thing', part, colour: SCREEN_DARK });
}

/** A desk lamp standing on a desk or a table at height y, its foot's left back corner at (x, z): a round foot, a stem and a
 *  shade giving off `light`. */
export function deskLamp({ put, x, z, y, light = DESK_LAMP_LIGHT }: { put: Put; x: number; z: number; y: number; light?: LightKind }) {
  const part = `deskLamp:${x},${z}`;
  put({ from: [x, y, z], to: [x + 0.09, y + 0.014, z + 0.09], kind: 'thing', part, colour: INK, round: 'y' });
  put({ from: [x + 0.037, y, z + 0.037], to: [x + 0.053, y + 0.2, z + 0.053], kind: 'thing', part, colour: INK, round: 'y' });
  put({
    from: [x - 0.01, y + 0.17, z - 0.005],
    to: [x + 0.1, y + 0.24, z + 0.095],
    kind: 'lit',
    part,
    colour: [255, 226, 160],
    round: 'y',
    light: { ...light, off: [-0.055, 0], on: y },
  });
}

/** A screen on a desk at height y seen from behind, facing away from the camera: a foot, a neck and the panel's back, giving off its
 *  light toward the one sitting across while `lit`, brightening and dimming with the working agent `beat`. */
export function screenBack(at: { put: Put; x: number; z: number; y: number; lit?: boolean; beat?: string }) {
  const { put, x, z, y, lit = false, beat } = at;
  const part = `screen:${x},${z}`;
  const mid = x + 0.197;
  put({ from: [mid - 0.07, y, z - 0.08], to: [mid + 0.07, y + 0.01, z], kind: 'thing', part, colour: INK });
  put({ from: [mid - 0.018, y, z - 0.06], to: [mid + 0.018, y + 0.1, z - 0.03], kind: 'thing', part, colour: INK });
  put({
    from: [x, y + 0.08, z - 0.1],
    to: [x + 0.393, y + 0.294, z - 0.06],
    kind: 'thing',
    part,
    colour: INK,
    ...(lit && { light: { ...SCREEN_LIGHT, off: [0, -0.08], on: y, beat } }),
  });
  put({ from: [mid - 0.08, y + 0.12, z - 0.06], to: [mid + 0.08, y + 0.24, z - 0.045], kind: 'thing', part, colour: SCREEN_DARK });
}

/** A keyboard and, `mouse` metres to its right, a mouse, on a desk at height y. */
export function keyboard({ put, x, z, y, mouse }: { put: Put; x: number; z: number; y: number; mouse?: number }) {
  const part = `keys:${x},${z}`;
  put({ from: [x, y, z - 0.118], to: [x + 0.282, y + 0.014, z], kind: 'thing', part, colour: [60, 64, 78] });
  put({ from: [x + 0.015, y + 0.014, z - 0.105], to: [x + 0.267, y + 0.026, z - 0.015], kind: 'thing', part, colour: [96, 100, 116] });
  if (mouse !== undefined)
    put({
      from: [x + mouse - 0.025, y, z - 0.085],
      to: [x + mouse + 0.025, y + 0.024, z],
      kind: 'thing',
      colour: [60, 64, 78],
      round: 'z',
    });
}

/** A plant in a round white pot centred on (x, z) at height y, `size` metres tall: a short trunk under a round crown of leaf clumps, the
 *  lower ones darker. */
export const plant = piece('plant', function plant({ put, x, z, y, size }: { put: Put; x: number; z: number; y: number; size: number }) {
  const part = `plant:${x},${z},${y}`;
  const r = size * 0.14;
  const pot = size * 0.32;
  put({ from: [x - r, y, z - r], to: [x + r, y + pot, z + r], kind: 'thing', part, colour: POT, round: 'y', solid: y === 0 });
  put({
    from: [x - r * 0.85, y + pot, z - r * 0.85],
    to: [x + r * 0.85, y + pot + 0.005, z + r * 0.85],
    kind: 'thing',
    part,
    colour: SOIL,
    round: 'y',
  });
  const trunk = size * 0.025;
  put({ from: [x - trunk, y + pot, z - trunk], to: [x + trunk, y + size * 0.6, z + trunk], kind: 'thing', part, colour: BARK, round: 'y' });
  // Clumps as (across, back, up, radius, height), in crowns: a ring low, a smaller ring over it, one on top.
  const crown = size * 0.22;
  const mid = y + size * 0.62;
  for (const [dx, dz, dy, cr, ch, shade] of CLUMPS) {
    const [cx, cz, cy, rr] = [x + dx * crown, z + dz * crown, mid + dy * crown, cr * crown];
    put({
      from: [cx - rr, cy - ch * crown, cz - rr],
      to: [cx + rr, cy + ch * crown, cz + rr],
      kind: 'thing',
      part,
      colour: LEAVES[shade],
      round: 'y',
    });
  }
});

const BARK: RGB = [120, 86, 60];
const CLUMPS: [number, number, number, number, number, 0 | 1 | 2][] = [
  [0, 0, 0, 0.95, 0.5, 0],
  [-0.55, 0.15, -0.1, 0.55, 0.38, 0],
  [0.55, 0.2, -0.05, 0.55, 0.38, 0],
  [0.05, 0.5, -0.15, 0.55, 0.36, 1],
  [-0.3, -0.35, 0.35, 0.6, 0.4, 1],
  [0.35, -0.2, 0.4, 0.55, 0.38, 1],
  [-0.2, 0.3, 0.5, 0.5, 0.34, 2],
  [0.25, 0.35, 0.55, 0.45, 0.3, 2],
  [0, 0, 0.9, 0.45, 0.3, 2],
];

/** A sofa's width and depth, in metres. */
export const SOFA_W = 0.98;
export const SOFA_D = 0.41;
/** How far back from a sofa's front its back starts. */
export const SOFA_BACK = 0.35;
/** The top of a sofa's back, in metres. */
export const SOFA_TOP = 0.42;
/** The top of a sofa's seat cushions, in metres. */
export const SOFA_SEAT = 0.28;
/** Where the lid of a laptop on a sitter's knees stands: how far ahead of them and how high, in metres. */
export const LAP_LID = { ahead: 0.25, up: SOFA_SEAT + 0.06 };

/** Where a point of a sofa standing at (x, z) facing `facing` is on the floor: `u` along it, `v` back from its front. Its footprint is
 *  SOFA_W by SOFA_D, turned with it, its left front corner (as the camera sees the footprint) at (x, z). */
function sofaPoint({ x, z, facing }: { x: number; z: number; facing: Facing }, u: number, v: number): [number, number] {
  if (facing === 'up') return [x + SOFA_W - u, z - SOFA_D + v];
  if (facing === 'left') return [x + v, z - u];
  if (facing === 'right') return [x + SOFA_D - v, z - SOFA_W + u];
  return [x + u, z - v];
}

/** Where the two who sit on a sofa standing at (x, z) facing `facing` sit, its first seat first. */
export const sofaSeats = (at: { x: number; z: number; facing: Facing }) =>
  [0.27, 0.75].map((u) => {
    const [x, z] = sofaPoint(at, u, SOFA_SIT);
    return { x, z, facing: at.facing };
  });

/** A two-seat sofa 0.98 m wide, facing the camera unless `facing` turns it: a base on short wooden feet, two seat cushions with a seam
 *  between, a slim back and arms rolled over at the top. */
export const sofa = piece(
  'sofa',
  function sofa({
    put,
    x,
    z,
    fabric = [104, 160, 150],
    seat,
    facing = 'down',
  }: {
    put: Put;
    x: number;
    z: number;
    fabric?: RGB;
    /** Its first seat's place among a lounge's seats, the second's next; or each one's. */
    seat?: number | [number, number];
    facing?: Facing;
  }) {
    const part = `sofa:${x},${z}`;
    const at = { x, z, facing };
    // A box of it as seen from its front, `u` across and `v` back, turned onto the floor.
    const box = (
      [u0, y0, v0]: [number, number, number],
      [u1, y1, v1]: [number, number, number],
      more: Omit<Block, 'from' | 'to' | 'kind'>,
    ) => {
      const [[ax, az], [bx, bz]] = [sofaPoint(at, u0, v0), sofaPoint(at, u1, v1)];
      const across = facing === 'left' || facing === 'right';
      const round = more.round && across ? ({ x: 'z', z: 'x', y: 'y' } as const)[more.round] : more.round;
      put({
        ...more,
        from: [Math.min(ax, bx), y0, Math.min(az, bz)],
        to: [Math.max(ax, bx), y1, Math.max(az, bz)],
        kind: 'thing',
        part,
        ...(round && { round }),
      });
    };
    const [s0, s1] = sofaSeats(at);
    const [o0, o1] = typeof seat === 'number' ? [seat, seat + 1] : (seat ?? []);
    put.ctx?.seats?.push({ ...s0, order: o0 }, { ...s1, order: o1 });
    const roll = fabric.map((c) => Math.min(255, c + 12)) as RGB;
    box([0, 0.04, 0], [SOFA_W, 0.2, SOFA_D], { colour: fabric, solid: true });
    for (const fu of [0.03, 0.91]) for (const fv of [0.34, 0.03]) box([fu, 0, fv], [fu + 0.04, 0.04, fv + 0.04], { colour: [120, 80, 50] });
    box([0, 0.2, SOFA_BACK], [SOFA_W, 0.4, SOFA_D], { colour: fabric });
    box([0, 0.38, SOFA_BACK], [SOFA_W, SOFA_TOP, SOFA_D], { colour: roll, round: 'x' });
    for (const au of [0, 0.86]) {
      box([au, 0.2, 0], [au + 0.12, 0.3, SOFA_D], { colour: fabric });
      box([au, 0.24, 0], [au + 0.12, 0.36, SOFA_D], { colour: roll, round: 'z' });
    }
    for (const su of [0.12, 0.495]) box([su, 0.2, 0.01], [su + 0.36, SOFA_SEAT, 0.35], { colour: roll });
  },
);

/** A low coffee table, its top 0.66 by 0.4 m, on four legs, with a shelf under and a lamp on it for those on the sofas round it. */
export const coffeeTable = piece('coffeeTable', function coffeeTable({ put, x, z }: { put: Put; x: number; z: number }) {
  const part = `table:${x},${z}`;
  const [x0, x1, z0, z1] = [x, x + 0.66, z - 0.4, z];
  put({ from: [x0, 0.2, z0], to: [x1, 0.23, z1], kind: 'thing', part, colour: [200, 142, 88], solid: true });
  for (const lx of [x0 + 0.02, x1 - 0.06])
    for (const lz of [z0 + 0.02, z1 - 0.06])
      put({ from: [lx, 0, lz], to: [lx + 0.04, 0.2, lz + 0.04], kind: 'thing', part, colour: [150, 100, 62] });
  put({ from: [x0 + 0.05, 0.06, z0 + 0.05], to: [x1 - 0.05, 0.08, z1 - 0.05], kind: 'thing', part, colour: [176, 122, 76] });
  deskLamp({ put, x: x0 + 0.285, z: z0 + 0.155, y: 0.23, light: TABLE_LAMP_LIGHT });
});

/** A rug or tiles on the floor from (x0, z0) to (x1, z1). */
export const carpet = piece(
  'floor',
  ({ put, x0, z0, x1, z1, colour }: { put: Put; x0: number; z0: number; x1: number; z1: number; colour: RGB }) =>
    put({ from: [x0, 0, z0], to: [x1, 0.006, z1], kind: 'rug', colour }),
);

/** A rug 1.57 by 0.92 m lying flat, a darker band round its middle. */
export const rug = piece('rug', function rug({ put, x, z }: { put: Put; x: number; z: number }) {
  put({ from: [x, 0, z - 0.92], to: [x + 1.57, 0.006, z], kind: 'rug' });
  put({ from: [x + 0.12, 0.006, z - 0.8], to: [x + 1.45, 0.008, z - 0.12], kind: 'rug', colour: [226, 210, 184] });
  put({ from: [x + 0.2, 0.008, z - 0.72], to: [x + 1.37, 0.01, z - 0.2], kind: 'rug' });
});

/** An open bookcase 0.4 m wide and 0.88 m tall against the wall, three shelves of books of every colour and height. */
export const bookcase = piece('bookcase', function bookcase({ put, x, z }: { put: Put; x: number; z: number }) {
  const part = `bookcase:${x},${z}`;
  const [x1, z0, t] = [x + 0.4, z - 0.25, 0.03];
  put({ from: [x, 0, z0], to: [x1, t, z], kind: 'thing', part, colour: WOOD, solid: true });
  put({ from: [x, t, z0], to: [x1, 0.88, z0 + 0.02], kind: 'thing', part, colour: [170, 110, 64] });
  for (const sx of [x, x1 - t]) put({ from: [sx, t, z0], to: [sx + t, 0.88, z], kind: 'thing', part, colour: WOOD });
  for (const y of [0.2, 0.42, 0.64, 0.85]) put({ from: [x + t, y, z0], to: [x1 - t, y + t, z], kind: 'thing', part, colour: WOOD });
  [0.23, 0.45, 0.67].forEach((y, shelf) => {
    let bx = x + t + 0.01;
    for (let k = 0; ; k++) {
      const n = shelf * 7 + k;
      const w = 0.03 + ((n * 7) % 3) * 0.008;
      if (bx + w > x1 - t) break;
      const h = 0.11 + ((n * 5) % 4) * 0.015;
      if ((n * 3) % 7 !== 6)
        put({ from: [bx, y, z0 + 0.03], to: [bx + w, y + h, z - 0.03], kind: 'thing', part, colour: BOOKS[(n * 5) % BOOKS.length] });
      bx += w + 0.004;
    }
  });
});

/** A kitchen cabinet 0.43 m wide and 0.45 m tall: a body, a darker counter over it, two doors with handles. */
export const cabinet = piece('cabinet', function cabinet({ put, x, z }: { put: Put; x: number; z: number }) {
  const part = `cabinet:${x},${z}`;
  put({ from: [x, 0, z - 0.45], to: [x + 0.43, 0.42, z - 0.02], kind: 'thing', part, colour: [236, 224, 206], solid: true });
  put({ from: [x - 0.01, 0.42, z - 0.46], to: [x + 0.44, 0.45, z + 0.01], kind: 'thing', part, colour: [196, 168, 132] });
  for (const dx of [x + 0.02, x + 0.22]) {
    put({ from: [dx, 0.04, z - 0.02], to: [dx + 0.19, 0.4, z], kind: 'thing', part, colour: [244, 236, 222] });
    const hx = dx === x + 0.02 ? dx + 0.15 : dx + 0.02;
    put({ from: [hx, 0.26, z], to: [hx + 0.02, 0.34, z + 0.015], kind: 'thing', part, colour: [150, 150, 160] });
  }
});

/** A red espresso machine at height y: its body at the back, a steel top, the head over a drip tray and a white cup in front of it. */
export const coffeeMachine = piece(
  'coffeeMachine',
  function coffeeMachine({ put, x, z, y }: { put: Put; x: number; z: number; y: number }) {
    const part = `coffee:${x},${z}`;
    const red: RGB = [196, 64, 56];
    put({ from: [x, y, z - 0.24], to: [x + 0.19, y + 0.17, z - 0.1], kind: 'thing', part, colour: red });
    put({ from: [x, y + 0.17, z - 0.24], to: [x + 0.19, y + 0.19, z - 0.1], kind: 'thing', part, colour: STEEL });
    put({ from: [x + 0.03, y + 0.11, z - 0.1], to: [x + 0.16, y + 0.15, z - 0.05], kind: 'thing', part, colour: red });
    put({ from: [x + 0.01, y, z - 0.1], to: [x + 0.18, y + 0.02, z], kind: 'thing', part, colour: STEEL });
    put({ from: [x + 0.065, y + 0.02, z - 0.06], to: [x + 0.125, y + 0.08, z], kind: 'thing', colour: [244, 242, 236], round: 'y' });
  },
);
