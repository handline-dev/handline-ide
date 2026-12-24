// The ground of the roads (plans.ts): rounded pavements and roads built from boxes and discs, layered a hair apart so each
// edge shows as a kerb, with crossings, lane marks, cars and the street things round them.
import type { Area, Plan, Ring, Round, Turn } from '#src/town/city.ts';
import type { Kind, Put } from '#src/town/room.ts';

type RGB = [number, number, number];
const U = 0.75;
const KERB: RGB = [198, 200, 206];
const CURB = 0.1;

export type Helpers = {
  fountain: (put: Put, x: number, z: number) => void;
  bench: (put: Put, x: number, z: number) => void;
  lamp: (put: Put, x: number, z: number) => void;
  campfire: (put: Put, a: { x: number; z: number; burning: boolean }) => void;
  car: (a: { put: Put; x: number; z: number; colour: RGB; facing: 1 | -1 }) => void;
  turned: (put: Put, a: { cx: number; cz: number; turn: Turn }) => Put;
};

const CARS: RGB[] = [
  [70, 120, 200],
  [220, 96, 72],
  [240, 196, 80],
  [96, 170, 120],
  [230, 230, 226],
];

type Layer = { top: number; look: Look };
type Look = { kind: Kind; colour?: RGB; pattern?: number; part?: string };
const ASPHALT: Look = { kind: 'road', pattern: 6 };
const PAVE: Look = { kind: 'walk', pattern: 5 };
const LAWN: Look = { kind: 'grass' };
const STONE: Look = { kind: 'walk', colour: KERB };

/** A rounded rectangle in metres, drawn as two crossing boxes and a disc at each corner, from the ground to `top`. */
function rrect(put: Put, { x, y, w, h, r }: Round, { top, look }: Layer) {
  const [x0, z0, x1, z1] = [x * U, y * U, (x + w) * U, (y + h) * U];
  const rr = Math.min(r * U, (x1 - x0) / 2, (z1 - z0) / 2);
  const box = (from: [number, number], to: [number, number]) => put({ from: [from[0], 0, from[1]], to: [to[0], top, to[1]], ...look });
  if (rr < 0.02) return box([x0, z0], [x1, z1]);
  box([x0 + rr, z0], [x1 - rr, z1]);
  box([x0, z0 + rr], [x1, z1 - rr]);
  for (const [cx, cz] of [
    [x0 + rr, z0 + rr],
    [x1 - rr, z0 + rr],
    [x0 + rr, z1 - rr],
    [x1 - rr, z1 - rr],
  ])
    put({ from: [cx - rr, 0, cz - rr], to: [cx + rr, top, cz + rr], round: 'y', ...look });
}
const disc = (put: Put, { x, y, r }: { x: number; y: number; r: number }, { top, look }: Layer) =>
  put({ from: [(x - r) * U, 0, (y - r) * U], to: [(x + r) * U, top, (y + r) * U], round: 'y', ...look });
const inset = (a: Round, t: number): Round => ({ x: a.x + t, y: a.y + t, w: a.w - 2 * t, h: a.h - 2 * t, r: Math.max(0, a.r - t) });
const rect = (put: Put, a: Area, { top, look }: Layer) =>
  put({ from: [a.x * U, 0, a.y * U], to: [(a.x + a.w) * U, top, (a.y + a.h) * U], ...look });

const [T_PAVE, T_KERB, T_ROAD, T_KERB2, T_PAVE2, T_LAWN] = [0.13, 0.136, 0.142, 0.148, 0.154, 0.16];
const EDGE = 0.12; // a kerb's width in tiles

type At = { x: number; z: number; tx: number; tz: number };
/** Points round a rounded rectangle (tiles in, metres out) every `step` metres, clockwise seen from above. */
function outline({ x, y, w, h, r }: Round, step: number): At[] {
  const [x0, z0, x1, z1] = [x * U, y * U, (x + w) * U, (y + h) * U];
  const rr = r * U;
  const out: At[] = [];
  const line = ([ax, az]: [number, number], [bx, bz]: [number, number]) => {
    const len = Math.hypot(bx - ax, bz - az);
    const [tx, tz] = [(bx - ax) / (len || 1), (bz - az) / (len || 1)];
    for (let s = 0; s < len; s += step) out.push({ x: ax + tx * s, z: az + tz * s, tx, tz });
  };
  const arc = (cx: number, cz: number, from: number) => {
    const n = Math.max(1, Math.round((rr * Math.PI) / 2 / step));
    for (let i = 0; i < n; i++) {
      const a = from + ((Math.PI / 2) * i) / n;
      out.push({ x: cx + rr * Math.cos(a), z: cz + rr * Math.sin(a), tx: -Math.sin(a), tz: Math.cos(a) });
    }
  };
  line([x0 + rr, z0], [x1 - rr, z0]);
  arc(x1 - rr, z0 + rr, -Math.PI / 2);
  line([x1, z0 + rr], [x1, z1 - rr]);
  arc(x1 - rr, z1 - rr, 0);
  line([x1 - rr, z1], [x0 + rr, z1]);
  arc(x0 + rr, z1 - rr, Math.PI / 2);
  line([x0, z1 - rr], [x0, z0 + rr]);
  arc(x0 + rr, z0 + rr, Math.PI);
  return out;
}

