// The town's own places, built from boxes as the rest of the city is (street.ts places them): the town hall where Settings is, and on the
// HQ's pavement the mailbox, the notice board and the help post. Each carries a `house:` tag, to be clicked, and a `sign:` tag for its name, as a building does.
import { DOOR, type Put } from '#src/town/room.ts';

type RGB = [number, number, number];

const STONE: RGB = [226, 218, 200];
const DARK: RGB = [58, 62, 72];
const WHITE: RGB = [246, 244, 238];
const RED: RGB = [222, 64, 52];

/** A front from x0 to x1 at z = `front`, `top` high. */
type Front = { key: string; x0: number; x1: number; front: number; top: number; storey: number };

/** The door in the middle of a front, from the ground so it swings, and the sign over it. */
function doorAndSign({ put, f, colour, height, sign }: { put: Put; f: Front; colour: RGB; height: number; sign: [number, number] }) {
  const mid = (f.x0 + f.x1) / 2;
  put({ from: [mid - 0.3, 0, f.front + 0.01], to: [mid + 0.3, height, f.front + 0.04], kind: 'door', colour, tag: `${DOOR}:${f.key}` });
  put({
    from: [mid - 0.6, sign[0], f.front + sign[1]],
    to: [mid + 0.6, sign[0] + 0.22, f.front + sign[1] + 0.04],
    kind: 'side',
    colour: DARK,
    tag: `sign:${f.key}`,
  });
}

/** The town hall: four columns before a pale front, a band over them, tall windows between, the door in the middle. */
export function townHall(put: Put, f: Front) {
  const { x0, x1, front, top } = f;
  const mid = (x0 + x1) / 2;
  for (const [a, b] of [
    [x0 - 0.05, mid - 0.35],
    [mid + 0.35, x1 + 0.05],
  ])
    put({ from: [a, 0, front], to: [b, 0.12, front + 0.42], kind: 'side', colour: STONE });
  const step = (x1 - x0 - 0.7) / 3;
  for (let k = 0; k < 4; k++) {
    const cx = x0 + 0.35 + k * step;
    put({ from: [cx - 0.12, 0.12, front + 0.12], to: [cx + 0.12, top - 0.35, front + 0.36], kind: 'side', colour: WHITE, round: 'y' });
  }
  put({ from: [x0 - 0.05, top - 0.35, front], to: [x1 + 0.05, top - 0.05, front + 0.42], kind: 'side', colour: STONE });
  for (let r = 1; r < Math.round(top / f.storey); r++)
    for (let k = 0; k < 3; k++) {
      const cx = x0 + 0.35 + (k + 0.5) * step;
      if (Math.abs(cx - mid) > 0.2)
        put({ from: [cx - 0.15, r * f.storey + 0.2, front], to: [cx + 0.15, r * f.storey + 0.8, front + 0.03], kind: 'win' });
    }
  doorAndSign({ put, f, colour: [120, 84, 60], height: 1.0, sign: [1.12, 0.42] });
}

/** A mailbox at (x, z) on a pavement `y` high, its flag up while there is mail. */
export function mailbox({ put, key, at: [x, z], y, flag }: { put: Put; key: string; at: [number, number]; y: number; flag: boolean }) {
  const tag = `house:${key}`;
  put({ from: [x - 0.04, y, z - 0.04], to: [x + 0.04, y + 0.7, z + 0.04], kind: 'side', colour: DARK, solid: true, tag });
  put({
    from: [x - 0.2, y + 0.7, z - 0.13],
    to: [x + 0.2, y + 0.98, z + 0.13],
    kind: 'side',
    colour: [52, 96, 178],
    round: 'x',
    tag,
    solid: true,
  });
  if (flag) {
    put({ from: [x + 0.2, y + 0.8, z - 0.02], to: [x + 0.24, y + 1.3, z + 0.02], kind: 'side', colour: DARK, tag });
    put({ from: [x + 0.2, y + 1.06, z - 0.02], to: [x + 0.5, y + 1.3, z + 0.02], kind: 'side', colour: RED, tag });
  } else put({ from: [x + 0.2, y + 0.8, z - 0.1], to: [x + 0.23, y + 0.86, z + 0.2], kind: 'side', colour: RED, tag });
  put({ from: [x - 0.02, y + 0.98, z - 0.01], to: [x + 0.02, y + 1.26, z + 0.01], kind: 'side', colour: DARK });
  put({ from: [x - 0.4, y + 1.26, z - 0.01], to: [x + 0.4, y + 1.46, z + 0.03], kind: 'side', colour: DARK, tag: `sign:${key}` });
}

/** A notice board at (x, z) facing the street, papers pinned on it. */
export function noticeBoard({ put, key, at: [x, z], y }: { put: Put; key: string; at: [number, number]; y: number }) {
  const tag = `house:${key}`;
  for (const dx of [-0.55, 0.5])
    put({ from: [x + dx, y, z - 0.04], to: [x + dx + 0.05, y + 1.4, z + 0.04], kind: 'side', colour: DARK, solid: true, tag });
  put({ from: [x - 0.6, y + 0.6, z], to: [x + 0.6, y + 1.35, z + 0.05], kind: 'side', colour: [176, 132, 88], tag, solid: true });
  const papers: [number, number, RGB][] = [
    [-0.45, 1.0, [250, 250, 244]],
    [-0.15, 1.05, [252, 236, 140]],
    [0.15, 0.95, [250, 250, 244]],
    [-0.35, 0.7, [190, 220, 250]],
    [0.05, 0.7, [250, 250, 244]],
    [0.32, 0.72, [252, 236, 140]],
  ];
  for (const [dx, h, colour] of papers)
    put({ from: [x + dx, y + h, z + 0.05], to: [x + dx + 0.22, y + h + 0.26, z + 0.06], kind: 'side', colour, tag });
  put({ from: [x - 0.6, y + 1.35, z], to: [x + 0.6, y + 1.55, z + 0.06], kind: 'side', colour: DARK, tag: `sign:${key}` });
}

/** The help post at (x, z): a pole with a round blue board showing an "i". */
export function helpPost({ put, key, at: [x, z], y }: { put: Put; key: string; at: [number, number]; y: number }) {
  const tag = `house:${key}`;
  put({ from: [x - 0.04, y, z - 0.04], to: [x + 0.04, y + 1.5, z + 0.04], kind: 'side', colour: DARK, solid: true, tag });
  put({
    from: [x - 0.32, y + 1.1, z + 0.04],
    to: [x + 0.32, y + 1.74, z + 0.09],
    kind: 'side',
    colour: [52, 110, 200],
    round: 'z',
    tag,
    solid: true,
  });
  put({ from: [x - 0.04, y + 1.2, z + 0.09], to: [x + 0.04, y + 1.46, z + 0.11], kind: 'side', colour: WHITE, tag });
  put({ from: [x - 0.045, y + 1.52, z + 0.09], to: [x + 0.045, y + 1.61, z + 0.11], kind: 'side', colour: WHITE, round: 'z', tag });
  put({ from: [x - 0.4, y + 0.82, z + 0.04], to: [x + 0.4, y + 1.02, z + 0.09], kind: 'side', colour: DARK, tag: `sign:${key}` });
}
