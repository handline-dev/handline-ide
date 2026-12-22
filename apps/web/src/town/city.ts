// The city's layout, in tiles (street.ts builds it in metres): a grid of block strips and roads. By the HQ lies its square; then a
// building per workspace on a lot of its own, a window per agent, lead first; then the building site. The rest is park.
import type { House } from '#src/town/model.ts';
import type { Activity } from '@handline/app-core/shared';

export const HQ = 'hq';
/** The building site's key among the buildings: no workspace has it. */
export const SITE = '+team';
/** The HQ's square, a park beside it: no workspace has this key. */
const SQUARE = '+square';
/** What stands on the HQ's pavement and its square's: the mailbox (unread messages), the notice board (Tasks), the help post and the
 *  Settings post. */
export const SETTINGS = '+settings';
export const MAIL = '+mail';
export const BOARD = '+tasks';
export const HELP = '+help';

// A strip from the top, in tiles: pavement behind the buildings, the buildings, pavement in front, the road. The pavement behind is as
// deep as the tallest building hides, seen as low as the city is (street.ts), so the road behind each row shows whole.
export const BACK = 4;
export const BUILD = 6;
const FRONT = 2;
export const ROAD = 3;
const STRIP = BACK + BUILD + FRONT + ROAD;
/** A building's lot, as wide as the widest building: one grows or shrinks with its team inside its own lot, moving no other. */
export const LOT = 7;
const PER_BLOCK = 3;
const LOTS = LOT * PER_BLOCK; // a block's width for buildings
/** Blocks to a strip, the same in any window, so no building moves when the window changes shape. */
const COLS = 3;
const SPAN = ROAD + 1 + LOTS + 1; // an avenue, then a block with pavement each side
const WALL = 3; // two floors of windows over the ground floor
const HQ_WIDTH = 6;
const SITE_WIDTH = 4;
/** How steeply the city is seen (street.ts): a tile of depth is drawn about this much of a tile across. */
export const CITY_PITCH = (56 * Math.PI) / 180;
/** How steeply the camera looks down while the city is arranged: nearly straight down, so a lot's rectangle reads as one. */
export const ABOVE_PITCH = (82 * Math.PI) / 180;

/** A building as wide as its team: two floors of windows between its corner columns. */
export const widthFor = (people: number) => Math.min(LOT, Math.max(4, Math.ceil(people / 2) + 2));
export const seatsOf = (w: number) => 2 * (w - 2);

export type Lot = { key: string; x: number; y: number; w: number; h: number; seats: Activity[]; empty: boolean; look: number };
type Area = { x: number; y: number; w: number; h: number };
/** `site`: the building site, a lot with nothing built on it yet; `square`: the HQ's square, one of the parks, its front kept clear for
 *  the HQ's posts. */
export type City = {
  w: number;
  h: number;
  lots: Lot[];
  site: Area;
  square: Area;
  parks: Area[];
  blocks: Area[];
  roads: number[];
  avenues: number[];
};

/** A small number that stays the same for a key, so a building keeps its looks. */
const lookOf = (key: string) => [...key].reduce((n, ch) => (n * 31 + ch.charCodeAt(0)) >>> 0, 7);

const sizeOf = (cols: number, strips: number) => [cols * SPAN + ROAD, strips * STRIP];

/** The HQ and its square, then every workspace in the person's order, then the building site: a lot each, three to a block and three
 *  blocks to a strip. A building keeps its lot while its team changes and the window resizes; only a workspace added, removed or moved
 *  moves the lots after it. What a building leaves of its lot, when two tiles or more, is park; the square is its whole lot. */
export function cityOf(houses: House[]): City {
  const items = [
    { key: HQ, w: HQ_WIDTH, seats: [] as Activity[], empty: false },
    { key: SQUARE, w: LOT, seats: [] as Activity[], empty: true },
    ...houses.map((h) => {
      const seats = (h.lead ? [h.lead, ...h.people.filter((p) => p !== h.lead)] : h.people).map((p) => p.activity);
      return { key: h.key, w: widthFor(seats.length), seats, empty: h.working === 0 };
    }),
    { key: SITE, w: SITE_WIDTH, seats: [] as Activity[], empty: true },
  ];
  const groups = Math.ceil(items.length / PER_BLOCK);
  const cols = Math.min(COLS, groups);
  const [w, h] = sizeOf(cols, Math.ceil(groups / cols));

  const lots: Lot[] = [];
  let site: Area = { x: 0, y: 0, w: SITE_WIDTH, h: BUILD };
  let square: Area = { x: 0, y: 0, w: LOT, h: BUILD };
  const parks: Area[] = [];
  const blocks: Area[] = [];
  for (let s = 0; s * STRIP < h; s++)
    for (let c = 0; c < cols; c++) {
      const x0 = c * SPAN + ROAD + 1;
      const y0 = s * STRIP;
      blocks.push({ x: x0 - 1, y: y0, w: LOTS + 2, h: BACK + BUILD + FRONT });
      const park = (from: number, to: number) => {
        if (to - from >= 2) parks.push({ x: from, y: y0 + BACK, w: to - from, h: BUILD });
      };
      const first = (s * cols + c) * PER_BLOCK;
      let free = x0;
      for (const [k, it] of items.slice(first, first + PER_BLOCK).entries()) {
        const x = x0 + k * LOT;
        park(free, x);
        const look = lookOf(it.key);
        const height = it.key === HQ ? BUILD : WALL + 2 + (look % 2);
        if (it.key === SITE) site = { x, y: y0 + BACK, w: it.w, h: BUILD };
        else if (it.key === SQUARE) parks.push((square = { x, y: y0 + BACK, w: it.w, h: BUILD }));
        else lots.push({ ...it, x, y: y0 + BACK + BUILD - height, h: height, look });
        free = x + it.w;
      }
      park(free, x0 + LOTS);
    }
  const roads = Array.from({ length: Math.ceil(h / STRIP) }, (_, s) => s * STRIP + BACK + BUILD + FRONT);
  const avenues = Array.from({ length: cols + 1 }, (_, c) => c * SPAN);
  return { w, h, lots, site, square, parks, blocks, roads, avenues };
}
