// The ground of the roads (plans.ts): rounded pavements and roads built from boxes and discs, layered a hair apart so each
// edge shows as a kerb, with crossings, lane marks, cars and the street things round them.
import type { Area, Plan, Turn } from '#src/town/city.ts';
import type { Kind, Put } from '#src/town/room.ts';

type RGB = [number, number, number];
const U = 0.75;
const KERB: RGB = [198, 200, 206];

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
const STONE: Look = { kind: 'walk', colour: KERB };

const rect = (put: Put, a: Area, { top, look }: Layer) =>
  put({ from: [a.x * U, 0, a.y * U], to: [(a.x + a.w) * U, top, (a.y + a.h) * U], ...look });

const [T_PAVE, T_KERB, T_ROAD] = [0.13, 0.136, 0.142];
const EDGE = 0.12; // a kerb's width in tiles

function zebra(put: Put, a: Area) {
  const [z0, z1] = [(a.y + EDGE + 0.1) * U, (a.y + a.h - EDGE - 0.1) * U];
  for (let x = a.x * U + 0.12; x + 0.25 <= (a.x + a.w) * U - 0.05; x += 0.45)
    put({ from: [x, 0, z0], to: [x + 0.25, T_ROAD + 0.004, z1], kind: 'lane' });
}

type At = { x: number; z: number; tx: number; tz: number };

/** A car on the point `at`, heading along its tangent (reversed when `back`). */
function carOn({ h, put }: { h: Helpers; put: Put }, at: At, { i, back = false }: { i: number; back?: boolean }) {
  const sign = back ? -1 : 1;
  const colour = CARS[i % CARS.length];
  if (Math.abs(at.tx) > 0.7) return h.car({ put, x: at.x, z: at.z, colour, facing: (Math.sign(at.tx) * sign) as 1 | -1 });
  const p = h.turned(put, { cx: at.x, cz: at.z, turn: 1 });
  h.car({ put: p, x: at.x, z: at.z, colour, facing: (Math.sign(at.tz) * sign) as 1 | -1 });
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
  for (let x = (road.x + 2) * U; x < (road.x + road.w - 2) * U; x += 1.2)
    put({ from: [x, 0, cz - 0.04], to: [x + 0.6, T_ROAD + 0.004, cz + 0.04], kind: 'lane' });
  const along = Math.max(1, plan.cars);
  for (let i = 0; i < along; i++) {
    const x = (road.x + 8 + ((road.w - 16) * (i + 0.5)) / along) * U;
    carOn({ h, put }, { x, z: (road.y + (i % 2 ? 0.8 : 2.3)) * U, tx: 1, tz: 0 }, { i, back: i % 2 === 1 });
  }
}

/** The roads, pavements, crossings and cars under the houses. */
export function planGround(put: Put, plan: Plan, h: Helpers) {
  streetGround(put, plan, h);
  plan.zebras.forEach((z) => zebra(put, z));
}

/** What stands on the ground: each square's fountain and benches, lamps, the hamlets' fires, a low hedge. */
export function planDeco(put: Put, plan: Plan, h: Helpers & { burning: boolean }) {
  for (const sq of plan.squares) {
    h.fountain(put, sq.x * U, sq.y * U);
    for (const dx of [-3.6, 3.6]) h.bench(put, sq.x * U + dx, (sq.y + 1) * U + 0.7);
  }
  for (const p of plan.promenades)
    for (let x = p.x * U + 1.2; x < (p.x + p.w) * U - 0.5; x += 3.6)
      if (plan.squares.every((sq) => Math.abs(x - sq.x * U) > 3.4)) h.lamp(put, x, (p.y + 1) * U - 1.0);
  for (const l of plan.lamps) h.lamp(put, l.x * U, l.y * U);
  for (const f of plan.fires) {
    h.campfire(put, { x: f.x * U, z: f.y * U, burning: h.burning });
    for (const dx of [-3.4, 3.4]) h.bench(put, (f.x + dx) * U, (f.y + 2.3) * U);
  }
}
