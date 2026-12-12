// The pieces that seat or name someone: a desk with its papers, a person's desk (whoever sits there in seat order, else the desk the
// founder hires at), the founder's desk with who starts standing by it, and the team's board inside the door. Each reads the office's
// people from its pen (pieces.ts), so a kept layout seats whoever is in the team now.
import * as F from '#src/town/furniture.ts';
import * as G from '#src/town/furnish.ts';
import type { Person } from '#src/town/model.ts';
import { piece } from '#src/town/pieces.ts';
import {
  ACROSS_SEAT,
  CHAIR_MID,
  DOOR_W,
  HIRE_DESK,
  LIT,
  MY_CHAIR,
  MY_DESK,
  papersOf,
  screenOf,
  SEAT_Z,
  sq,
  TEAM_BOARD,
  type Put,
} from '#src/town/room.ts';
import { placeOf } from '#src/town/steady.ts';

const SHEET_T = 0.022; // one paper of a stack
const MOST_SHEETS = 14; // a stack stops growing here, however long the queue
const REST_BACK = 0.5; // how many squares one resting across its desk pulls its chair back

/** A desk at (x, z) with a stack of `n` papers on its back right corner, each a little askew. */
function paperDesk({ put, x, z, tag, n }: { put: Put; x: number; z: number; tag: string; n: number }) {
  F.desk({ put, x, z, tag });
  for (let k = 0; k < Math.min(n, MOST_SHEETS); k++) {
    const [dx, dz] = [((k * 37) % 5) * 0.006, ((k * 23) % 3) * 0.006];
    const y = F.DESK_TOP + k * SHEET_T;
    put({ from: [x + 0.57 + dx, y, z - 0.37 + dz], to: [x + 0.7 + dx, y + SHEET_T, z - 0.2 + dz], kind: 'paper', tag: papersOf(tag) });
  }
}

/** A team's board just inside its `door`, right of it, before the front wall's `floor`, facing out: two posts and a cork panel with papers
 *  pinned on it, on short legs. Who reads it stands behind it (people.ts). */
export const teamBoard = piece('teamBoard', function teamBoard({ put, door, floor }: { put: Put; door: number; floor: number }) {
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
});

/** What stands on a person's desk beside its screen. */
export type Deco = 'plant' | 'mug' | 'none';

/** The desk of seat `seat`, its left front corner at (x, z): whoever has that seat sits at it, its screen lit while it works, its queue
 *  in papers and its bag by it; the first seat nobody has is the desk the founder hires at, any after it a spare. `down`: across the desk,
 *  facing the camera. */
export const workDesk = piece(
  'desk',
  function workDesk({
    put,
    x,
    z,
    seat,
    down = false,
    deco = 'none',
  }: {
    put: Put;
    x: number;
    z: number;
    seat: number;
    down?: boolean;
    deco?: Deco;
  }) {
    const ctx = put.ctx;
    if (!ctx) return;
    const p = ctx.people[seat];
    if (!p) return emptyDesk({ put, x, z, down, tag: seat === ctx.people.length ? HIRE_DESK : `desk:spare:${seat}` });
    const turned = placeOf(p) === 'turned';
    const sits = placeOf(p) === 'desk' || turned;
    const chair = `chair:${p.key}`;
    // Its chair stands turned out only while its sitter shows.
    const out = turned && !ctx.vacant;
    paperDesk({ put, x, z, tag: `desk:${p.key}`, n: p.queue });
    if (down) {
      // Across its desk, facing the camera: the screen's back toward us, the chair on the desk's far side, the sitter on its seat; resting,
      // its chair pulled back from the desk, so the mug in its hands shows over it.
      const far = z - F.DESK_D;
      const pulled = out ? sq(REST_BACK) : 0;
      F.screenBack({ put, x: x + 0.17, z: z - 0.02, y: F.DESK_TOP });
      F.keyboard({ put, x: x + 0.22, z: far + 0.13, y: F.DESK_TOP });
      F.chair({ put, x: x + 0.225, z: far, tag: chair, turned: true, pulled });
      G.packed({ put, p, x, z, across: true });
      if (sits)
        ctx.places.push({ person: p, x: x + CHAIR_MID, z: far - ACROSS_SEAT, how: 'desk', chair, turned: true, down: true, pulled });
      return;
    }
    const lit = LIT.includes(p.activity) && !ctx.dark.has(p.key);
    F.screen({ put, x: x + 0.17, z: z - 0.2, y: F.DESK_TOP, lit, tag: lit && p.activity === 'working' ? screenOf(p.key) : undefined });
    F.keyboard({ put, x: x + 0.22, z: z - 0.08, y: F.DESK_TOP, mouse: 0.34 });
    if (deco === 'plant') F.plant({ put, x: x + 0.07, z: z - 0.3, y: F.DESK_TOP, size: 0.24 });
    if (deco === 'mug') G.mug({ put, x: x + 0.06 + (seat % 2) * 0.03, z: z - 0.14, y: F.DESK_TOP, n: seat });
    F.chair({ put, x: x + 0.225, z: z + 0.3, tag: chair, turned: out, out });
    G.packed({ put, p, x, z, across: false });
    if (sits) ctx.places.push({ person: p, x: x + CHAIR_MID, z: z + SEAT_Z, how: 'desk', chair, turned });
  },
);

/** A desk nobody sits at, `tag` naming it and its chair. */
function emptyDesk({ put, x, z, down, tag }: { put: Put; x: number; z: number; down: boolean; tag: string }) {
  paperDesk({ put, x, z, tag, n: 0 });
  if (down) {
    F.screenBack({ put, x: x + 0.17, z: z - 0.02, y: F.DESK_TOP });
    F.chair({ put, x: x + 0.225, z: z - F.DESK_D, tag, turned: true });
    return;
  }
  F.screen({ put, x: x + 0.17, z: z - 0.2, y: F.DESK_TOP, lit: false });
  F.keyboard({ put, x: x + 0.22, z: z - 0.08, y: F.DESK_TOP, mouse: 0.34 });
  F.chair({ put, x: x + 0.225, z: z + 0.3, tag });
}

/** The founder's desk at (x, z), with a paper for every decision waiting and an empty chair; whoever is starting stands beside it, one
 *  each side a row (`four`: two each side, a row further back for every four), never nearer the back than `minZ`. The HQ's people sit
 *  where its room puts them. */
export const founderDesk = piece(
  'founderDesk',
  function founderDesk({ put, x, z, four = false, minZ }: { put: Put; x: number; z: number; four?: boolean; minZ?: number }) {
    const ctx = put.ctx;
    paperDesk({ put, x, z, tag: MY_DESK, n: ctx?.decisions ?? 0 });
    F.screen({ put, x: x + 0.17, z: z - 0.2, y: F.DESK_TOP, lit: false });
    F.keyboard({ put, x: x + 0.22, z: z - 0.08, y: F.DESK_TOP });
    F.chair({ put, x: x + 0.225, z: z + 0.3, tag: MY_CHAIR });
    if (!ctx || ctx.hq) return;
    const stand = four ? [x - sq(0.5), x - sq(1.5), x + sq(2.5), x + sq(3.5)] : [x - sq(0.5), x + sq(2.5)];
    ctx.people
      .filter((p: Person) => placeOf(p) === 'door')
      .forEach((p, i) => {
        const back = z + sq(0.5) - Math.floor(i / stand.length) * sq(1);
        ctx.places.push({ person: p, x: stand[i % stand.length], z: minZ === undefined ? back : Math.max(minZ, back), how: 'door' });
      });
  },
);