/** A dash of lane mark centred at (x, z) along the tangent. */
function dash(put: Put, { x, z, tx }: At) {
  const [a, b] = Math.abs(tx) > 0.7 ? [0.3, 0.04] : [0.04, 0.3];
  put({ from: [x - a, 0, z - b], to: [x + a, T_ROAD + 0.004, z + b], kind: 'lane' });
}

function zebra(put: Put, a: Area) {
  const [z0, z1] = [(a.y + EDGE + 0.1) * U, (a.y + a.h - EDGE - 0.1) * U];
  for (let x = a.x * U + 0.12; x + 0.25 <= (a.x + a.w) * U - 0.05; x += 0.45)
    put({ from: [x, 0, z0], to: [x + 0.25, T_ROAD + 0.004, z1], kind: 'lane' });
}

/** A car on the point `at`, heading along its tangent (reversed when `back`). */
function carOn({ h, put }: { h: Helpers; put: Put }, at: At, { i, back = false }: { i: number; back?: boolean }) {
  const sign = back ? -1 : 1;
  const colour = CARS[i % CARS.length];
  if (Math.abs(at.tx) > 0.7) return h.car({ put, x: at.x, z: at.z, colour, facing: (Math.sign(at.tx) * sign) as 1 | -1 });
  const p = h.turned(put, { cx: at.x, cz: at.z, turn: 1 });
  h.car({ put: p, x: at.x, z: at.z, colour, facing: (Math.sign(at.tz) * sign) as 1 | -1 });
}

/** The rings' layers, each laid across all the rings before the next so that two rings share their straight. */
function ringsGround(put: Put, { rings, cars }: Plan, h: Helpers) {
  const layers: [(r: Ring) => Round, Layer][] = [
    [(r) => r, { top: T_PAVE, look: PAVE }],
    [(r) => inset(r, r.outer), { top: T_KERB, look: STONE }],
    [(r) => inset(r, r.outer + EDGE), { top: T_ROAD, look: ASPHALT }],
    [(r) => inset(r, r.outer + r.road - EDGE), { top: T_KERB2, look: STONE }],
    [(r) => inset(r, r.outer + r.road), { top: T_PAVE2, look: PAVE }],
    [(r) => inset(r, r.outer + r.road + r.inner), { top: T_LAWN, look: LAWN }],
  ];
  for (const [shape, layer] of layers) for (const r of rings) rrect(put, shape(r), layer);
  rings.forEach((ring, n) => {
    const mid = ring.outer + ring.road / 2;
    outline(inset(ring, mid), 1.2).forEach((at, i) => i % 2 === 0 && dash(put, at));
    // Two lanes, the one driving clockwise on the inner side; the rings' cars keep off each other's.
    const along = (path: At[], f: number) => path[Math.floor(path.length * f) % path.length];
    const each = Math.ceil(cars / rings.length);
    const clockwise = outline(inset(ring, mid + 0.55), 1);
    const against = outline(inset(ring, mid - 0.55), 1);
    for (let i = 0; i < each; i++) {
      const f = (i + 0.3 + 0.17 * n) / each;
      carOn({ h, put }, along(i % 2 ? against : clockwise, i % 2 ? (f + 0.5 / each) % 1 : f), { i: i + n, back: i % 2 === 1 });
    }
  });
}

