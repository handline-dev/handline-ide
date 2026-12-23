// What a workspace's house looks like by the size of its team (street.ts calls these): a cottage with a pitched roof for a small team,
// and for six agents or more the building, warmer for its awning, window boxes and roof garden.
import { BIG_TEAM, type Lot } from '#src/town/city.ts';
import { STOPPED_GLOW } from '#src/town/palette.ts';
import { DOOR, type Put } from '#src/town/room.ts';
import { U } from '#src/town/street.ts';

type RGB = [number, number, number];
const CURB = 0.1;
const DARK: RGB = [58, 62, 72];
const FRAME: RGB = [240, 238, 232];
const WHITE: RGB = [246, 244, 238];

/** The kinds of house, by how many agents the team has. */
export type Shape = 'cottage' | 'building';
export const shapeOf = (people: number): Shape => (people < BIG_TEAM ? 'cottage' : 'building');

/** What each of a cottage's two windows shows: lit for each agent at work, then red for each stopped on a fault, as a building's windows do. */
function glowOf(lot: Lot): ('lit' | 'stopped' | 'dark')[] {
  const at = lot.seats.filter((s) => s === 'working' || s === 'waking').length;
  const hurt = lot.seats.filter((s) => s === 'error').length;
  return [0, 1].map((k) => (k < at ? 'lit' : k < at + hurt ? 'stopped' : 'dark'));
}

/** A window of glass in a frame on a front at z = `front`, centred at `cx`, its sill at `y`. */
function window(
  put: Put,
  { glow, cx, y, front, part }: { glow: 'lit' | 'stopped' | 'dark'; cx: number; y: number; front: number; part: string },
) {
  put({
    from: [cx - 0.17, y + 0.05, front],
    to: [cx + 0.17, y + 0.57, front + 0.025],
    kind: glow === 'dark' ? 'win' : 'lit',
    ...(glow === 'stopped' ? { colour: STOPPED_GLOW } : {}),
  });
  put({ from: [cx - 0.22, y, front], to: [cx - 0.17, y + 0.62, front + 0.06], kind: 'frame', part, colour: FRAME });
  put({ from: [cx + 0.17, y, front], to: [cx + 0.22, y + 0.62, front + 0.06], kind: 'frame', part, colour: FRAME });
  put({ from: [cx - 0.17, y + 0.57, front], to: [cx + 0.17, y + 0.62, front + 0.06], kind: 'frame', part, colour: FRAME });
  put({ from: [cx - 0.17, y, front], to: [cx + 0.17, y + 0.05, front + 0.06], kind: 'frame', part, colour: FRAME });
  put({ from: [cx - 0.012, y + 0.05, front], to: [cx + 0.012, y + 0.57, front + 0.04], kind: 'frame', colour: FRAME });
}

/** A box of flowers under a window at `cx`, standing on its sill. */
export function flowerBox(put: Put, { cx, y, front, part }: { cx: number; y: number; front: number; part: string }) {
  put({
    from: [cx - 0.24, y, front + 0.04],
    to: [cx + 0.24, y + 0.1, front + 0.17],
    kind: 'side',
    part,
    colour: [112, 76, 52],
    top: [214, 84, 120],
  });
  put({
    from: [cx - 0.2, y + 0.1, front + 0.07],
    to: [cx + 0.2, y + 0.16, front + 0.14],
    kind: 'leaf',
    part,
    colour: [84, 150, 70],
    top: [236, 190, 70],
  });
}

/** A shop awning over the ground floor from x0 to x1, striped red and cream, reaching out over the pavement. */
export function awning(put: Put, { x0, x1, front }: { x0: number; x1: number; front: number }) {
  const n = Math.max(2, Math.round((x1 - x0) / 0.3));
  const w = (x1 - x0) / n;
  for (let i = 0; i < n; i++) {
    const colour: RGB = i % 2 === 0 ? [200, 68, 60] : [244, 236, 220];
    const [a, b] = [x0 + i * w, x0 + (i + 1) * w];
    put({ from: [a, 0.76, front], to: [b, 0.8, front + 0.2], kind: 'side', colour, part: 'awning' });
    put({ from: [a, 0.69, front + 0.2], to: [b, 0.8, front + 0.24], kind: 'side', colour, part: 'awning' });
  }
}

