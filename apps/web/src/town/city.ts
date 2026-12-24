// The city's layout, in tiles (street.ts builds it in metres): a fountain square with a promenade, the HQ and the large buildings in a
// row across the back, the small houses in two groups round a campfire across the front. A house the founder has put somewhere
// (`Placed`) stays there; the others fill the places left. Each door gets a paved path to the nearest path (pathsOf).
import { HQ_WIDTH, layoutOf } from '#src/town/plans.ts';
import type { House } from '#src/town/model.ts';
import type { Activity } from '@handline/app-core/shared';

export const HQ = 'hq';
/** The building site's key among the buildings: no workspace has it. */
export const SITE = '+team';
/** What stands on the HQ's pavement: the mailbox (unread messages), the notice board (Tasks), the help post and the Settings post. */
export const SETTINGS = '+settings';
export const MAIL = '+mail';
export const BOARD = '+tasks';
export const HELP = '+help';

const WALL = 3; // two floors of windows over the ground floor
/** The depth of a large building and of a cottage, in tiles. */
export const BIG_DEPTH = 4;
const SMALL_DEPTH = 3;
/** A team of this many agents or more lives in a building, fewer in a cottage. */
export const BIG_TEAM = 6;
/** How steeply the city is seen (street.ts): a tile of depth is drawn about this much of a tile across. */
export const CITY_PITCH = (56 * Math.PI) / 180;
/** How steeply the camera looks down while the city is arranged: nearly straight down, so a lot's rectangle reads as one. */
export const ABOVE_PITCH = (82 * Math.PI) / 180;

/** A building as wide as its team: two floors of windows between its corner columns. */
export const widthFor = (people: number) => Math.min(7, Math.max(4, Math.ceil(people / 2) + 2));
export const seatsOf = (w: number) => 2 * (w - 2);

export type Turn = 0 | 1 | 2 | 3;
/** Where a house stands: the corner of its footprint, in tiles, and how it is turned (a quarter turn each, its door going south,
 *  west, north, east). */
export type HouseSpot = { x: number; y: number; turn: Turn };
export type Placed = Record<string, HouseSpot>;
/** `w` is the front's width and `d` the depth, in tiles; the footprint is `d` wide and `w` deep when turned a quarter. `h`: the building's
 *  height in tiles; `moved`: put there by the founder. */
export type Lot = {
  key: string;
  x: number;
  y: number;
  turn: Turn;
  w: number;
  d: number;
  h: number;
  seats: Activity[];
  empty: boolean;
  look: number;
  moved: boolean;
};
export type Area = { x: number; y: number; w: number; h: number };
export type City = {
  w: number;
  h: number;
  lots: Lot[];
  /** The building site, where a new team is added. */
  site: Area;
  /** The paving every door's path leads to: the pavement before the row, the strips inside the roads, the promenades, the footpaths. */
  spine: Area[];
  /** The fountains of the squares, which no house or path takes. */
  fountains: { x: number; y: number; r: number }[];
  fire: { x: number; y: number };
  /** The path from each door to the nearest path, as tile rectangles. */
  paths: Area[];
  /** The roads (plans.ts): street.ts draws them. */
  plan: Plan;
};
/** A rounded rectangle in tiles: its corner radius `r`. */
export type Round = Area & { r: number };
/** A ring road: the outer pavement's rounded rectangle, and how wide the pavement outside the road, the road and the pavement inside it are. */
export type Ring = Round & { outer: number; road: number; inner: number };
export type Plan = {
  kind: 'street' | 'ring' | 'eight';
  /** The road loops: one for a ring, two side by side for an eight. */
  rings: Ring[];
  /** The street: its road, and the pavement band round it. */
  street?: { road: Area; band: Area; extra?: { road: Area; band: Area }[] };
  /** Roundabouts: centre, the radius of the road's outer edge, and what stands on the island. */
  rounds: { x: number; y: number; r: number; island: 'fountain' | 'clock' }[];
  zebras: Area[];
  /** Pavement laid over the grass, drawn after the layers. */
  paved: Area[];
  promenades: Area[];
  /** The middle of each ring's fountain square. */
  squares: { x: number; y: number }[];
  /** Where the hamlets' campfires burn. */
  fires: { x: number; y: number }[];
  /** What a house may not stand on: the roads and their pavements. */
  keepOut: Area[];
  lamps: { x: number; y: number }[];
  /** The hedge along the city's bottom. */
  /** How many cars drive on the roads. */
  cars: number;
};

