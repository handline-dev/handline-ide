// The town's own places, built from boxes as the rest of the city is (street.ts places them): on the HQ's pavement and its square's the
// mailbox, the notice board, the help post and the Settings post. Each carries a `house:` tag, to be clicked, and a `sign:` tag for its name,
// as a building does.
import type { Put } from '#src/town/room.ts';

type RGB = [number, number, number];

const DARK: RGB = [58, 62, 72];
const WHITE: RGB = [246, 244, 238];
const RED: RGB = [222, 64, 52];
/** Every place's sign stands at this height on its pole, above what the place shows, so the names of the HQ's square read on one line. */
const [SIGN_AT, SIGN_TOP] = [1.8, 2.0];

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
  put({ from: [x - 0.02, y + 0.98, z - 0.01], to: [x + 0.02, y + SIGN_AT, z + 0.01], kind: 'side', colour: DARK });
  put({ from: [x - 0.4, y + SIGN_AT, z - 0.01], to: [x + 0.4, y + SIGN_TOP, z + 0.03], kind: 'side', colour: DARK, tag: `sign:${key}` });
}

/** A notice board at (x, z) facing the street, papers pinned on it. */
export function noticeBoard({ put, key, at: [x, z], y }: { put: Put; key: string; at: [number, number]; y: number }) {
  const tag = `house:${key}`;
  for (const dx of [-0.55, 0.5])
    put({ from: [x + dx, y, z - 0.04], to: [x + dx + 0.05, y + SIGN_AT, z + 0.04], kind: 'side', colour: DARK, solid: true, tag });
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
  put({ from: [x - 0.6, y + SIGN_AT, z], to: [x + 0.6, y + SIGN_TOP, z + 0.06], kind: 'side', colour: DARK, tag: `sign:${key}` });
}

/** The help post at (x, z): a pole with a round blue board showing an "i". */
export function helpPost({ put, key, at: [x, z], y }: { put: Put; key: string; at: [number, number]; y: number }) {
  const tag = `house:${key}`;
  put({ from: [x - 0.04, y, z - 0.04], to: [x + 0.04, y + SIGN_AT, z + 0.04], kind: 'side', colour: DARK, solid: true, tag });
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
  put({ from: [x - 0.4, y + SIGN_AT, z + 0.04], to: [x + 0.4, y + SIGN_TOP, z + 0.09], kind: 'side', colour: DARK, tag: `sign:${key}` });
}

/** The Settings post at (x, z): a pole with a round white board showing a dark gear. */
export function settingsPost({ put, key, at: [x, z], y }: { put: Put; key: string; at: [number, number]; y: number }) {
  const tag = `house:${key}`;
  const [cy, f] = [y + 1.42, z + 0.09];
  put({ from: [x - 0.04, y, z - 0.04], to: [x + 0.04, y + SIGN_AT, z + 0.04], kind: 'side', colour: DARK, solid: true, tag });
  put({ from: [x - 0.32, cy - 0.32, z + 0.04], to: [x + 0.32, cy + 0.32, f], kind: 'side', colour: WHITE, round: 'z', tag, solid: true });
  // The gear, dark on the white so the boxes' outlines vanish into it: a wheel, eight teeth round it, and its hole.
  put({ from: [x - 0.17, cy - 0.17, f], to: [x + 0.17, cy + 0.17, f + 0.02], kind: 'side', colour: DARK, round: 'z', tag });
  for (let k = 0; k < 8; k++) {
    const [dx, dy] = [Math.cos((k * Math.PI) / 4) * 0.2, Math.sin((k * Math.PI) / 4) * 0.2];
    put({ from: [x + dx - 0.05, cy + dy - 0.05, f], to: [x + dx + 0.05, cy + dy + 0.05, f + 0.02], kind: 'side', colour: DARK, tag });
  }
  put({ from: [x - 0.065, cy - 0.065, f + 0.02], to: [x + 0.065, cy + 0.065, f + 0.03], kind: 'side', colour: WHITE, round: 'z', tag });
  put({ from: [x - 0.4, y + SIGN_AT, z + 0.04], to: [x + 0.4, y + SIGN_TOP, z + 0.09], kind: 'side', colour: DARK, tag: `sign:${key}` });
}
