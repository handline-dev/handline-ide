// What the nearby window shows (NearWindow.tsx): the thing the founder has stopped beside in an office, a person (its chat), the papers
// on a desk (its tasks), the founder's own desk (the decisions) or the team's board inside the door (its page). Never chosen while walking; kept while the founder is still close to
// it, so the window does not blink while it turns or takes a step; gone once it walks off.
import type { Person } from '#src/town/model.ts';
import { freeAt, nearestTile, type Floor, type Spot } from '#src/town/walk.ts';

/** A thing the founder can stand beside: where it stands for it (`at`, or `right`, the desk's other side), and what that opens. */
export type Near = { key: string; at: Spot; right?: Spot; opens: string; title: string; person?: Person };

/** How close to a thing's spot the founder stops to be beside it, and how far it walks off before it has left it, in metres. */
export const BESIDE = 0.35;
export const LEFT = 0.6;

const gap = (a: Spot, b: Spot) => Math.hypot(a[0] - b[0], a[1] - b[1]);
const apart = (me: Spot, t: Pick<Near, 'at' | 'right'>) => Math.min(gap(me, t.at), t.right ? gap(me, t.right) : Infinity);

/** What the founder at `me` is beside now, among `things`, having been beside `was`. Two things can share a spot (a desk's side is the
 *  next desk's papers): the one clicked to walk there (`sought`) wins, else the one listed first. */
export function nearOf({
  me,
  things,
  was,
  sought,
}: {
  me: { at: Spot; moving: boolean } | null;
  things: Near[];
  was: Near | null;
  sought?: string | null;
}): Near | null {
  if (!me) return null;
  const kept = was && things.find((t) => t.key === was.key);
  const stays = kept && apart(me.at, kept) <= LEFT ? kept : null;
  if (me.moving) return stays;
  const asked = sought && things.find((t) => t.key === sought);
  if (asked && apart(me.at, asked) <= BESIDE) return asked;
  let best: Near | null = null;
  let least = BESIDE;
  for (const t of things) {
    const d = apart(me.at, t);
    if (d < least || (d === least && !best)) [best, least] = [t, d];
  }
  return best ?? stays;
}

/** `right` when the founder at `me` is nearer it than `left` and it is free floor: the side of a desk it walks to for whoever sits there. */
export function sideNearer({ left, right, me, floor }: { left: Spot; right: Spot; me: Spot | undefined; floor: Floor }): Spot | null {
  return me && freeAt(floor, right) && gap(me, right) < gap(me, left) ? right : null;
}

/** On a floor walked square by square, the square a walk to a spot stops on (founder.tsx go). */
export const squareOf =
  (g: { floor: Floor; tile?: number }) =>
  (at: Spot): Spot =>
    (g.tile && nearestTile(g.floor, g.tile, at)) || at;

type Placed = { person: Person; at: Spot; right?: Spot };

/** The things of an office drawn as `cast` to stand beside: each person at its desk and where it sits elsewhere (its chat), the papers on
 *  each desk (its tasks), the founder's desk (`desk`) and the team's board (`team`, its page); `people` the newest of them. `onto`: the
 *  square a walk to a spot stops on. */
export function thingsOf({
  cast,
  people,
  desk,
  onto = (at) => at,
  team,
}: {
  cast: { desks: Placed[]; spots: Placed[]; papers: Placed[]; mine?: { seat: Spot }; board?: { at: Spot } };
  people: Person[];
  desk: { opens: string; title: string };
  onto?: (at: Spot) => Spot;
  team?: { opens: string; title: string };
}): Near[] {
  const chat =
    (where: string) =>
    (s: Placed): Near => {
      const p = people.find((q) => q.key === s.person.key) ?? s.person;
      const right = s.right && onto(s.right);
      return { key: `${where}:${p.key}`, at: onto(s.at), right, opens: `chat:${p.key}`, title: p.name, person: p };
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
    ...(cast.board && team ? [{ key: 'board', at: onto(cast.board.at), ...team }] : []),
  ];
}
