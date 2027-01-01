// An agent's temps at work sit at a spare table with a laptop open, on the chairs that face the camera, the one nearest their agent's
// desk first, and on a free sofa seat with the laptop on their knees once those are taken: they look like their agent and carry their
// own names.
import { deskLamp, LAP_LID, SOFA_SEAT, sofaSeats } from '#src/town/furniture.ts';
import type { Facing } from '#src/town/poses.ts';
import { pen, type Block, type Place, type Room } from '#src/town/room.ts';

const LID: [number, number, number] = [176, 182, 196];
const BASE: [number, number, number] = [120, 126, 138];
/** A laptop's size on the table, in metres, and how tall its lid stands. */
const LAPTOP = { w: 0.22, d: 0.15, lid: 0.15 };
/** How far into a side chair its sitter's middle is, from the chair's front edge. */
const INTO_SEAT = 0.12;
/** Chairs nearer than this across are side by side, in metres. */
const SPACED = 0.7;

/** How far ahead of a sofa's sitter the laptop on their knees starts, in metres. */
const LAP = LAP_LID.ahead - LAPTOP.d;
/** A sofa seat this near one who rests on a sofa is theirs; this near where the next agent stands, it is left clear. */
const [TAKEN, NEXT] = [0.3, 0.6];
/** Where the laptop on a sitter's knees is: how high over the seat, and the span it takes across them, in metres. Facing the camera or
 *  away it is centred. Sideways it is a thin edge on the near thigh, in front of the body as the camera sees it, and raised by what
 *  standing nearer drops it in the picture. */
const FRONT_ON_LAP = { lift: 0.06, span: [-0.11, 0.11], lid: 0.012 };
// A lid as thin as the front one reads as a stick from the side.
const SIDE_ON_LAP = { lift: 0.17, span: [0.08, 0.11], lid: 0.03 };
/** Which way one sitting `facing` looks, across and toward the camera. */
const LOOKS: Record<Facing, [number, number]> = { down: [0, 1], up: [0, -1], left: [-1, 0], right: [1, 0] };

/** A table's far chair, or with `facing` a sofa's seat. */
type Chair = { x: number; z: number; top: number; facing?: Facing };

/** The seats of the sofas, each sofa's way read off where its back stands (a mirrored office's blocks have moved from where they were put). */
function sofaChairs(blocks: readonly Block[]): Chair[] {
  const sofas = new Map<string, Block[]>();
  for (const b of blocks) if (b.part?.startsWith('sofa:')) sofas.set(b.part, [...(sofas.get(b.part) ?? []), b]);
  return [...sofas.values()].flatMap((parts) => {
    const [x0, x1] = [Math.min(...parts.map((b) => b.from[0])), Math.max(...parts.map((b) => b.to[0]))];
    const [z0, z1] = [Math.min(...parts.map((b) => b.from[2])), Math.max(...parts.map((b) => b.to[2]))];
    const back = parts.find((b) => b.from[1] === 0.2 && b.to[1] === 0.4);
    if (!back) return [];
    const across = x1 - x0 > z1 - z0;
    const beyond = across ? back.from[2] + back.to[2] < z0 + z1 : back.from[0] + back.to[0] > x0 + x1;
    const ways: [Facing, Facing] = across ? ['down', 'up'] : ['left', 'right'];
    const facing = ways[beyond ? 0 : 1];
    return sofaSeats({ x: x0, z: z1, facing }).map((s) => ({ ...s, top: SOFA_SEAT }));
  });
}

/** The chairs on the far side of a table, facing the camera across it: their middle, front edge and the table top's height. */
function farChairs(blocks: readonly Block[]): Chair[] {
  const tops = blocks.filter((b) => b.part?.startsWith('table:') && b.solid);
  const seats = blocks.filter((b) => b.part?.startsWith('seat:') && b.solid);
  return seats.flatMap((s) => {
    const mid = (s.from[0] + s.to[0]) / 2;
    const t = tops.find((t) => mid > t.from[0] && mid < t.to[0] && Math.abs(s.to[2] - t.from[2]) < 0.12);
    return t ? [{ x: mid, z: s.to[2], top: t.to[1] }] : [];
  });
}

/** The chair each agent's temps last sat on, by agent then temp: a temp stays on it while it is there, so one going home moves nobody. */
const sat = new Map<string, Map<string, Chair>>();

const same = (a: Chair, b: Chair) => Math.abs(a.x - b.x) < 0.01 && Math.abs(a.z - b.z) < 0.01;

/** A laptop open on `chair`'s table toward its sitter, its far edge just under their hands, the lid's back to the camera at the laptop's
 *  near edge, and a lamp by it. */
function laptopAt({ blocks, put }: ReturnType<typeof pen>, key: string, chair: Chair) {
  const [x0, z0, y] = [chair.x - LAPTOP.w / 2, chair.z + 0.03, chair.top];
  const part = `laptop:${key}`;
  blocks.push({ from: [x0, y, z0], to: [x0 + LAPTOP.w, y + 0.012, z0 + LAPTOP.d], kind: 'thing', part, colour: BASE });
  blocks.push({
    from: [x0, y + 0.012, z0 + LAPTOP.d - 0.012],
    to: [x0 + LAPTOP.w, y + 0.012 + LAPTOP.lid, z0 + LAPTOP.d],
    kind: 'thing',
    part,
    colour: LID,
  });
  deskLamp({ put, x: x0 + LAPTOP.w + 0.04, z: chair.z + 0.06, y });
}

