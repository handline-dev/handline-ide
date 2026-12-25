// Where the founder can walk, in an office (metres) or the city (tiles): the ground as a grid of small cells, blocked where something
// stands (with room for the body), the shortest way to a clicked spot, and a step for held keys that slides along what it meets.

/** A footprint on the ground. */
export type Rect = { x0: number; z0: number; x1: number; z1: number };
/** Whether the straight way from `a` to `b` goes through `r`. */
export function through(r: Rect, a: Spot, b: Spot): boolean {
  let [enter, leave] = [0, 1];
  for (const [at, by, low, high] of [
    [a[0], b[0] - a[0], r.x0, r.x1],
    [a[1], b[1] - a[1], r.z0, r.z1],
  ]) {
    if (!by && (at <= low || at >= high)) return false;
    if (!by) continue;
    const ends = [(low - at) / by, (high - at) / by];
    enter = Math.max(enter, Math.min(...ends));
    leave = Math.min(leave, Math.max(...ends));
  }
  return enter < leave;
}
/** `shut`: for each square, whether a wall runs along its right and its bottom edge (two flags), which nobody walks across: all along
 *  (WALL), or by a wall ending on it, open past its end toward the square before (BEFORE) or after (AFTER), as beside a doorway centred on
 *  a square. `walls`: an office's walls themselves, for a step off the squares, up from a seat or down into one. */
export type Floor = { cols: number; rows: number; cell: number; free: Uint8Array; shut?: Uint8Array; walls?: Rect[] };
/** Whether a square is on the floor's grid. */
export const onFloor = (f: Floor, c: number, r: number) => c >= 0 && r >= 0 && c < f.cols && r < f.rows;
export type Spot = [number, number];
const [WALL, BEFORE, AFTER] = [1, 2, 3];

/** `cell`: the grid's step; `body`: how far the body keeps from anything; `top`: what is blocked along the top edge (an office's
 *  baseboard). The defaults are an office's, in metres. */
export type Grid = { cell: number; body: number; top: number };
const OFFICE: Grid = { cell: 0.05, body: 0.12, top: 0.12 };

export function floorOf({
  w,
  d,
  solid,
  cell = OFFICE.cell,
  body = OFFICE.body,
  top = OFFICE.top,
}: { w: number; d: number; solid: readonly Rect[] } & Partial<Grid>): Floor {
  const [cols, rows] = [Math.ceil(w / cell), Math.ceil(d / cell)];
  const free = new Uint8Array(cols * rows);
  for (let r = 0; r < rows; r++) {
    const z = (r + 0.5) * cell;
    if (z <= top + body || z >= d - body) continue;
    for (let c = 0; c < cols; c++) {
      const x = (c + 0.5) * cell;
      free[r * cols + c] = x > body && x < w - body ? 1 : 0;
    }
  }
  // Each footprint, grown by the body, blocks the cells whose middles it covers.
  for (const s of solid) {
    const [c0, c1] = [Math.max(0, Math.ceil((s.x0 - body) / cell - 0.5)), Math.min(cols - 1, Math.floor((s.x1 + body) / cell - 0.5))];
    const [r0, r1] = [Math.max(0, Math.ceil((s.z0 - body) / cell - 0.5)), Math.min(rows - 1, Math.floor((s.z1 + body) / cell - 0.5))];
    for (let r = r0; r <= r1; r++) free.fill(0, r * cols + c0, r * cols + c1 + 1);
  }
  return { cols, rows, cell, free };
}

/** How much of a square has to be covered before it is taken: a wall along its edge is not, a desk over it or a desk chair's seat across
 *  two squares is. */
const TAKEN = 0.2;

/** An office's floor as whole squares `tile` wide, on a grid from the room's corner: each square free or taken, taken where what stands
 *  on the floor (or the room's edge) covers a quarter of it. */
