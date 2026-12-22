// The pieces that seat or name someone: a desk with its papers, a person's desk (whoever sits there in seat order, else the desk the
// founder hires at), the founder's desk, and the team's board inside the door. Each reads the office's
// people from its pen (pieces.ts), so a kept layout seats whoever is in the team now.
import * as F from '#src/town/furniture.ts';
import * as G from '#src/town/furnish.ts';
import { atWork } from '#src/town/motion.ts';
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
// How far past the desk's far edge the chair across it stands, so its seat is the one before the desk turned half round about the desk's
// middle (the daemon turns a desk's floor so).
const ACROSS_CHAIR = 0.01; // and, for the same reason, a thousandth left of the chair before it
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

/** How far right of a doorway's right edge a team's board stands, how far before the line it stands at, and how wide it is. */
const [BOARD_RIGHT, BOARD_IN, BOARD_W] = [0.08, 0.3, 0.5];

/** The team's board's arguments that stand its middle at x, its panel at z. */
export const boardAt = (x: number, z: number) => ({ door: x - BOARD_W / 2 - DOOR_W - BOARD_RIGHT, floor: z + BOARD_IN });

/** A team's board right of the doorway at `door`, just before the line `floor` (the front wall's, inside its door), facing out: two
 *  posts and a cork panel with papers pinned on it, on short legs. Who reads it stands behind it (people.ts). */
export const teamBoard = piece('teamBoard', function teamBoard({ put, door, floor }: { put: Put; door: number; floor: number }) {
  const x0 = door + DOOR_W + BOARD_RIGHT;
  const [x1, z] = [x0 + BOARD_W, floor - BOARD_IN];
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
 *  in papers; the first seat nobody has is the desk the founder hires at, any after it a spare. `down`: across the desk, facing the
 *  camera. */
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
    paperDesk({ put, x, z, tag: `desk:${p.key}`, n: p.queue });
    // A web page open lights its screen with the page, whatever it does.
    const page = !!p.pages?.length;
    const lit = (page || LIT.includes(p.activity)) && !ctx.dark.has(p.key);
    const working = lit && atWork(p.activity);
    if (down) {
      // Across its desk, facing the camera: the screen's back toward us, the chair on the desk's far side, the sitter on its seat; resting,
      // its chair pulled back from the desk, so the mug in its hands shows over it.
      const far = z - F.DESK_D;
      const pulled = turned ? sq(REST_BACK) : 0;
      F.screenBack({ put, x: x + 0.17, z: z - 0.02, y: F.DESK_TOP, lit, ...(working && { beat: p.key }) });
      if (sits) F.deskLamp({ put, x: x + 0.03, z: far + 0.03, y: F.DESK_TOP });
      F.keyboard({ put, x: x + 0.22, z: far + 0.13, y: F.DESK_TOP });
      F.chair({ put, x: x + 0.224, z: far - ACROSS_CHAIR, tag: chair, turned: true, pulled });
      if (sits)
        ctx.places.push({ person: p, x: x + CHAIR_MID, z: far - ACROSS_SEAT, how: 'desk', chair, turned: true, down: true, pulled });
      return;
    }
    F.screen({
      put,
      x: x + 0.17,
      z: z - 0.2,
      y: F.DESK_TOP,
      lit,
      ...((working || (lit && page)) && { tag: screenOf(p.key) }),
      ...(working && { beat: p.key }),
    });
    F.keyboard({ put, x: x + 0.22, z: z - 0.08, y: F.DESK_TOP, mouse: 0.34 });
    // In front of the plant, when it has one.
    if (sits) F.deskLamp({ put, x: x + 0.03, z: z - (deco === 'plant' ? 0.15 : 0.36), y: F.DESK_TOP });
    if (deco === 'plant') F.plant({ put, x: x + 0.07, z: z - 0.3, y: F.DESK_TOP, size: 0.24 });
    if (deco === 'mug') G.mug({ put, x: x + 0.06 + (seat % 2) * 0.03, z: z - 0.14, y: F.DESK_TOP, n: seat });
    F.chair({ put, x: x + 0.225, z: z + 0.3, tag: chair, turned, out: turned });
    if (sits) ctx.places.push({ person: p, x: x + CHAIR_MID, z: z + SEAT_Z, how: 'desk', chair, turned });
  },
  { w: F.DESK_W, d: F.DESK_D },
);

/** A desk nobody sits at, `tag` naming it and its chair. */
function emptyDesk({ put, x, z, down, tag }: { put: Put; x: number; z: number; down: boolean; tag: string }) {
  paperDesk({ put, x, z, tag, n: 0 });
  if (down) {
    F.screenBack({ put, x: x + 0.17, z: z - 0.02, y: F.DESK_TOP });
    F.chair({ put, x: x + 0.224, z: z - F.DESK_D - ACROSS_CHAIR, tag, turned: true });
    return;
  }
  F.screen({ put, x: x + 0.17, z: z - 0.2, y: F.DESK_TOP, lit: false });
  F.keyboard({ put, x: x + 0.22, z: z - 0.08, y: F.DESK_TOP, mouse: 0.34 });
  F.chair({ put, x: x + 0.225, z: z + 0.3, tag });
}

/** The founder's desk at (x, z), with a paper for every decision waiting and an empty chair; `down`: its chair across it, facing the camera. */
export const founderDesk = piece(
  'founderDesk',
  function founderDesk({ put, x, z, down = false }: { put: Put; x: number; z: number; down?: boolean }) {
    paperDesk({ put, x, z, tag: MY_DESK, n: put.ctx?.decisions ?? 0 });
    if (down) {
      const far = z - F.DESK_D;
      F.screenBack({ put, x: x + 0.17, z: z - 0.02, y: F.DESK_TOP });
      F.keyboard({ put, x: x + 0.22, z: far + 0.13, y: F.DESK_TOP });
      F.chair({ put, x: x + 0.224, z: far - ACROSS_CHAIR, tag: MY_CHAIR, turned: true });
      return;
    }
    F.screen({ put, x: x + 0.17, z: z - 0.2, y: F.DESK_TOP, lit: false });
    F.keyboard({ put, x: x + 0.22, z: z - 0.08, y: F.DESK_TOP });
    F.chair({ put, x: x + 0.225, z: z + 0.3, tag: MY_CHAIR });
  },
  { w: F.DESK_W, d: F.DESK_D },
);
