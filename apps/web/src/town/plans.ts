// The roads, by how many large buildings the city has (the HQ counts): one straight street, and from four large buildings on square blocks
// with straight cross streets. Every road runs out through the lawn to the forest. Every position is in tiles.
import { BIG_DEPTH, HQ, type Area, type City, type HouseSpot, type Item, type Plan, type Ring } from '#src/town/city.ts';

export const HQ_WIDTH = 6;
export const SITE_WIDTH = 4;
const SMALL = 3;
/** The pavement outside a ring's road, the road, and the pavement inside it; together they are how far its lawn is from its edge. */
const [OUTER, ROAD, INNER] = [2, 3, 1];
const BAND = OUTER + ROAD + INNER;
const CORNER = 7;
const TOP = 6;
/** A ring tall enough for a second row of cottages below its promenade, or a shorter one when they all fit in a single row. */
const [RING_TALL, RING_SHORT] = [27, 22];
/** The most cottages a short ring holds, in its one row. */
const SHORT_MOST = 6;

/** Where a ring's lawn puts its promenade, its rows of cottages and the building site: a tall ring has a row above the promenade and one
 *  below it, where the site stands; a short one has a single row above it, the site in the row's middle. */
function lawnOf(r: Ring) {
  const top = r.y + BAND + 1;
  if (r.h === RING_SHORT) return { promenade: r.y + 12, rows: [top, top], site: top, path: { y: top + SMALL, h: 2 } };
  return {
    promenade: Math.floor(r.y + r.h / 2 - 1.5),
    rows: [Math.floor(r.y + r.h / 2 - 1.5) - 5, r.y + r.h - 10],
    site: r.y + r.h - 10,
    path: { y: r.y + r.h - BAND - 1, h: 1 },
  };
}
const BACK_ROW = 2;
const FOUNTAIN_R = 2.6;
const ROUND_R = 5;
const MARGIN = 4;
/** Where two rings' roads meet: each ring's road runs this far in from its edge. */
const SHARED = 2 * (OUTER + ROAD / 2);

export type Layout = { city: Omit<City, 'lots' | 'paths'>; spots: Record<string, HouseSpot> };

const widthOf = (key: string, big: Item[]) => (key === HQ ? HQ_WIDTH : big.find((b) => b.key === key)!.w);

/** The large buildings along the back from the HQ outward, as offsets from the HQ's left side: the HQ at 0, half of them to its left. */
function rowOf(big: Item[]) {
  const spots: [string, number][] = [[HQ, 0]];
  const left = Math.ceil(big.length / 2);
  let x = -2;
  for (const it of big.slice(0, left)) {
    x -= it.w;
    spots.push([it.key, x]);
    x -= 1;
  }
  const min = left ? x + 1 : 0;
  x = HQ_WIDTH + 6;
  for (const it of big.slice(left)) {
    spots.push([it.key, x]);
    x += it.w + 1;
  }
  return { spots, min, span: (big.length > left ? x - 1 : HQ_WIDTH) - min };
}

/** Where the row stands once its left is at `left`: the spots, a crossing at each door and a lamp beside each building. */
function rowAt({ big, row, left, crossing }: { big: Item[]; row: ReturnType<typeof rowOf>; left: number; crossing: number }) {
  const spots: Record<string, HouseSpot> = {};
  const zebras: Area[] = [];
  const lamps: { x: number; y: number }[] = [];
  for (const [key, at] of row.spots) {
    const x = left + at - row.min;
    spots[key] = { x, y: BACK_ROW, turn: 0 };
    zebras.push({ x: Math.floor(x + widthOf(key, big) / 2) - 1, y: crossing, w: 2, h: ROAD });
    lamps.push({ x: key === HQ ? x - 0.5 : x + widthOf(key, big) + 0.5, y: TOP + 1.5 });
  }
  return { spots, zebras, lamps };
}

/** Where `items` stand in a ring's lawn, one after another above and below its promenade and on each side of its middle, or null when
 *  they do not fit across. */
function cottagesIn(ring: Ring, items: Item[]): [string, HouseSpot][] | null {
  const mid = Math.floor(ring.x + ring.w / 2);
  const { rows } = lawnOf(ring);
  const [lo, hi] = [ring.x + BAND + 2, ring.x + ring.w - BAND - 2];
  // Four lanes, above and below the promenade on each side of its middle; each lane's cottages are spread evenly along it.
  const lanes = [0, 1, 2, 3].map((lane) => items.filter((_, i) => i % (ring.h === RING_SHORT ? 2 : 4) === lane));
  const out: [string, HouseSpot][] = [];
  for (const [lane, mine] of lanes.entries()) {
    const [from, to] = lane % 2 ? [mid + 3, hi] : [lo, mid - 3];
    const gap = (to - from - mine.reduce((n, it) => n + it.w, 0)) / (mine.length + 1);
    if (gap < 1) return null;
    let x = from + gap;
    for (const it of mine) {
      out.push([it.key, { x: Math.round(x), y: rows[lane < 2 ? 0 : 1], turn: 0 }]);
      x += it.w + gap;
    }
  }
  return out;
}