export function squaresOf({ w, d, solid, tile }: { w: number; d: number; solid: readonly Rect[]; tile: number }): Floor {
  const [cols, rows] = [Math.ceil(w / tile - 1e-6), Math.ceil(d / tile - 1e-6)];
  const covered = new Float64Array(cols * rows);
  const cover = ({ x0, z0, x1, z1 }: Rect) => {
    for (let r = Math.max(0, Math.floor(z0 / tile)); r < Math.min(rows, Math.ceil(z1 / tile)); r++)
      for (let c = Math.max(0, Math.floor(x0 / tile)); c < Math.min(cols, Math.ceil(x1 / tile)); c++) {
        const across = Math.min(x1, (c + 1) * tile) - Math.max(x0, c * tile);
        const deep = Math.min(z1, (r + 1) * tile) - Math.max(z0, r * tile);
        if (across > 0 && deep > 0) covered[r * cols + c] += across * deep;
      }
  };
  solid.forEach(cover);
  // A square the room ends inside is partly not floor.
  cover({ x0: w, z0: 0, x1: cols * tile, z1: rows * tile });
  cover({ x0: 0, z0: d, x1: w, z1: rows * tile });
  const free = Uint8Array.from(covered, (a) => (a < TAKEN * tile * tile ? 1 : 0));
  // What stands across an edge between two squares, along half a square of it or more, shuts it: a wall on the squares' edge. A wall
  // ending at a square's middle (a doorway centred on a square) covers exactly half, which rounding must not open, or the body walking
  // through that square's middle is half inside the wall.
  const shut = new Uint8Array(cols * rows * 2);
  const shutBy = (edge: number, [a0, a1]: [number, number], k: number) => {
    if (Math.min(a1, (k + 1) * tile) - Math.max(a0, k * tile) < tile / 2 - 1e-6) return;
    const by = a0 >= (k + 0.25) * tile ? BEFORE : a1 <= (k + 0.75) * tile ? AFTER : WALL;
    shut[edge] = !shut[edge] || shut[edge] === by ? by : WALL;
  };
  for (const { x0, z0, x1, z1 } of solid) {
    for (let c = Math.max(1, Math.ceil(x0 / tile)); c < Math.min(cols, Math.ceil(x1 / tile)); c++)
      for (let r = Math.max(0, Math.floor(z0 / tile)); r < Math.min(rows, Math.ceil(z1 / tile)); r++)
        shutBy((r * cols + c - 1) * 2, [z0, z1], r);
    for (let r = Math.max(1, Math.ceil(z0 / tile)); r < Math.min(rows, Math.ceil(z1 / tile)); r++)
      for (let c = Math.max(0, Math.floor(x0 / tile)); c < Math.min(cols, Math.ceil(x1 / tile)); c++)
        shutBy(((r - 1) * cols + c) * 2 + 1, [x0, x1], c);
  }
  return { cols, rows, cell: tile, free, shut };
}

/** Whether one walks the same on both floors. */
export const sameFloor = (a: Floor, b: Floor) =>
  a === b ||
  (a.cols === b.cols && a.rows === b.rows && a.free.every((v, i) => v === b.free[i]) && (a.shut ?? []).every((v, i) => v === b.shut?.[i]));

const cellOf = (f: Floor, [x, z]: Spot): [number, number] => [
  Math.min(f.cols - 1, Math.max(0, Math.floor(x / f.cell))),
  Math.min(f.rows - 1, Math.max(0, Math.floor(z / f.cell))),
];
const centreOf = (f: Floor, c: number, r: number): Spot => [(c + 0.5) * f.cell, (r + 0.5) * f.cell];
export const freeAt = (f: Floor, at: Spot) => {
  const [c, r] = cellOf(f, at);
  return f.free[r * f.cols + c] === 1;
};

/** The free cell nearest to `at`, searched outwards ring by ring; `at` itself when free. */
export function nearestFree(f: Floor, at: Spot): Spot | null {
  const [c0, r0] = cellOf(f, at);
  for (let k = 0; k < Math.max(f.cols, f.rows); k++) {
    let best: [number, number, number] | null = null;
    for (let r = r0 - k; r <= r0 + k; r++) {
      for (let c = c0 - k; c <= c0 + k; c++) {
        if (Math.max(Math.abs(r - r0), Math.abs(c - c0)) !== k || !onFloor(f, c, r)) continue;
        if (!f.free[r * f.cols + c]) continue;
        const d = (c - c0) ** 2 + (r - r0) ** 2;
        if (!best || d < best[2]) best = [c, r, d];
      }
    }
    if (best) return k === 0 ? at : centreOf(f, best[0], best[1]);
  }
  return null;
}

/** Whether a straight walk from a to b stays on free cells. */
function clear(f: Floor, a: Spot, b: Spot): boolean {
  const n = Math.ceil(Math.hypot(b[0] - a[0], b[1] - a[1]) / (f.cell / 5));
  for (let i = 1; i <= n; i++) if (!freeAt(f, [a[0] + ((b[0] - a[0]) * i) / n, a[1] + ((b[1] - a[1]) * i) / n])) return false;
  return true;
}

