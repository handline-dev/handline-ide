// An agent's temps at work sit at a spare table with a laptop open, on the chairs that face the camera, the one nearest their agent's
// desk first: they look like their agent and carry their own names.
import { deskLamp } from '#src/town/furniture.ts';
import { pen, type Block, type Place, type Room } from '#src/town/room.ts';

const LID: [number, number, number] = [176, 182, 196];
const BASE: [number, number, number] = [120, 126, 138];
/** A laptop's size on the table, in metres, and how tall its lid stands. */
const LAPTOP = { w: 0.22, d: 0.15, lid: 0.15 };
/** How far into a side chair its sitter's middle is, from the chair's front edge. */
const INTO_SEAT = 0.12;
/** Chairs nearer than this across are side by side, in metres. */
const SPACED = 0.7;

type Chair = { x: number; z: number; top: number };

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

/** `room` with each agent's temps at work seated at its tables, a laptop open before each and a lamp by it, but for those in `away` (not
 *  sat down yet); a temp with no chair left is not drawn. A temp keeps the chair it had while that chair is still there, so one going
 *  home moves nobody. */
export function withHelpers(room: Room, away: ReadonlySet<string> = new Set()): Room {
  // In key order, so a temp's chair does not hang on the order the agents come in.
  const wanted = room.people
    .flatMap((p) => (p.helpers ?? []).map((h) => ({ helper: h, of: p.key })))
    .sort((a, b) => a.helper.key.localeCompare(b.helper.key));
  const had = new Map(room.people.map((p) => [p.key, sat.get(p.key)]));
  for (const p of room.people) sat.delete(p.key);
  if (!wanted.length) return room;
  const free = farChairs(room.blocks);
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
    const beside = (c: Chair) => taken().some((t) => Math.abs(t.x - c.x) < SPACED && Math.abs(t.z - c.z) < 0.01);
    free.sort((a, b) => Number(beside(a)) - Number(beside(b)) || near(a) - near(b));
    const chair = free.shift();
    if (!chair) break;
    chosen.set(helper.key, chair);
  }
  const places: Place[] = [];
  const drawn = pen();
  for (const { helper, of } of wanted) {
    const chair = chosen.get(helper.key);
    if (!chair) continue;
    places.push({ person: helper, x: chair.x, z: chair.z - INTO_SEAT, how: 'table', of });
    if (!away.has(helper.key)) laptopAt(drawn, helper.key, chair);
    sat.set(of, (sat.get(of) ?? new Map<string, Chair>()).set(helper.key, chair));
  }
  return { ...room, places: [...room.places, ...places], blocks: [...room.blocks, ...drawn.blocks] };
}