/** The ring at `x`, at least `width` across and wide enough for `items` to stand in it. */
function ringFor(at: { x: number; width: number; height: number }, items: Item[]) {
  const { x, width, height } = at;
  for (let w = width; ; w += 2) {
    const ring: Ring = { x, y: TOP, w, h: height, r: CORNER, outer: OUTER, road: ROAD, inner: INNER };
    const spots = cottagesIn(ring, items);
    if (spots || w > 400) return { ring, spots: spots ?? [] };
  }
}

/** The paving a ring's paths lead to (the pavement in front of the row, the strips inside the road, the promenade, the way to the
 *  site), and what is laid over its lawn. */
function pavingOf(r: Ring) {
  const mid = Math.floor(r.x + r.w / 2);
  const side = r.w - 2 * (BAND + 1);
  const promenade = { x: r.x + BAND + 1, y: lawnOf(r).promenade, w: side, h: 2 };
  const site = { x: mid - 2, w: 4, ...lawnOf(r).path };
  const strips: Area[] = [
    { x: r.x + BAND + 1, y: r.y, w: side, h: OUTER },
    { x: r.x + BAND + 1, y: r.y + OUTER + ROAD, w: side, h: 1 },
    { x: r.x + BAND + 1, y: r.y + r.h - BAND, w: side, h: 1 },
    { x: r.x + BAND, y: r.y + BAND + 1, w: 1, h: r.h - 2 * BAND - 1 },
    { x: r.x + r.w - BAND - 1, y: r.y + BAND + 1, w: 1, h: r.h - 2 * BAND - 1 },
  ];
  return { mid, promenade, strips, laid: [promenade, site] };
}

const keepOutOf = (r: Ring): Area[] => [
  { x: r.x, y: r.y, w: r.w, h: BAND },
  { x: r.x, y: r.y + r.h - BAND, w: r.w, h: BAND },
  { x: r.x, y: r.y, w: BAND, h: r.h },
  { x: r.x + r.w - BAND, y: r.y, w: BAND, h: r.h },
];

/** One ring, or two sharing a straight. */
function ringsLayout(big: Item[], small: Item[], count: 1 | 2): Layout {
  const row = rowOf(big);
  const total = Math.max(row.span + 2 * (BAND + 1) + 2, 36 * count);
  const per = Math.ceil((total + (count - 1) * SHARED) / count);
  const items = count === 1 ? [small] : [small.filter((_, i) => i % 2 === 0), small.filter((_, i) => i % 2)];
  const height = items.some((mine) => mine.length > SHORT_MOST) ? RING_TALL : RING_SHORT;
  const made: ReturnType<typeof ringFor>[] = [];
  let x = MARGIN;
  for (const mine of items) {
    made.push(ringFor({ x, width: per, height }, mine));
    x = made[made.length - 1].ring.x + made[made.length - 1].ring.w - SHARED;
  }
  const rings = made.map((m) => m.ring);
  const right = rings[rings.length - 1].x + rings[rings.length - 1].w;
  const { spots, zebras, lamps } = rowAt({ big, row, left: MARGIN + Math.floor((right - MARGIN - row.span) / 2), crossing: TOP + OUTER });
  for (const m of made) for (const [key, at] of m.spots) spots[key] = at;
  const pavings = rings.map(pavingOf);
  const bottom = rings[0].y + rings[0].h;
  for (const r of rings)
    for (let lx = r.x + 10; lx < r.x + r.w - 8; lx += 12) lamps.push({ x: lx, y: r.y + BAND + 0.3 }, { x: lx, y: bottom - BAND + 0.3 });
  const squares = pavings.map((p) => ({ x: p.mid, y: p.promenade.y + 1 }));
  const W = right + MARGIN;
  const r0 = rings[0];
  const P = 1.5;
  const hr = (y: number) => ({ road: { x: -12, y, w: W + 24, h: ROAD }, band: { x: -12, y: y - P, w: W + 24, h: ROAD + 2 * P } });
  const top = { road: hr(r0.y + OUTER).road, band: { x: -12, y: r0.y, w: W + 24, h: OUTER + ROAD + P } };
  const low = hr(r0.y + r0.h - OUTER - ROAD);
  const cross: { road: Area; band: Area }[] = [];
  const xs = [r0.x + OUTER, ...rings.map((r) => r.x + r.w - OUTER - ROAD)];
  for (const x of xs)
    cross.push({
      road: { x, y: r0.y + OUTER, w: ROAD, h: r0.h - 2 * OUTER },
      band: { x: x - P, y: r0.y + OUTER, w: ROAD + 2 * P, h: r0.h - 2 * OUTER },
    });
  const plan: Plan = {
    kind: 'street',
    street: { ...top, extra: [low, ...cross] },
    rings: [],
    rounds: [],
    zebras,
    paved: pavings.flatMap((p) => p.laid),
    promenades: pavings.map((p) => p.promenade),
    squares,
    fires: [],
    keepOut: rings.flatMap(keepOutOf),
    lamps,
    cars: 0,
  };
  const spine = [...pavings.flatMap((p) => [...p.strips, ...p.laid]), ...zebras];
  const mid = pavings[0].mid;
  return {
    spots,
    city: {
      w: right + MARGIN,
      h: bottom + 5,
      site: { x: mid - SITE_WIDTH / 2, y: lawnOf(rings[0]).site, w: SITE_WIDTH, h: SMALL },
      spine,
      fountains: squares.map((s) => ({ ...s, r: FOUNTAIN_R })),
      fire: { x: -9, y: -9 },
      plan,
    },
  };
}

