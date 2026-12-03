// An office's room: a team office of rooms is its floor (plan.ts; planWide.ts in the shape whose picture comes nearest
// 4:3); the HQ's and a compact team office are one box (room.ts). The HQ's is shaped like a 4:3 screen, the people to a row whose room
// comes nearest, then floor added across or in depth until the picture is 4:3; a compact office gets no added floor, only the desks to a
// row and sofas to a row that leave the least bare floor nearest 4:3. Both are worked out from the size alone so spots stay put.
import { layoutOf } from '#src/town/layout.ts';
import type { House, Person } from '#src/town/model.ts';
import { planOf } from '#src/town/plan.ts';
import { planWide } from '#src/town/planWide.ts';
import { needOf, roomOf, type Room } from '#src/town/room.ts';
import { viewOf } from '#src/town/view.ts';

/** How a team's office is laid out: compact, one box; roomy, a floor of rooms; wide, its rooms in rows across. */
export type Density = 'compact' | 'roomy' | 'wide';
export const DENSITIES = ['compact', 'roomy', 'wide'] as const;
export const WORD: Record<Density, string> = { compact: 'Compact', roomy: 'Roomy', wide: 'Wide' };

/** How wide over how high an office's picture is drawn, or comes nearest. */
const ASPECT = 4 / 3;
/** A picture at least this wide over high is landscape. */
const LANDSCAPE = 1.1;
const COLS = [2, 3, 4, 5, 6, 7, 8];

const aspectOf = (room: Room) => {
  const v = viewOf(room);
  return v.w / v.h;
};
const off = (room: Room) => Math.abs(Math.log(aspectOf(room) / ASPECT));

/** The room for a house; the HQ's picture 4:3, with its free spot where one more person would stand once the room reshapes for them.
 *  The screens of `dark` stay dark (a team's; the HQ has none); `density` and the arrangement `layout` (layout.ts) are a team office's. */
export function fittedRoom({
  house,
  dark = new Set(),
  density,
  layout = 0,
}: {
  house: House;
  dark?: ReadonlySet<string>;
  density?: Density;
  layout?: number;
}): Room {
  if (!house.hq) {
    if (density === 'compact') return compact(house, dark);
    const l = layoutOf(layout);
    if (density === 'roomy') return planOf({ house, dark, layout: l });
    // Of the shapes it can take, the one whose picture comes nearest ASPECT, worked out with everyone resting so it stays put.
    const shapes = [1, 2, 3, 4, 5];
    const make = (h: House, s: number, dk: ReadonlySet<string> = new Set()) => planWide({ house: h, dark: dk, layout: l, rows: s });
    const base = resting(house);
    // Wider than high first: of those, the nearest; else the nearest of all.
    const seen = shapes.map((s) => ({ s, a: aspectOf(make(base, s)) }));
    const wide = seen.filter((x) => x.a >= LANDSCAPE);
    const near = (x: { a: number }) => Math.abs(Math.log(x.a / ASPECT));
    const best = (wide.length ? wide : seen).reduce((a, b) => (near(b) < near(a) ? b : a)).s;
    return make(house, best, dark);
  }
  const room = shaped(house);
  const next: Person = { key: '', name: '', activity: 'working', doing: null, queue: 0, cached: false };
  const spot = shaped({ ...house, people: [...house.people, next] }).places.find((p) => p.person === next);
  return spot ? { ...room, join: [spot.x, spot.z] } : room;
}

/** Everyone on the sofas, the most room a team can need: a shape from the team's size, not from who rests where right now. */
const resting = (house: House): House => ({
  ...house,
  lead: null,
  people: house.people.map((p) => ({ ...p, activity: 'resting', cached: false })),
});

/** Sofa pairs to a row a compact office may take, each with someone on it. */
const PAIRS = [1, 2, 3];
/** How much bare floor weighs against a picture off 4:3: the office is seen a part at a time, so floor counts more. */
const BARE = 2;
/** How much of a one-box room's floor nothing uses: what the shallower side lacks of the deeper's depth, and what is unused inside. */
function bare(house: House, cols: number, pairs: number) {
  const { left, right, open } = needOf(house, cols, pairs);
  const d = Math.max(left.deep, right.deep);
  return 1 - (left.across * left.deep + right.across * right.deep - open) / ((left.across + right.across) * d);
}

/** A compact office as it fills: of the desks to a row and sofa pairs to a row, the one with the least bare floor and a picture
 *  nearest 4:3, wider than high where it can be, with no floor added. */
function compact(house: House, dark: ReadonlySet<string>): Room {
  const base = resting(house);
  const pairs = PAIRS.filter((p) => p === 1 || base.people.length > 4 * (p - 1));
  const seen = pairs.flatMap((p) =>
    COLS.map((cols) => {
      const a = aspectOf(roomOf({ house: base, cols, fit: undefined, dark: undefined, pairs: p }));
      return { cols, pairs: p, a, score: Math.abs(Math.log(a / ASPECT)) + BARE * bare(base, cols, p) };
    }),
  );
  // Wider than high first, as the pane is.
  const wide = seen.filter((x) => x.a >= LANDSCAPE);
  const best = (wide.length ? wide : seen).reduce((a, b) => (b.score < a.score ? b : a));
  return roomOf({ house, cols: best.cols, fit: undefined, dark, pairs: best.pairs });
}

/** The HQ: the people to a row whose room comes nearest 4:3, then floor added until it is 4:3. */
function shaped(house: House): Room {
  const cols = COLS.reduce((a, b) => (off(roomOf({ house, cols: b })) < off(roomOf({ house, cols: a })) ? b : a));
  const fit = { w: 0, d: 0 };
  for (let k = 0, room = roomOf({ house, cols }); k < 4; k++, room = roomOf({ house, cols, fit })) {
    const a = aspectOf(room);
    fit.d = Math.max(fit.d, room.d);
    if (a < ASPECT) fit.w += room.w * (ASPECT / a - 1);
    else fit.d = room.d * (a / ASPECT);
  }
  return roomOf({ house, cols, fit });
}