const STEPS = [
  [1, 0],
  [-1, 0],
  [0, 1],
  [0, -1],
  [1, 1],
  [1, -1],
  [-1, 1],
  [-1, -1],
] as const;

/** A binary min-heap of cells by their guessed cost. */
function heap() {
  const ids: number[] = [];
  const keys: number[] = [];
  const swap = (a: number, b: number) => {
    [ids[a], ids[b]] = [ids[b], ids[a]];
    [keys[a], keys[b]] = [keys[b], keys[a]];
  };
  return {
    size: () => ids.length,
    push: (id: number, key: number) => {
      ids.push(id);
      keys.push(key);
      for (let i = ids.length - 1; i > 0;) {
        const up = (i - 1) >> 1;
        if (keys[up] <= keys[i]) break;
        swap(i, up);
        i = up;
      }
    },
    pop: (): number => {
      const top = ids[0];
      const last = ids.length - 1;
      swap(0, last);
      ids.pop();
      keys.pop();
      for (let i = 0; ;) {
        const [l, r] = [2 * i + 1, 2 * i + 2];
        let m = i;
        if (l < ids.length && keys[l] < keys[m]) m = l;
        if (r < ids.length && keys[r] < keys[m]) m = r;
        if (m === i) break;
        swap(i, m);
        i = m;
      }
      return top;
    },
  };
}

/** The turns of the shortest walk from `from` to `to` (A* over the cells, then cut to the corners it cannot see past); null when none. */
export function pathTo(f: Floor, from: Spot, to: Spot): Spot[] | null {
  const goal = nearestFree(f, to);
  if (!goal) return null;
  const [sc, sr] = cellOf(f, from);
  const [gc, gr] = cellOf(f, goal);
  const n = f.cols * f.rows;
  const cost = new Float32Array(n).fill(Infinity);
  const prev = new Int32Array(n).fill(-1);
  const done = new Uint8Array(n);
  const target = gr * f.cols + gc;
  const guess = (i: number) => cost[i] + Math.hypot((i % f.cols) - gc, Math.floor(i / f.cols) - gr);
  const open = heap();
  cost[sr * f.cols + sc] = 0;
  open.push(sr * f.cols + sc, guess(sr * f.cols + sc));
  while (open.size()) {
    const i = open.pop();
    if (done[i]) continue; // a cell is pushed again when a cheaper way to it turns up; the older entry is stale
    done[i] = 1;
    if (i === target) break;
    const [c, r] = [i % f.cols, Math.floor(i / f.cols)];
    for (const [dc, dr] of STEPS) {
      const [c2, r2] = [c + dc, r + dr];
      if (c2 < 0 || r2 < 0 || c2 >= f.cols || r2 >= f.rows) continue;
      const j = r2 * f.cols + c2;
      // A diagonal step needs both cells beside it free, so it never cuts a corner.
      if (done[j] || !f.free[j] || (dc && dr && (!f.free[r * f.cols + c2] || !f.free[r2 * f.cols + c]))) continue;
      const g = cost[i] + (dc && dr ? Math.SQRT2 : 1);
      if (g >= cost[j]) continue;
      cost[j] = g;
      prev[j] = i;
      open.push(j, guess(j));
    }
  }
  if (cost[target] === Infinity) return null;
  const cells: Spot[] = [];
  for (let i = target; i !== -1; i = prev[i]) {
    const row = Math.floor(i / f.cols);
    cells.unshift(centreOf(f, i % f.cols, row));
  }
  cells[cells.length - 1] = goal;
  const turns: Spot[] = [];
  let at = from;
  for (let i = 1; i < cells.length; i++) {
    if (i === cells.length - 1 || !clear(f, at, cells[i + 1])) {
      turns.push(cells[i]);
      at = cells[i];
    }
  }
  return turns;
}

/** How many times a walk's speed a run is. */
const RUN = 2;
/** How far held keys take the founder in `dt` seconds at a walk of `speed`, twice as far running. */
export const reach = (speed: number, dt: number, { running }: { running: boolean }) => speed * dt * (running ? RUN : 1);

/** The speed that takes a walk of `far` metres in at most `within` seconds: `speed` itself while it is short enough to take longer, so a
 *  far walk, in the city or a house, races there. */
export const rushSpeed = (far: number, speed: number, within: number) => Math.max(speed, far / within);