/** A laptop on the knees of the one on the sofa seat `seat`, the lid's back away from them. */
function laptopOnKnees({ blocks }: ReturnType<typeof pen>, key: string, seat: Chair & { facing: Facing }) {
  const [fx, fz] = LOOKS[seat.facing];
  const { lift, span, lid } = fx ? SIDE_ON_LAP : FRONT_ON_LAP;
  const y = seat.top + lift;
  // Facing away its body is before it: drawn, only scraps of it would show round the shoulders.
  if (seat.facing === 'up') return;
  // A box from `near` to `far` ahead of the sitter, the laptop's width across them.
  const box = ([near, far]: [number, number], [y0, y1]: [number, number], colour: [number, number, number]) => {
    const side = (u: number, d: number): [number, number] => [seat.x + fx * d + fz * u, seat.z + fz * d + fx * u];
    // Sideways, `span` counts toward the camera whichever way the sitter faces.
    const [[ax, az], [bx, bz]] = [side(span[0] * (fx || 1), near), side(span[1] * (fx || 1), far)];
    const [from, to] = [
      [Math.min(ax, bx), y0, Math.min(az, bz)],
      [Math.max(ax, bx), y1, Math.max(az, bz)],
    ] as Block['from'][];
    blocks.push({ from, to, kind: 'thing', part: `laptop:${key}`, colour });
  };
  box([LAP, LAP + LAPTOP.d], [y, y + 0.012], BASE);
  box([LAP + LAPTOP.d - lid, LAP + LAPTOP.d], [y + 0.012, y + 0.012 + LAPTOP.lid], LID);
}

/** `room` with each agent's temps at work seated at its tables, a laptop open before each and a lamp by it, or on its sofas when no
 *  chair is left, but for the laptops of those in `away` (not sat down yet); a temp with no seat left is not drawn. A temp keeps the
 *  seat it had while that seat is still there, so one going home moves nobody. */
export function withHelpers(room: Room, away: ReadonlySet<string> = new Set()): Room {
  // In key order, so a temp's chair does not hang on the order the agents come in.
  const wanted = room.people
    .flatMap((p) => (p.helpers ?? []).map((h) => ({ helper: h, of: p.key })))
    .sort((a, b) => a.helper.key.localeCompare(b.helper.key));
  const had = new Map(room.people.map((p) => [p.key, sat.get(p.key)]));
  for (const p of room.people) sat.delete(p.key);
  if (!wanted.length) return room;
  const resting = room.places.filter((p) => p.how === 'sofa');
  const by = (at: { x: number; z: number }, s: Chair, reach: number) => Math.hypot(at.x - s.x, at.z - s.z) < reach;
  // Not a seat someone rests on (one alone on a sofa sits between its two), nor by where the HQ's next agent stands.
  const join = room.join && { x: room.join[0], z: room.join[1] };
  const empty = (s: Chair) => !resting.some((p) => by(p, s, TAKEN)) && !(join && by(join, s, NEXT));
  const free = [...farChairs(room.blocks), ...sofaChairs(room.blocks).filter(empty)];
  const chosen = new Map<string, Chair>();
  for (const { helper, of } of wanted) {
    const was = had.get(of)?.get(helper.key);
    const i = was ? free.findIndex((c) => same(c, was)) : -1;
    if (i >= 0) chosen.set(helper.key, free.splice(i, 1)[0]);
  }
  const taken = () => [...chosen.values()];
  for (const { helper, of } of wanted) {
    if (chosen.has(helper.key)) continue;
    // Nearest its agent's desk, wherever the agent itself is now.
    const desk = room.blocks.find((b) => b.tag === `desk:${of}`);
    const [ox, oz] = desk ? [(desk.from[0] + desk.to[0]) / 2, (desk.from[2] + desk.to[2]) / 2] : [0, 0];
    const near = (c: Chair) => Math.hypot(c.x - ox, c.z - oz);
    // A chair beside a taken one only when no other is left, so two names side by side do not crowd.
    // On a sofa seen from its side the other seat is behind, one hiding part of the other.
    const beside = (c: Chair) =>
      [...taken(), ...resting].some((t) => {
        const [across, deep] = [Math.abs(t.x - c.x), Math.abs(t.z - c.z)];
        const sideOn = c.facing === 'left' || c.facing === 'right';
        return sideOn ? across < 0.05 && deep < SPACED : across < SPACED && deep < 0.01;
      });
    free.sort((a, b) => Number(!!a.facing) - Number(!!b.facing) || Number(beside(a)) - Number(beside(b)) || near(a) - near(b));
    const chair = free.shift();
    if (!chair) break;
    chosen.set(helper.key, chair);
  }
  const places: Place[] = [];
  const drawn = pen();
  for (const { helper, of } of wanted) {
    const chair = chosen.get(helper.key);
    if (!chair) continue;
    const { x, z, facing } = chair;
    places.push(facing ? { person: helper, x, z, how: 'sofa', facing, of } : { person: helper, x, z: z - INTO_SEAT, how: 'table', of });
    if (!away.has(helper.key)) {
      if (facing) laptopOnKnees(drawn, helper.key, { ...chair, facing });
      else laptopAt(drawn, helper.key, chair);
    }
    sat.set(of, (sat.get(of) ?? new Map<string, Chair>()).set(helper.key, chair));
  }
  return { ...room, places: [...room.places, ...places], blocks: [...room.blocks, ...drawn.blocks] };
}