/** A small number that stays the same for a key, so a building keeps its looks. */
export const lookOf = (key: string) => [...key].reduce((n, ch) => (n * 31 + ch.charCodeAt(0)) >>> 0, 7);

type Shape = Pick<Lot, 'x' | 'y' | 'w' | 'd' | 'turn'>;

/** The tiles a house covers on the ground, as it is turned. */
export const footprint = ({ x, y, w, d, turn }: Shape): Area => (turn % 2 ? { x, y, w: d, h: w } : { x, y, w, h: d });

/** The same house turned a quarter more, about the middle of its footprint. */
export function turnedOn(lot: Shape): HouseSpot {
  const f = footprint(lot);
  const turn = ((lot.turn + 1) % 4) as Turn;
  const [nw, nh] = turn % 2 ? [lot.d, lot.w] : [lot.w, lot.d];
  return { x: Math.round(f.x + f.w / 2 - nw / 2), y: Math.round(f.y + f.h / 2 - nh / 2), turn };
}

const apart = (a: Area, b: Area, gap: number) =>
  a.x + a.w + gap <= b.x || b.x + b.w + gap <= a.x || a.y + a.h + gap <= b.y || b.y + b.h + gap <= a.y;

/** The tile the door opens onto: the first tile outside the footprint at its front's middle, and the way out of it. */
export function doorTile(lot: Shape): { x: number; y: number; dx: number; dy: number } {
  const f = footprint(lot);
  const [mx, my] = [Math.floor(f.x + f.w / 2), Math.floor(f.y + f.h / 2)];
  if (lot.turn === 0) return { x: mx, y: f.y + f.h, dx: 0, dy: 1 };
  if (lot.turn === 1) return { x: f.x - 1, y: my, dx: -1, dy: 0 };
  if (lot.turn === 2) return { x: mx, y: f.y - 1, dx: 0, dy: -1 };
  return { x: f.x + f.w, y: my, dx: 1, dy: 0 };
}

export type Item = { key: string; w: number; d: number; h: number; seats: Activity[]; empty: boolean };
export const itemOf = (h: House): Item => {
  const seats = (h.lead ? [h.lead, ...h.people.filter((p) => p !== h.lead)] : h.people).map((p) => p.activity);
  const big = seats.length >= BIG_TEAM;
  const look = lookOf(h.key);
  return {
    key: h.key,
    w: widthFor(seats.length),
    d: big ? BIG_DEPTH : SMALL_DEPTH,
    h: WALL + 2 + (look % 2),
    seats,
    empty: h.working === 0,
  };
};

/** Whether a house of this footprint may stand there: inside the lawn, off the paving and the fountain, a tile clear of every other. */
export function fits(city: Pick<City, 'w' | 'h' | 'spine' | 'fountains' | 'plan'>, rect: Area, others: Area[]): boolean {
  if (rect.x < 1 || rect.y < 1 || rect.x + rect.w > city.w - 1 || rect.y + rect.h > city.h - 1) return false;
  if (![...city.spine, ...city.plan.keepOut].every((s) => apart(rect, s, 0))) return false;
  for (const { x, y, r } of city.fountains) {
    const [nx, ny] = [Math.max(rect.x, Math.min(x, rect.x + rect.w)), Math.max(rect.y, Math.min(y, rect.y + rect.h))];
    if (Math.hypot(nx - x, ny - y) < r + 0.5) return false;
  }
  return others.every((o) => apart(rect, o, 1));
}

/** The HQ and the large buildings along the road's north side and the cottages on its lawn or in its hamlets (plans.ts), with each house the
 *  founder placed where it is put: a house not placed takes its place on the roads, or the first free one when that is taken. */