/** The length of the way from `from` through `path`. */
export function lengthOf(from: Spot, path: readonly Spot[]): number {
  let [far, at] = [0, from];
  for (const p of path) [far, at] = [far + Math.hypot(p[0] - at[0], p[1] - at[1]), p];
  return far;
}

/** One step of `dist` metres along (dx, dz) from `at`; blocked one way, it slides along the other. */
export function step({ floor: f, at, dir: [dx, dz], dist }: { floor: Floor; at: Spot; dir: Spot; dist: number }): Spot {
  const len = Math.hypot(dx, dz) || 1;
  const [mx, mz] = [(dx / len) * dist, (dz / len) * dist];
  for (const next of [
    [at[0] + mx, at[1] + mz],
    [at[0] + mx, at[1]],
    [at[0], at[1] + mz],
  ] as Spot[]) {
    if ((next[0] !== at[0] || next[1] !== at[1]) && freeAt(f, next)) return next;
  }
  return at;
}

/** The middle of the `tile`-wide square (on a grid from the floor's corner) that `at` is in. */
export const tileMiddle = (tile: number, [x, z]: Spot): Spot => [(Math.floor(x / tile) + 0.5) * tile, (Math.floor(z / tile) + 0.5) * tile];
/** Whether a square's middle is free floor. */
const tileFree = (f: Floor, tile: number, [c, r]: [number, number]) => {
  const [x, z] = [(c + 0.5) * tile, (r + 0.5) * tile];
  const inside = x < f.cols * f.cell && z < f.rows * f.cell;
  return c >= 0 && r >= 0 && inside && freeAt(f, [x, z]);
};

/** The free square nearest to `at`, its middle; null when there is none. */
export function nearestTile(f: Floor, tile: number, at: Spot): Spot | null {
  const [c0, r0] = [Math.floor(at[0] / tile), Math.floor(at[1] / tile)];
  const most = Math.ceil(Math.max(f.cols, f.rows) * (f.cell / tile));
  for (let k = 0; k <= most; k++) {
    let best: [number, number, number] | null = null;
    for (let r = r0 - k; r <= r0 + k; r++)
      for (let c = c0 - k; c <= c0 + k; c++) {
        if (Math.max(Math.abs(r - r0), Math.abs(c - c0)) !== k || !tileFree(f, tile, [c, r])) continue;
        const d = ((c + 0.5) * tile - at[0]) ** 2 + ((r + 0.5) * tile - at[1]) ** 2;
        if (!best || d < best[2]) best = [c, r, d];
      }
    if (best) return [(best[0] + 0.5) * tile, (best[1] + 0.5) * tile];
  }
  return null;
}

/** What shuts the edge between square (c, r) and the one beside it along (sx, sz), one of which is 0; 0 or undefined when nothing does. */
const shutAt = (f: Floor, [c, r]: Spot, [sx, sz]: Spot) =>
  f.shut?.[sx ? (r * f.cols + (sx > 0 ? c : c - 1)) * 2 : ((sz > 0 ? r : r - 1) * f.cols + c) * 2 + 1];

/** The next square's middle one `tile` along `dir` (its larger part) from the square `at` is in, when that square is free and the way to it
 *  is clear; else null. */
function straightStep({ floor: f, tile, at, dir: [dx, dz] }: { floor: Floor; tile: number; at: Spot; dir: Spot }): Spot | null {
  const [mx, mz] = tileMiddle(tile, at);
  const [sx, sz] = Math.abs(dx) >= Math.abs(dz) ? [Math.sign(dx), 0] : [0, Math.sign(dz)];
  if (!sx && !sz) return null;
  const next: Spot = [mx + sx * tile, mz + sz * tile];
  // Across a wall on the edge between the two squares, never.
  if (shutAt(f, [Math.floor(mx / tile), Math.floor(mz / tile)], [sx, sz])) return null;
  return tileFree(f, tile, [Math.floor(next[0] / tile), Math.floor(next[1] / tile)]) && clear(f, [mx, mz], next) ? next : null;
}

/** The next square's middle from the square `at` is in, the way `dir` points: corner to corner when it points as much across as down
 *  and the squares round both ways to that one are free, so it never cuts a corner; else one square along its larger part, or, blocked
 *  there, along its other part; null when none of them is free. */
