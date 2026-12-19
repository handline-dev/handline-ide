// The town's lights after dark: with the ceiling lights off a room goes dark blue, and what gives off light (a working agent's screen, a
// floor lamp, a street lamp) lights what is near it, as a point light in the 3D scene (scene3d.ts) and on the people standing there
// (spritePass.ts). Each light falls off in a few steps, as the pixel art's shading does.
import { WALLS, type Block } from '#src/town/room.ts';

type RGB = [number, number, number];

/** A light of a block: its colour (0-255), reach (metres), brightness at its middle (1 when left out), how far up and toward the camera
 *  from the block's middle it is, the height of the top it stands on, if any: a desk keeps its light off what is under it; `beat`, the
 *  working agent whose screen it is, brightening and dimming with its work (monitors.tsx beatAt). */
export type Light = { colour: RGB; reach: number; power?: number; off?: [up: number, near: number]; on?: number; beat?: string };
export type LightKind = Omit<Light, 'off' | 'on' | 'beat'>;
/** A room's lights: PACKED floats each, the piece of the layout each is in, by which it moves (scene3d.ts stand), and the agent each
 *  beats with. */
export type Lights = { packed: Float32Array; pieces: (string | undefined)[]; beats: (string | undefined)[] };

/** What the dark multiplies a colour by indoors, the ceiling lights off. */
export const NIGHT_IN: RGB = [0.36, 0.4, 0.62];
/** A lit screen's light, a floor lamp's, a desk lamp's, a lounge table lamp's and a street lamp's. */
export const SCREEN_LIGHT: LightKind = { colour: [150, 190, 235], reach: 0.75 };
export const LAMP_LIGHT: LightKind = { colour: [255, 196, 120], reach: 2.4, power: 1.8 };
export const DESK_LAMP_LIGHT: LightKind = { colour: [255, 206, 140], reach: 0.6, power: 2.2 };
export const TABLE_LAMP_LIGHT: LightKind = { colour: [255, 200, 130], reach: 1.85, power: 2 };
export const STREET_LIGHT: LightKind = { colour: [255, 214, 140], reach: 2.6 };
/** The most lights a scene draws by: three vec4 each, under the 224 a fragment shader is sure of. */
export const MAX_LIGHTS = 64;
/** How many steps a light falls off in. */
const STEPS = 4;
/** How much a light adds at its middle, on top of the dark. */
const STRENGTH = 0.85;

/** Floats a light takes packed: its place and reach, its colour (0-1) and the height it lights from, the floor it reaches (x0, z0, x1, z1). */
export const PACKED = 12;
/** Past any room. */
const FAR = 1e4;

/** The floor a light at `at` reaches: out along x and z to the nearest wall standing across the way, so no light goes through a wall. */
function reachOf(walls: readonly Block[], [x, , z]: readonly number[]): [number, number, number, number] {
  let [x0, z0, x1, z1] = [-FAR, -FAR, FAR, FAR];
  for (const w of walls) {
    if (w.from[2] <= z && z <= w.to[2]) {
      if (w.to[0] <= x) x0 = Math.max(x0, w.to[0]);
      if (w.from[0] >= x) x1 = Math.min(x1, w.from[0]);
    }
    if (w.from[0] <= x && x <= w.to[0]) {
      if (w.to[2] <= z) z0 = Math.max(z0, w.to[2]);
      if (w.from[2] >= z) z1 = Math.min(z1, w.from[2]);
    }
  }
  return [x0, z0, x1, z1];
}

/** The lights of `blocks`, packed for the shaders: the strongest of them, when there are more than a scene draws by. */
export function lightsOf(blocks: readonly Block[]): Lights {
  const lit = blocks
    .flatMap(({ light, from, to, piece }) => {
      if (!light) return [];
      const [x, y, z] = from.map((v, i) => (v + to[i]) / 2);
      const [up, near] = light.off ?? [0, 0];
      return [{ ...light, at: [x, y + up, z + near], piece }];
    })
    .sort((a, b) => (b.power ?? 1) - (a.power ?? 1))
    .slice(0, MAX_LIGHTS);
  // A room's walls along z are drawn as their sides.
  const walls = blocks.filter((b) => (b.kind === 'wall' || (b.kind === 'side' && b.part === WALLS)) && b.from[1] < 0.1);
  const out = new Float32Array(lit.length * PACKED);
  lit.forEach((l, i) =>
    out.set([...l.at, l.reach, ...l.colour.map((c) => (c / 255) * (l.power ?? 1)), l.on ?? -FAR, ...reachOf(walls, l.at)], i * PACKED),
  );
  return { packed: out, pieces: lit.map((l) => l.piece), beats: lit.map((l) => l.beat) };
}