/** Where a hamlet's `items` stand: in a row facing south onto a walkway, half of them on each side of the footpath down from its crossing at
 *  `hx`, the west ones outward from it first. Null is the building site's place. */
function hamletRow(items: (Item | null)[], hx: number) {
  const slots: { it: Item | null; x: number; w: number }[] = [];
  const edge = [hx - 3, hx + 3];
  for (const [i, it] of items.entries()) {
    const w = it?.w ?? SITE_WIDTH;
    const x = i % 2 ? edge[1] : edge[0] - w;
    edge[i % 2] = i % 2 ? x + w + 1 : x - 1;
    slots.push({ it, x, w });
  }
  return { slots, from: edge[0] + 1, to: edge[1] - 1 };
}

/** Up to three large buildings: a street with a roundabout at each end, the cottages in hamlets below it, four to a walkway. */
function streetLayout(big: Item[], small: Item[]): Layout {
  const row = rowOf(big);
  const items: (Item | null)[] = [...small, null];
  const hamlets = Array.from({ length: Math.ceil(items.length / 4) }, (_, k) => items.slice(k * 4, k * 4 + 4));
  const west = 7;
  const clear = ROUND_R + 1;
  // Each hamlet takes the width of its row; the next stands clear of it.
  let hx = west + clear;
  const centres = hamlets.map((mine) => {
    const half = Math.ceil(mine.reduce((n, it) => n + (it?.w ?? SITE_WIDTH) + 1, 0) / 2) + 3;
    const at = hx + half;
    hx = at + half + 1;
    return at;
  });
  const east = Math.max(west + 2 * clear + row.span, hx + clear);
  const { spots, lamps } = rowAt({ big, row, left: west - 3, crossing: 8 });
  const W = east + 7;
  const road = { x: -12, y: 8, w: W + 24, h: ROAD };
  const band = { x: -12, y: TOP, w: W + 24, h: 6 };
  const zebras = centres.map((cx) => ({ x: cx - 1, y: 8, w: 2, h: ROAD }));
  const spine: Area[] = [{ x: 0, y: TOP, w: W, h: 2 }, { x: 0, y: 11, w: W, h: 1 }, ...zebras];
  const paved: Area[] = [];
  const fires: { x: number; y: number }[] = [];
  let site: Area = { x: -20, y: -20, w: SITE_WIDTH, h: SMALL };
  hamlets.forEach((mine, k) => {
    const cx = centres[k];
    const { slots, from, to } = hamletRow(mine, cx);
    paved.push({ x: cx - 1, y: 12, w: 2, h: 5 }, { x: from, y: 17, w: to - from + 1, h: 2 }, { x: cx - 2, y: 19, w: 4, h: 3 });
    fires.push({ x: cx, y: 20.5 });
    for (const { it, x, w } of slots) {
      if (it) spots[it.key] = { x, y: 14, turn: 0 };
      else site = { x, y: 14, w, h: SMALL };
    }
  });
  const sq = { x: east + 1, y: 14 };
  paved.push({ x: sq.x - 5, y: 12, w: 10, h: 6 });
  const bottom = 22;
  spine.push(...paved);
  for (let lx = 6; lx < sq.x - 7; lx += 10) lamps.push({ x: lx, y: 11.5 });
  const rounds: Plan['rounds'] = [];
  const plan: Plan = {
    kind: 'street',
    rings: [],
    street: { road, band },
    rounds,
    zebras,
    paved,
    promenades: [],
    squares: [sq],
    fires,
    keepOut: [band],
    lamps,
    cars: 0,
  };
  return { spots, city: { w: W, h: bottom + 7, site, spine, fountains: [{ ...sq, r: FOUNTAIN_R }], fire: { x: -9, y: -9 }, plan } };
}

/** The roads for these houses and where each of theirs stands on them; `working` is how many agents are at work, as many as there are cars. */
export function layoutOf(items: Item[], working: number): Layout {
  const big = items.filter((i) => i.d === BIG_DEPTH);
  const small = items.filter((i) => i.d !== BIG_DEPTH);
  const count = big.length + 1;
  const layout = count <= 3 ? streetLayout(big, small) : ringsLayout(big, small, count <= 8 ? 1 : 2);
  layout.city.plan.cars = Math.min(9, Math.max(3, working));
  return layout;
}
