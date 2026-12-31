// What the nearby window shows (NearWindow.tsx): the thing the founder has stopped beside in an office, a person (its chat), the papers
// on a desk (its tasks), the founder's own desk (the decisions), the team's board inside the door (its page) or a thing hung (hung.ts). Never chosen while walking; kept while the founder is still close to
// it, so the window does not blink while it turns or takes a step; gone once it walks off.
import type { Facing } from '#src/town/founder.tsx';
import type { Hung } from '#src/town/hung.ts';
import type { Person } from '#src/town/model.ts';
import { SQUARE } from '#src/town/room.ts';
import { nearestTile, through, type Floor, type Rect, type Spot } from '#src/town/walk.ts';

/** A thing the founder can stand beside: where it stands for it (`at`, or `right`, the desk's other side, or any of `around`, the other
 *  squares about one standing), and what that opens. `where`: where its person or the thing hung is, which settles a square two share (sofa
 *  neighbours). */
export type Near = {
  key: string;
  at: Spot;
  right?: Spot;
  around?: Spot[];
  opens: string;
  title: string;
  person?: Person;
  where?: Spot;
  /** A person or the team's board is beside from any square this close to `where` too, with none of the `walls` between. */
  reach?: { far: number; walls: Rect[] };
};

/** How close to a thing's spot the founder stops to be beside it, and how far it walks off before it has left it, in metres. */
export const BESIDE = 0.35;
export const LEFT = 0.6;
/** How close to a person the founder is beside them from any side: the squares touching them, and one further behind their chair. */
const PERSON_REACH = 0.78;
/** The same for the team's board, from its middle: the squares touching it. It is read from the square behind it (`at`). */
const BOARD_REACH = 0.75;

const gap = (a: Spot, b: Spot) => Math.hypot(a[0] - b[0], a[1] - b[1]);
const apart = (me: Spot, t: Pick<Near, 'at' | 'right' | 'around'>) =>
  Math.min(...[t.at, ...(t.right ? [t.right] : []), ...(t.around ?? [])].map((s) => gap(me, s)));

/** How far the founder at `me` is from `t`'s person or board, when that is within its reach and in sight; else null. */
function reached(me: Spot, t: Near, more = 0): number | null {
  if (!t.reach || !t.where) return null;
  const d = gap(me, t.where);
  return d <= t.reach.far + more && !t.reach.walls.some((w) => through(w, me, t.where!)) ? d : null;
}

/** Each facing's way on the floor. */
const AHEAD: Record<Facing, Spot> = { down: [0, 1], up: [0, -1], left: [-1, 0], right: [1, 0] };

/** Of `things`, the one whose person, or the thing hung, is the nearest within a quarter turn either side of the way the founder at `at` faces. */
function faced(at: Spot, facing: Facing, things: Near[]): Near | null {
  const [fx, fz] = AHEAD[facing];
  let best: Near | null = null;
  for (const t of things) {
    if (!t.where) continue;
    const [dx, dz] = [t.where[0] - at[0], t.where[1] - at[1]];
    const ahead = dx * fx + dz * fz;
    if (ahead > 0 && ahead >= Math.abs(dx * fz - dz * fx) && (!best || gap(at, t.where) < gap(at, best.where!))) best = t;
  }
  return best;
}

/** What the founder at `me` is beside now, among `things`, having been beside `was`. Beside
 *  several, the one it faces, a person or a thing hung, so turning picks between them. Two things can share a spot (a desk's side is the
 *  next desk's papers, two on a sofa the square between them): else the one whose person is nearer, else the one listed first. */
export function nearOf({
  me,
  things,
  was,
}: {
  me: { at: Spot; moving: boolean; facing?: Facing } | null;
  things: Near[];
  was: Near | null;
}): Near | null {
  if (!me) return null;
  const kept = was && things.find((t) => t.key === was.key);
  const stays = kept && (apart(me.at, kept) <= LEFT || reached(me.at, kept, LEFT - BESIDE) !== null) ? kept : null;
  if (me.moving) return stays;
  // A thing's own spot comes before one only in reach of it.
  const score = (t: Near) => {
    const d = apart(me.at, t);
    if (d <= BESIDE) return d;
    const far = reached(me.at, t);
    return far === null ? Infinity : BESIDE + far;
  };
  const beside = things.filter((t) => score(t) < Infinity);
  const looked = beside.length > 1 && me.facing ? faced(me.at, me.facing, beside) : null;
  if (looked) return looked;
  let best: Near | null = null;
  let least = Infinity;
  const nearer = (t: Near, b: Near) => !!t.where && !!b.where && gap(me.at, t.where) < gap(me.at, b.where);
  for (const t of beside) {
    const d = score(t);
    if (d < least || (d === least && best && nearer(t, best))) [best, least] = [t, d];
  }
  return best ?? stays;
}