/** A garden on a roof at height `top` between x0 and x1, z0 and z1: grass, a hedge along the back and two round shrubs. */
export function roofGarden(put: Put, { x0, x1, z0, z1, top }: { x0: number; x1: number; z0: number; z1: number; top: number }) {
  put({ from: [x0, top, z0], to: [x1, top + 0.05, z1], kind: 'grass' });
  put({ from: [x0, top + 0.05, z0], to: [x1, top + 0.3, z0 + 0.22], kind: 'leaf', colour: [70, 132, 64] });
  for (const [f, colour] of [
    [0.3, [236, 120, 140]],
    [0.7, [244, 196, 80]],
  ] as [number, RGB][]) {
    const x = x0 + (x1 - x0) * f;
    put({
      from: [x - 0.18, top + 0.05, z0 + 0.45],
      to: [x + 0.18, top + 0.38, z0 + 0.81],
      kind: 'leaf',
      colour: [84, 150, 70],
      top: colour,
      round: 'y',
    });
  }
}

/** A cottage for a small team: cream walls, a stepped red roof with a chimney and its smoke, two windows with flowers, the
 *  door, a low white fence and the name over the door. */
export function cottage({ put, lot, front }: { put: Put; lot: Lot; front: number }) {
  const [x0, x1] = [lot.x * U + 0.2, (lot.x + lot.w) * U - 0.2];
  const mid = (x0 + x1) / 2;
  const part = `b:${lot.key}`;
  const z0 = front - 1.7;
  const eave = 1.2;
  const wall: RGB = lot.empty ? [214, 208, 196] : [240, 226, 196];
  put({
    from: [x0, 0, z0],
    to: [x1, eave, front],
    kind: 'wall',
    solid: true,
    part,
    tag: `house:${lot.key}`,
    colour: wall,
    top: [120, 76, 60],
  });
  // The roof in steps, each narrower and a little back, red.
  const half = (x1 - x0) / 2 + 0.12;
  for (let i = 0; i < 4; i++) {
    const d = (half * i) / 4.4;
    const shade = 1 - 0.1 * i;
    const roof: RGB = [Math.round(220 * shade), Math.round(84 * shade), Math.round(70 * shade)];
    put({
      from: [x0 - 0.12 + d, eave + i * 0.1, z0 - 0.1],
      to: [x1 + 0.12 - d, eave + (i + 1) * 0.1, front + 0.12],
      kind: 'side',
      colour: roof,
      top: roof,
      part: `${part}:roof`,
    });
  }
  // The chimney on the right, and its smoke drifting up.
  const cx = x1 - 0.45;
  put({
    from: [cx - 0.14, eave + 0.1, z0 + 0.4],
    to: [cx + 0.14, eave + 0.8, z0 + 0.68],
    kind: 'side',
    colour: [150, 120, 108],
    part: `${part}:roof`,
  });
  for (const [i, r] of [0.11, 0.14, 0.17].entries())
    put({
      from: [cx - r + i * 0.06, eave + 0.85 + i * 0.22, z0 + 0.54 - r],
      to: [cx + r + i * 0.06, eave + 0.85 + i * 0.22 + 0.2, z0 + 0.54 + r],
      kind: 'side',
      colour: [236, 236, 240],
      round: 'y',
    });
  for (const [k, d] of [-0.85, 0.85].entries()) {
    window(put, { glow: glowOf(lot)[k], cx: mid + d, y: 0.34, front, part: `win:${lot.key}:${d}` });
    flowerBox(put, { cx: mid + d, y: 0.24, front, part: `box:${lot.key}:${d}` });
  }
  const door = `${DOOR}:${lot.key}`;
  put({ from: [mid - 0.25, 0, front + 0.01], to: [mid + 0.25, 0.76, front + 0.04], kind: 'door', colour: [150, 100, 64], tag: door });
  put({ from: [mid - 0.18, 0.36, front + 0.04], to: [mid + 0.18, 0.68, front + 0.05], kind: 'win', colour: [120, 150, 176], tag: door });
  put({ from: [mid - 0.55, 0.88, front], to: [mid + 0.55, 1.1, front + 0.06], kind: 'side', colour: DARK, tag: `sign:${lot.key}` });
  // A low white fence along the pavement, open at the door.
  const rail = `fence:${lot.key}`;
  for (const [a, b] of [
    [x0 - 0.05, mid - 0.5],
    [mid + 0.5, x1 + 0.05],
  ]) {
    put({ from: [a, CURB + 0.14, front + 0.38], to: [b, CURB + 0.18, front + 0.41], kind: 'side', colour: WHITE, part: rail });
    put({ from: [a, CURB + 0.06, front + 0.38], to: [b, CURB + 0.1, front + 0.41], kind: 'side', colour: WHITE, part: rail });
    for (let x = a; x <= b + 0.01; x += 0.3)
      put({ from: [x, CURB, front + 0.37], to: [x + 0.05, CURB + 0.22, front + 0.42], kind: 'side', colour: WHITE, part: rail });
  }
}