/** How much of a lamp's light a face turned away from it still takes: its glow fills a small room. */
const AWAY = 0.3;
/** A light reaching less than this (a screen, a desk lamp) is too small to fill a room, and the one sitting before it shades what is
 *  behind them (their chair's back): it lights only what faces it. */
const SMALL_REACH = 1;
/** How much of the light packed at `i` a face turned away from it takes. */
const awayOf = (lights: Float32Array, i: number) => (lights[i + 3] < SMALL_REACH ? 0 : AWAY);
/** How much of a light coming from `d` a face turned `n` takes, `away` of it turned away. */
const facingOf = (n: readonly number[], d: readonly number[], away: number) =>
  away + (1 - away) * Math.max((n[0] * d[0] + n[1] * d[1] + n[2] * d[2]) / Math.max(Math.hypot(...d), 1e-4), 0);
/** The step a light `q` (0 at its reach, 1 at its middle) is drawn at, on a face taking `facing` of it. */
const stepOf = (q: number, facing: number) => Math.floor(q * q * facing * STEPS + 0.5) / STEPS;

/** What the dark multiplies a colour by at `at` indoors, `lights` (packed) on it, on a face turned `n` (a unit vector), every face
 *  lit alike without (a person facing the camera or to the side). */
export function lightOn(lights: Float32Array, at: [number, number, number], n?: readonly [number, number, number]): RGB {
  const out: RGB = [...NIGHT_IN];
  for (let i = 0; i < lights.length; i += PACKED) {
    const [x0, z0, x1, z1] = lights.subarray(i + 8, i + 12);
    const under = at[1] < lights[i + 7];
    const behindWall = at[0] < x0 || at[0] > x1 || at[2] < z0 || at[2] > z1;
    if (under || behindWall) continue;
    const d = [lights[i] - at[0], lights[i + 1] - at[1], lights[i + 2] - at[2]];
    const r = Math.hypot(...d) / lights[i + 3];
    if (r >= 1) continue;
    const g = stepOf(1 - r * r, n ? facingOf(n, d, awayOf(lights, i)) : 1) * STRENGTH;
    for (let c = 0; c < 3; c++) out[c] += lights[i + 4 + c] * g;
  }
  return out.map((v) => Math.min(v, 1.2)) as RGB;
}

/** The same in GLSL, `uLights` holding three vec4 a light: at world point `w` on a face turned `n`. */
export const NIGHT_GLSL = /* glsl */ `
  uniform vec4 uLights[${MAX_LIGHTS * 3}];
  uniform int uLightCount;
  vec3 nightLight(vec3 w, vec3 n) {
    vec3 sum = vec3(0.0);
    for (int i = 0; i < ${MAX_LIGHTS}; i++) {
      if (i >= uLightCount) break;
      vec4 l = uLights[i * 3];
      vec4 b = uLights[i * 3 + 2];
      // The top it stands on is lit, nothing lower.
      if (w.y < uLights[i * 3 + 1].a - 0.005) continue;
      // A wall's face toward the light is on the edge of its floor.
      if (w.x < b.x - 0.02 || w.x > b.z + 0.02 || w.z < b.y - 0.02 || w.z > b.w + 0.02) continue;
      vec3 d = l.xyz - w;
      float r = length(d) / l.w;
      if (r >= 1.0) continue;
      float away = l.w < ${SMALL_REACH.toFixed(1)} ? 0.0 : ${AWAY.toFixed(2)};
      float facing = away + (1.0 - away) * max(dot(n, d / max(length(d), 1e-4)), 0.0);
      float g = floor((1.0 - r * r) * (1.0 - r * r) * facing * ${STEPS.toFixed(1)} + 0.5) / ${STEPS.toFixed(1)};
      sum += uLights[i * 3 + 1].rgb * g * ${STRENGTH.toFixed(2)};
    }
    return sum;
  }`;