export function cityOf(houses: House[], placed: Placed = {}): City {
  const mine = houses.map(itemOf);
  const hq: Item = { key: HQ, w: HQ_WIDTH, d: BIG_DEPTH, h: 6, seats: [], empty: false };
  // The roads follow every house, put by hand or not, so one moved changes none of them.
  const working = houses.reduce((n, h) => n + h.working, 0);
  const { city: frame, spots } = layoutOf(mine, working);
  const city: City = { ...frame, lots: [], paths: [] };
  const made = (it: Item, spot: HouseSpot, { moved = false } = {}): Lot => ({
    key: it.key,
    ...spot,
    w: it.w,
    d: it.d,
    h: it.h,
    seats: it.seats,
    empty: it.empty,
    look: lookOf(it.key),
    moved,
  });
  const lots: Lot[] = [];
  const taken = () => [...lots.map(footprint), city.site];
  // The houses put by hand first, where they were put; one that no longer fits (the city came out smaller) goes back to the others.
  const homeless: Item[] = [];
  for (const it of mine) {
    const spot = placed[it.key];
    if (!spot) continue;
    const lot = made(it, spot, { moved: true });
    if (fits(city, footprint(lot), taken())) lots.push(lot);
    else homeless.push(it);
  }
  const put = (it: Item, spot: HouseSpot) => {
    const lot = made(it, spot);
    if (it.key === HQ || fits(city, footprint(lot), taken())) return void lots.push(lot);
    // Its place is taken: the first free place scanning from the top left.
    for (let y = 1; y < city.h; y++)
      for (let x = 1; x < city.w; x++) {
        const at = made(it, { x, y, turn: 0 });
        if (fits(city, footprint(at), taken())) return void lots.push(at);
      }
    lots.push(lot);
  };
  for (const it of [hq, ...mine]) if (!placed[it.key] || homeless.includes(it)) put(it, spots[it.key]);
  city.lots = lots;
  city.paths = pathsOf(city);
  return city;
}

/** Every tile the areas cover, as one number each. */
const KEY = 4096;
const tilesOf = (areas: Area[]) => {
  const tiles = new Set<number>();
  for (const a of areas)
    for (let y = Math.floor(a.y); y < Math.ceil(a.y + a.h); y++)
      for (let x = Math.floor(a.x); x < Math.ceil(a.x + a.w); x++) tiles.add(y * KEY + x);
  return tiles;
};
const DIRS = [
  [1, 0],
  [0, 1],
  [-1, 0],
  [0, -1],
];

/** From each door, the shortest path of tiles to the nearest paving that does not run through a house or the fountain, turning as little
 *  as it can; the doors' paths laid one after another, so a later door may join an earlier one's. */
export function pathsOf(city: Pick<City, 'w' | 'h' | 'lots' | 'site' | 'spine' | 'fountains'>): Area[] {
  const blocked = tilesOf([...city.lots.map(footprint), city.site]);
  for (const { x: fx, y: fy, r } of city.fountains)
    for (let y = 0; y < city.h; y++)
      for (let x = 0; x < city.w; x++) if (Math.hypot(x + 0.5 - fx, y + 0.5 - fy) < r) blocked.add(y * KEY + x);
  const paved = tilesOf(city.spine);
  const paths: Area[] = [];
  for (const lot of city.lots) {
    const door = doorTile(lot);
    const start = door.y * KEY + door.x;
    if (paved.has(start) || blocked.has(start)) continue;
    const first = DIRS.findIndex(([dx, dy]) => dx === door.dx && dy === door.dy);
    // Dijkstra over (tile, heading): a step costs 1, a turn 3.
    const best = new Map<number, number>([[start * 4 + first, 0]]);
    const from = new Map<number, number>();
    const queue: [number, number, number][] = [[0, start, first]];
    let goal = -1;
    while (queue.length) {
      queue.sort((a, b) => a[0] - b[0]);
      const [cost, tile, head] = queue.shift()!;
      if (best.get(tile * 4 + head) !== cost) continue;
      if (paved.has(tile)) {
        goal = tile * 4 + head;
        break;
      }
      for (const [k, [dx, dy]] of DIRS.entries()) {
        const [tx, ty] = [(tile % KEY) + dx, Math.floor(tile / KEY) + dy];
        if (tx < 0 || ty < 0 || tx >= city.w || ty >= city.h) continue;
        const next = ty * KEY + tx;
        if (blocked.has(next)) continue;
        const c = cost + 1 + (k === head ? 0 : 3);
        if (c < (best.get(next * 4 + k) ?? Infinity)) {
          best.set(next * 4 + k, c);
          from.set(next * 4 + k, tile * 4 + head);
          queue.push([c, next, k]);
        }
      }
    }
    if (goal < 0) continue;
    for (let at = goal; ; at = from.get(at)!) {
      const t = Math.floor(at / 4);
      if (!paved.has(t)) {
        paved.add(t);
        paths.push({ x: t % KEY, y: Math.floor(t / KEY), w: 1, h: 1 });
      }
      if (at === start * 4 + first) break;
    }
  }
  return paths;
}

/** The tiles the paving covers: the spine and every path. */
export const pavedSet = (city: Pick<City, 'spine' | 'paths'>) => tilesOf([...city.spine, ...city.paths]);