/** The way the founder at `at` turns to look at `where`. */
export function facingTo(at: Spot, where: Spot): Facing {
  const [dx, dz] = [where[0] - at[0], where[1] - at[1]];
  if (Math.abs(dx) > Math.abs(dz)) return dx < 0 ? 'left' : 'right';
  return dz < 0 ? 'up' : 'down';
}

/** On a floor walked square by square, the square a walk to a spot stops on (founder.tsx go). */
export const squareOf =
  (g: { floor: Floor; tile?: number }) =>
  (at: Spot): Spot =>
    (g.tile && nearestTile(g.floor, g.tile, at)) || at;

/** Whether a key pushing the founder from the square middle `at` the way `dir` says pushes into the desk chair whose sitter sits at
 *  `seat`: that chair takes the two squares either side of its sitter, as a desk's chair stands across its two squares. */
export function pushesInto({ tile, at, dir: [dx, dz], seat }: { tile: number; at: Spot; dir: Spot; seat: Spot }): boolean {
  const [sx, sz] = Math.abs(dx) >= Math.abs(dz) ? [Math.sign(dx), 0] : [0, Math.sign(dz)];
  if (!sx && !sz) return false;
  const square = (v: number) => Math.floor(v / tile);
  const [c, r] = [square(at[0]) + sx, square(at[1]) + sz];
  return r === square(seat[1]) && (c === square(seat[0] - tile / 2) || c === square(seat[0] + tile / 2));
}

/** The key of a thing hung: another thing on its piece is another thing to stand beside; a board of several stays one. */
export const hungKey = (h: Pick<Hung, 'piece' | 'one'>) => `hung:${h.piece}${h.one ? `.${h.one.id}` : ''}`;

type Placed = { person: Person; at: Spot; right?: Spot; around?: Spot[]; where?: Spot };

/** The things of an office drawn as `cast` to stand beside: each person at its desk and where it sits elsewhere (its chat), the papers on
 *  each desk (its tasks), the founder's desk (`desk`), the team's board (`team`, its page) and what is hung (`hung`); `people` the newest
 *  of them. `onto`: the square a walk to a spot stops on. */
export function thingsOf({
  cast,
  people,
  desk,
  onto = (at) => at,
  team,
  hung = [],
  walls = [],
}: {
  cast: { desks: Placed[]; spots: Placed[]; papers: Placed[]; mine?: { seat: Spot }; board?: { at: Spot } };
  people: Person[];
  desk: { opens: string; title: string };
  onto?: (at: Spot) => Spot;
  team?: { opens: string; title: string };
  hung?: Hung[];
  walls?: Rect[];
}): Near[] {
  const chat =
    (where: string) =>
    (s: Placed): Near => {
      const p = people.find((q) => q.key === s.person.key) ?? s.person;
      const [right, around] = [s.right && onto(s.right), s.around?.map(onto)];
      return {
        key: `${where}:${p.key}`,
        at: onto(s.at),
        right,
        around,
        opens: `chat:${p.key}`,
        title: p.name,
        person: p,
        where: s.where,
        reach: { far: PERSON_REACH, walls },
      };
    };
  return [
    ...cast.desks.map(chat('desk')),
    ...cast.spots.map(chat('spot')),
    ...cast.papers.map((s) => ({
      key: `papers:${s.person.key}`,
      at: onto(s.at),
      opens: `tasks|${s.person.key}`,
      title: `Tasks · ${s.person.name}`,
    })),
    ...(cast.mine ? [{ key: 'mine', at: cast.mine.seat, ...desk }] : []),
    ...(cast.board && team
      ? [
          {
            key: 'board',
            at: onto(cast.board.at),
            where: [cast.board.at[0], cast.board.at[1] + SQUARE] as Spot,
            reach: { far: BOARD_REACH, walls },
            ...team,
          },
        ]
      : []),
    ...hung
      .filter((h) => h.at.length > 0)
      .map((h) => ({ key: hungKey(h), at: h.at[0], around: h.at.slice(1), where: h.where, opens: h.opens, title: h.title })),
  ];
}