export function tileStep({ floor, tile, at, dir: [dx, dz] }: { floor: Floor; tile: number; at: Spot; dir: Spot }): Spot | null {
  const step = (from: Spot, dir: Spot) => straightStep({ floor, tile, at: from, dir });
  if (!dx || !dz) return step(at, [dx, dz]);
  const [across, down]: Spot[] = [
    [Math.sign(dx), 0],
    [0, Math.sign(dz)],
  ];
  const [a, b] = [step(at, across), step(at, down)];
  const corner = a && b && step(a, down);
  if (Math.abs(dx) === Math.abs(dz) && corner && step(b, across)) return corner;
  return Math.abs(dx) >= Math.abs(dz) ? (a ?? b) : (b ?? a);
}

/** The squares held keys walk to next, as tileStep, but two keys held turn into an opening passed: by the way round that is open to the
 *  corner between them, or, with neither, off `along`, the way it faces; and past a doorway's middle, beside its wall's end, back to that
 *  middle and through. */
export function heldStep({ along, ...way }: { floor: Floor; tile: number; at: Spot; dir: Spot; along: Spot }): Spot[] | null {
  const { floor, tile, at, dir } = way;
  const straight = tileStep(way);
  const to = straight && [straight];
  if (!dir[0] || Math.abs(dir[0]) !== Math.abs(dir[1])) return to;
  const step = (from: Spot | null, d: Spot) => from && straightStep({ floor, tile, at: from, dir: d });
  const across: Spot = [Math.sign(dir[0]), 0];
  const down: Spot = [0, Math.sign(dir[1])];
  const [a, b] = [step(at, across), step(at, down)];
  if (a && b) {
    const [byA, byB] = [step(a, down), step(b, across)];
    if (byA && byB) return to;
    if (byA || byB) return [byA ? a : b];
    // Not into a square with no way on, as a held diagonal would leave by the front door it only passes.
    return along[1] ? [step(a, across) ? a : b] : [step(b, down) ? b : a];
  }
  const here = tileMiddle(tile, at).map((v) => Math.floor(v / tile)) as Spot;
  for (const [on, off] of [
    [down, across],
    [across, down],
  ]) {
    const back: Spot = [-off[0] || 0, -off[1] || 0];
    if (shutAt(floor, here, on) !== (back[0] + back[1] < 0 ? BEFORE : AFTER)) continue;
    const middle = step(at, back);
    const through = step(middle, on);
    if (middle && through) return [middle, through];
  }
  return to;
}

/** Corner to corner, or along a side, from one square to the next. */
const TILE_STEPS: Spot[] = [
  [1, 0],
  [-1, 0],
  [0, 1],
  [0, -1],
  [1, 1],
  [1, -1],
  [-1, 1],
  [-1, -1],
];

/** The squares' middles of the shortest walk square by square (along a side, or corner to corner as tileStep allows) from the square
 *  `from` is in to the one `to` is in; null when none. */
export function tilePath({ floor: f, tile, from, to }: { floor: Floor; tile: number; from: Spot; to: Spot }): Spot[] | null {
  const start = tileMiddle(tile, from);
  const goal = tileMiddle(tile, to);
  // By the square a middle is in: a middle's own sum lands either side of a whole number.
  const key = ([x, z]: Spot) => `${Math.floor(x / tile)},${Math.floor(z / tile)}`;
  const spots = [start];
  const ids = new Map([[key(start), 0]]);
  const cost = [0];
  const prev = [-1];
  const done: boolean[] = [];
  const open = heap();
  open.push(0, 0);
  while (open.size()) {
    const i = open.pop();
    if (done[i]) continue; // pushed again when a cheaper way to it turned up; the older entry is stale
    done[i] = true;
    if (key(spots[i]) === key(goal)) {
      const out: Spot[] = [];
      for (let j = i; j !== -1; j = prev[j]) out.unshift(spots[j]);
      return out;
    }
    for (const d of TILE_STEPS) {
      const next = tileStep({ floor: f, tile, at: spots[i], dir: d });
      // Blocked corner to corner, tileStep goes along a side: that is another of the steps.
      if (!next || (d[0] && d[1] && (next[0] === spots[i][0] || next[1] === spots[i][1]))) continue;
      const g = cost[i] + (d[0] && d[1] ? Math.SQRT2 : 1);
      let j = ids.get(key(next));
      if (j === undefined) {
        j = spots.push(next) - 1;
        ids.set(key(next), j);
        cost[j] = Infinity;
      }
      if (done[j] || g >= cost[j]) continue;
      cost[j] = g;
      prev[j] = i;
      open.push(j, g);
    }
  }
  return null;
}