function streetGround(put: Put, plan: Plan, h: Helpers) {
  const { road, band } = plan.street!;
  const extra = plan.street!.extra ?? [];
  for (const e of [{ road, band }, ...extra]) rect(put, e.band, { top: T_PAVE, look: PAVE });
  for (const e of [{ road, band }, ...extra]) rect(put, e.road, { top: T_KERB, look: STONE });
  for (const e of [{ road, band }, ...extra]) {
    const v = e.road.h > e.road.w;
    rect(put, v ? { ...e.road, x: e.road.x + EDGE, w: e.road.w - 2 * EDGE } : { ...e.road, y: e.road.y + EDGE, h: e.road.h - 2 * EDGE }, {
      top: T_ROAD,
      look: ASPHALT,
    });
  }
  const cz = (road.y + road.h / 2) * U;
  const far = (x: number) => plan.rounds.some((r) => Math.abs(x - r.x * U) < (r.r + 0.6) * U);
  for (let x = (road.x + 2) * U; x < (road.x + road.w - 2) * U; x += 1.2)
    if (!far(x) && !far(x + 0.6)) put({ from: [x, 0, cz - 0.04], to: [x + 0.6, T_ROAD + 0.004, cz + 0.04], kind: 'lane' });
  for (const r of plan.rounds) {
    const isle = 2.7;
    disc(put, r, { top: T_KERB2, look: STONE });
    disc(put, { ...r, r: r.r - EDGE }, { top: T_ROAD + 0.008, look: ASPHALT });
    disc(put, { ...r, r: isle + EDGE }, { top: T_PAVE2, look: STONE });
    disc(put, { ...r, r: isle }, { top: T_LAWN, look: r.island === 'fountain' ? PAVE : LAWN });
  }
  // The cars: one on the way round each roundabout, the rest spread along the street in its two lanes.
  const rm = (((plan.rounds[0]?.r ?? 5) + 2.7) / 2) * U;
  plan.rounds.forEach((r, i) => {
    const a = (i * Math.PI) / 2 - Math.PI / 2;
    carOn({ h, put }, { x: r.x * U + rm * Math.cos(a), z: r.y * U + rm * Math.sin(a), tx: -Math.sin(a), tz: Math.cos(a) }, { i: i + 1 });
  });
  const along = Math.max(1, plan.cars);
  for (let i = 0; i < along; i++) {
    const x = (road.x + 8 + ((road.w - 16) * (i + 0.5)) / along) * U;
    carOn({ h, put }, { x, z: (road.y + (i % 2 ? 0.8 : 2.3)) * U, tx: 1, tz: 0 }, { i, back: i % 2 === 1 });
  }
}

function clock(put: Put, x: number, z: number) {
  const part = 'clock';
  const stone: RGB = [214, 212, 204];
  put({ from: [x - 0.5, CURB, z - 0.5], to: [x + 0.5, CURB + 0.5, z + 0.5], kind: 'side', colour: stone, part, solid: true });
  put({ from: [x - 0.14, CURB + 0.5, z - 0.14], to: [x + 0.14, 3.4, z + 0.14], kind: 'side', colour: stone, part });
  put({ from: [x - 0.7, 3.0, z - 0.12], to: [x + 0.7, 4.3, z + 0.12], kind: 'frame', colour: [58, 62, 72], part });
  put({ from: [x - 0.62, 3.08, z + 0.1], to: [x + 0.62, 4.22, z + 0.14], kind: 'side', colour: [244, 242, 232], part });
  put({ from: [x - 0.03, 3.65, z + 0.14], to: [x + 0.03, 4.15, z + 0.18], kind: 'side', colour: [58, 62, 72], part });
  put({ from: [x - 0.03, 3.62, z + 0.14], to: [x + 0.35, 3.68, z + 0.18], kind: 'side', colour: [58, 62, 72], part });
}

/** The roads, pavements, crossings and cars under the houses. */
export function planGround(put: Put, plan: Plan, h: Helpers) {
  if (plan.kind === 'street') streetGround(put, plan, h);
  else ringsGround(put, plan, h);
  plan.zebras.forEach((z) => zebra(put, z));
}

/** What stands on the ground: each square's fountain and benches, lamps, the islands' fountain and clock, the hamlets' fires, a low hedge. */
export function planDeco(put: Put, plan: Plan, h: Helpers & { burning: boolean }) {
  for (const sq of plan.squares) {
    h.fountain(put, sq.x * U, sq.y * U);
    for (const dx of [-3.6, 3.6]) h.bench(put, sq.x * U + dx, (sq.y + 1) * U + 0.7);
  }
  for (const p of plan.promenades)
    for (let x = p.x * U + 1.2; x < (p.x + p.w) * U - 0.5; x += 3.6)
      if (plan.squares.every((sq) => Math.abs(x - sq.x * U) > 3.4)) h.lamp(put, x, (p.y + 1) * U - 1.0);
  for (const l of plan.lamps) h.lamp(put, l.x * U, l.y * U);
  const [west, east] = plan.rounds;
  if (west) h.fountain(put, west.x * U, west.y * U);
  if (east) clock(put, east.x * U, east.y * U);
  for (const f of plan.fires) {
    h.campfire(put, { x: f.x * U, z: f.y * U, burning: h.burning });
    for (const dx of [-3.4, 3.4]) h.bench(put, (f.x + dx) * U, (f.y + 2.3) * U);
  }
}
