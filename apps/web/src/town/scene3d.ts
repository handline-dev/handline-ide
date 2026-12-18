// A room built for three.js, drawn in three passes that live.ts turns into pixel art: each surface's flat colour, how much sunlight
// reaches it (with shadows), and per pixel which object it shows, how far away and which way it faces. Floor boards, the sky in a
// window and the lines on a lit screen are drawn from world positions, so they line up whatever the room's size.
import * as THREE from 'three';
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js';
import { SQUARE, standsOn, type Kind, type Room } from '#src/town/room.ts';
import { PROJECT_GLSL, type View } from '#src/town/view.ts';
import type { Off } from '#src/town/laid.ts';
import type { Rect } from '#src/town/walk.ts';
import { EVENING_OUT, EVENING_YARD, KIND_COLOUR, LIT_KINDS, SKY_DAY, SKY_EVENING, WALL_TOP } from '#src/town/palette.ts';
import { MODELS } from '#src/town/models.gen.ts';
import { DIM, hingesOf, SWING_GLSL, type Hinged } from '#src/town/swing.ts';
import { lightsOf, MAX_LIGHTS, NIGHT_GLSL, NIGHT_IN, PACKED, type Lights } from '#src/town/nightLight.ts';

const SUN = new THREE.Vector3(0.45, -1, -0.3).normalize(); // from the windows, back and upper left

/** What a pixel's object is: its block's kind, the tag the room gave it, and the kept layout's piece that drew it. */
export type Meta = { kind: Kind | 'none'; tag?: string; part?: string; piece?: string };
/** A room as a camera sees it: what each object id is, and `solid`, what stands on the floor, as footprints (the founder walks around
 *  them). */
export type Seen = View & { meta: Meta[]; solid: Rect[] };

/** Every block is one geometry, its own colour, top, glow, pattern and object id carried by its vertices. */
const VERTEX = /* glsl */ `
  uniform float uLift;
  ${SWING_GLSL}
  attribute vec3 aColour;
  attribute vec3 aTop;
  attribute float aGlow;
  attribute float aPattern;
  attribute float aId;
  varying vec3 vWorld;
  varying vec3 vNormal;
  varying float vDepth;
  varying vec3 vColour;
  varying vec3 vTop;
  varying float vGlow;
  varying float vPattern;
  varying float vId;
  varying float vShade;
  void main() {
    float tSwing = swingOf();
    vec3 transformed = swung(position, tSwing, 1.0);
    ${PROJECT_GLSL}
    // A leaf's colours and patterns turn with it: they are worked out where it stands shut (the light pass turns its normal).
    vWorld = (modelMatrix * vec4(position, 1.0)).xyz;
    vNormal = normalize(mat3(modelMatrix) * normal);
    vDepth = -tTrue.z;
    vShade = 1.0 - ${DIM.toFixed(2)} * abs(sin(tSwing));
    vColour = aColour;
    vTop = aTop;
    vGlow = aGlow;
    vPattern = aPattern;
    vId = aId;
  }`;

const vec3Of = (rgb: readonly number[], scale = 1) => `vec3(${rgb.map((v) => (v / scale).toFixed(4)).join(', ')})`;

/** Flat colour (uTop on a face turned up, where set), or floor boards, the sky in a window, a screen's lines, bricks, paving, asphalt
 *  or a curtain wall (uPattern 1 to 7); alpha marks a surface the sun does not shade. Evening (uEvening, 0-1) dims all but what gives
 *  its own light (aGlow 2), less inside the room's box `uIndoor` (x0 z0 x1 z1, walls included) than out, and its yard most. */
const BASE_FRAGMENT = /* glsl */ `
  uniform float uEvening;
  uniform vec4 uIndoor;
  uniform float uGrid;
  uniform vec4 uSquares;
  const vec3 NIGHT_IN = ${vec3Of(NIGHT_IN)};
  ${NIGHT_GLSL}
  const vec3 EVENING_OUT = ${vec3Of(EVENING_OUT)};
  const vec3 EVENING_YARD = ${vec3Of(EVENING_YARD)};
  varying vec3 vColour;
  varying vec3 vTop;
  varying float vGlow;
  varying float vPattern;
  varying vec3 vWorld;
  varying vec3 vNormal;
  varying float vShade;
  void main() {
    int uPattern = int(vPattern + 0.5);
    vec3 c = vTop.r >= 0.0 && vNormal.y > 0.5 ? vTop : vColour;
    vec3 w = vWorld;
    if (uPattern == 1) {
      float pz = w.z / 0.16;
      float row = floor(pz);
      float px = (w.x + mod(row * 0.37, 1.3)) / 1.3;
      bool seam = (pz - row) < 0.12 || fract(px) < 0.015;
      c *= (1.0 + 0.035 * sin(row * 12.9898)) * (seam ? 0.9 : 1.0);
    } else if (uPattern == 2) {
      // The sky, lighter low down, with a pale streak across the glass.
      float t = clamp((w.y - 0.45) / 0.42, 0.0, 1.0);
      vec3 day = mix(${vec3Of(SKY_DAY[0], 255)}, ${vec3Of(SKY_DAY[1], 255)}, t);
      vec3 evening = mix(${vec3Of(SKY_EVENING[0], 255)}, ${vec3Of(SKY_EVENING[1], 255)}, t);
      c = mix(day, evening, uEvening);
      if (fract((w.x + w.y) / 0.7) < 0.06) c = mix(c, vec3(1.0), 0.3);
    } else if (uPattern == 3) {
      float r = floor(w.y / 0.03);
      if (mod(r, 2.0) == 0.0 && sin(w.x * 53.0 + r * 2.1) > -0.2) c *= 0.8;
    } else if (uPattern == 4 && abs(vNormal.y) < 0.5) {
      // Bricks on a wall's sides: courses 11 cm high, every other one shifted half a brick.
      float u = abs(vNormal.z) > 0.5 ? w.x : w.z;
      float row = floor(w.y / 0.11);
      float b = (u + mod(row, 2.0) * 0.14) / 0.28;
      bool mortar = fract(w.y / 0.11) < 0.14 || fract(b) < 0.07;
      c *= mortar ? 0.8 : 1.0 + 0.05 * sin(row * 12.9898 + floor(b) * 7.13);
    } else if (uPattern == 5 && vNormal.y > 0.5) {
      // Paving slabs half a metre square.
      vec2 t = w.xz / 0.5;
      bool joint = fract(t.x) < 0.06 || fract(t.y) < 0.06;
      c *= joint ? 0.86 : 1.0 + 0.03 * sin(dot(floor(t), vec2(12.9898, 78.233)));
    } else if (uPattern == 6) {
      // Asphalt: a fine grain of lighter and darker stones.
      vec2 g = floor(w.xz / 0.07);
      c *= 1.0 + 0.07 * (fract(sin(dot(g, vec2(12.9898, 78.233))) * 43758.5453) - 0.5);
    } else if (uPattern == 7 && abs(vNormal.y) < 0.5) {
      // A curtain wall: glass between mullions 60 cm apart and a transom at every floor.
      float u = abs(vNormal.z) > 0.5 ? w.x : w.z;
      if (fract(u / 0.6) < 0.09 || fract(w.y / 1.1) < 0.07) c = vec3(118.0, 128.0, 146.0) / 255.0;
      else c *= 0.97 + 0.06 * step(0.5, fract((u + w.y) / 0.9));
    }
    // Arranged (uGrid, 0-1 as it comes up), the floor inside uSquares shows the squares things move by, one picture pixel wide lines.
    vec2 sq = w.xz / ${SQUARE.toFixed(4)};
    vec2 off = abs(fract(sq + 0.5) - 0.5) / max(fwidth(sq), vec2(1e-5));
    bool onFloor = vNormal.y > 0.5 && w.y < 0.03 && w.x > uSquares.x && w.y > -0.03 && w.z > uSquares.y && w.x < uSquares.z && w.z < uSquares.w;
    if (uGrid > 0.0 && onFloor && min(off.x, off.y) < 0.5) c = mix(c, vec3(1.0), 0.45 * uGrid);
    if (uEvening > 0.0 && vGlow < 1.5 && uPattern != 2) {
      vec2 p = w.xz + vNormal.xz * 0.02;
      bool inside = p.x > uIndoor.x && p.y > uIndoor.y && p.x < uIndoor.z && p.y < uIndoor.w;
      vec3 yard = uIndoor.z > uIndoor.x ? EVENING_YARD : EVENING_OUT;
      vec3 dark = (inside ? NIGHT_IN : yard) + nightLight(w, normalize(vNormal));
      c *= mix(vec3(1.0), min(dark, vec3(1.05)), uEvening);
    }
    gl_FragColor = vec4(c * vShade, min(vGlow, 1.0));
  }`;

/** Object id, true depth, and the facing normal packed into one float, 8 bits a component. */
const INFO_FRAGMENT = /* glsl */ `
  precision highp float;
  varying float vId;
  varying vec3 vNormal;
  varying float vDepth;
  void main() {
    vec3 n = normalize(vNormal) * (gl_FrontFacing ? 1.0 : -1.0);
    vec3 q = floor((n * 0.5 + 0.5) * 255.0 + 0.5);
    gl_FragColor = vec4(floor(vId + 0.5), vDepth, q.x * 65536.0 + q.y * 256.0 + q.z, 1.0);
  }`;

export type Pass = 'base' | 'light' | 'info';

/** A cylinder filling a box of `size` along `axis`, with flat facets. */
function roundOf([w, h, d]: [number, number, number], axis: 'x' | 'y' | 'z'): THREE.BufferGeometry {
  const [len, r] = axis === 'x' ? [w, Math.min(h, d) / 2] : axis === 'y' ? [h, Math.min(w, d) / 2] : [d, Math.min(w, h) / 2];
  const g = new THREE.CylinderGeometry(r, r, len, 14).toNonIndexed();
  if (axis === 'x') g.rotateZ(Math.PI / 2);
  if (axis === 'z') g.rotateX(Math.PI / 2);
  g.computeVertexNormals();
  return g;
}

/** What each object id is, id 0 none, and each block's id: the blocks of one part are one object. */
export function metaOf(blocks: Room['blocks']): { meta: Meta[]; ids: number[] } {
  const meta: Meta[] = [{ kind: 'none' }];
  const parts = new Map<string, number>();
  const ids = blocks.map((b) => {
    const id = (b.part && parts.get(b.part)) || meta.push({ kind: b.kind, tag: b.tag, part: b.part, piece: b.piece }) - 1;
    if (b.part) parts.set(b.part, id);
    return id;
  });
  return { meta, ids };
}

/** What stands on the floor, as footprints. */
export const footprints = (blocks: Room['blocks']): Rect[] => blocks.filter((b) => b.solid).map(standsOn);

/** A room's box on the floor, its walls included: x0, z0, x1, z1 metres. */
export type Indoor = [number, number, number, number];

/** Door `door` turned `angle` radians open, toward the viewer when `out`. */
export type DoorTurn = { door: number; angle: number; out: boolean };

/** Triangles' corners (x, y, z after each other) turned `turn` quarters clockwise about the y axis, seen from above. */
function turnedTris(tris: readonly number[], turn: number): readonly number[] {
  if (!turn) return tris;
  const out = [...tris];
  for (let i = 0; i < out.length; i += 3) for (let k = 0; k < turn; k++) [out[i], out[i + 2]] = [-out[i + 2], out[i]];
  return out;
}

/** A model's part (models.gen.ts), turned `turn` quarters, stretched to fill a box of `size`, centred on the origin as a box is: the
 *  whole model's bounds fill the box, so its parts stay in place against each other. */
function modelOf([name, piece]: [string, number], size: [number, number, number], turn = 0): THREE.BufferGeometry {
  const parts = MODELS[name] ?? [];
  const all = turnedTris(
    parts.flatMap((p) => p.tris),
    turn,
  );
  const lo = [0, 1, 2].map((a) => Math.min(...all.filter((_, i) => i % 3 === a)));
  const hi = [0, 1, 2].map((a) => Math.max(...all.filter((_, i) => i % 3 === a)));
  const tris = turnedTris(parts[piece]?.tris ?? [], turn);
  const out = new Float32Array(tris.length);
  for (let i = 0; i < tris.length; i++) {
    const a = i % 3;
    out[i] = ((tris[i] - lo[a]) / (hi[a] - lo[a] || 1) - 0.5) * size[a];
  }
  const g = new THREE.BufferGeometry();
  g.setAttribute('position', new THREE.BufferAttribute(out, 3));
  g.computeVertexNormals();
  return g;
}

/** A room's blocks as one geometry's attributes, plain arrays a worker can hand over: each block's position, normal, colour, top, glow,
 *  pattern, object id and door; with what each object id is and how far the room reaches (for its sun's shadows). */
export type Geometry = {
  attributes: Record<string, { array: Float32Array; size: number }>;
  meta: Meta[];
  extent: { w: number; d: number };
  /** Its lights after dark (nightLight.ts lightsOf). */
  lights: Lights;
};

/** `room`'s blocks merged into one geometry, `doors` hinged in it. */
export function geometryOf(room: Pick<Room, 'blocks' | 'w' | 'd'>, doors: Hinged[] = []): Geometry {
  const { meta, ids } = metaOf(room.blocks);
  const hinges = hingesOf(room.blocks, doors);
  const parts = room.blocks.map((b, k) => {
    const size = b.to.map((v, i) => v - b.from[i]) as [number, number, number];
    // Faces no bigger than 30 cm: the camera's sum is not a straight projection, and depth drawn straight across one big face strays by
    // more than a window stands out from its wall.
    const made = b.model
      ? modelOf(b.model, size, b.turn)
      : b.round
        ? roundOf(size, b.round)
        : new THREE.BoxGeometry(...size, ...size.map((v) => Math.max(1, Math.ceil(v / 0.3))));
    const g = made.index ? made.toNonIndexed() : made;
    if (g !== made) made.dispose();
    g.translate(...(b.from.map((v, i) => v + size[i] / 2) as [number, number, number]));
    const wall = b.kind === 'wall' || b.kind === 'side';
    const colour = (b.colour ?? KIND_COLOUR[b.kind]).map((v) => v / 255);
    const top = (b.top ?? (wall && !b.colour ? WALL_TOP : undefined))?.map((v) => v / 255) ?? [-1, 0, 0];
    const pattern = b.pattern ?? (b.kind === 'floor' ? 1 : b.kind === 'glass' ? 2 : 0);
    const n = g.getAttribute('position').count;
    const each = (values: number[]) => {
      const out = new Float32Array(n * values.length);
      for (let i = 0; i < out.length; i++) out[i] = values[i % values.length];
      return new THREE.BufferAttribute(out, values.length);
    };
    g.setAttribute('aColour', each(colour));
    g.setAttribute('aTop', each(top));
    g.setAttribute('aGlow', each([b.kind === 'lit' ? 2 : LIT_KINDS.includes(b.kind) ? 1 : 0]));
    g.setAttribute('aPattern', each([pattern]));
    g.setAttribute('aId', each([ids[k]]));
    g.setAttribute('aDoor', each([hinges[k].door]));
    g.setAttribute('aHinge', each(hinges[k].hinge));
    // Only what every part has: the cylinders carry no uv.
    g.deleteAttribute('uv');
    return g;
  });
  const merged = mergeGeometries(parts) ?? new THREE.BufferGeometry();
  for (const g of parts) g.dispose();
  const attributes: Geometry['attributes'] = {};
  for (const [name, a] of Object.entries(merged.attributes)) attributes[name] = { array: a.array as Float32Array, size: a.itemSize };
  return { attributes, meta, extent: { w: room.w, d: room.d }, lights: lightsOf(room.blocks) };
}

/** The reach of a light whose piece is gone, in metres: none, and never divided by as 0. */
const GONE = 1e-3;

/** The room built for three.js from its geometry: one mesh with its material for each pass, and the sun with its shadows, for a camera
 *  whose shaders lift by `lift` (view.ts). One mesh is one draw a pass, however many blocks. */
export function sceneOf({ attributes, meta, extent, lights }: Geometry, lift: number) {
  const uLift = { value: lift };
  const uSwing = { value: new THREE.Vector3() };
  const uEvening = { value: 0 };
  const uIndoor = { value: new THREE.Vector4() };
  const uGrid = { value: 0 };
  const uSquares = { value: new THREE.Vector4(0, 0, extent.w, extent.d) };
  const uLights = { value: Array.from({ length: (MAX_LIGHTS * PACKED) / 4 }, () => new THREE.Vector4()) };
  const uLightCount = { value: lights.pieces.length };
  /** The lights as they stand now: each off its place as its piece stands (null gone), and as bright as its beat has it. */
  const lit = lights.packed.slice();
  const offs: ([number, number] | null)[] = lights.pieces.map(() => [0, 0]);
  const gains = lights.pieces.map(() => 1);
  const sendLights = () => {
    offs.forEach((by, i) => {
      const [dx, dz] = by ?? [0, 0];
      const shift = [dx, 0, dz, 0, 0, 0, 0, 0, dx, dz, dx, dz];
      for (let k = 0; k < PACKED; k++) lit[i * PACKED + k] = lights.packed[i * PACKED + k] * (k >= 4 && k < 7 ? gains[i] : 1) + shift[k];
      if (by === null) lit[i * PACKED + 3] = GONE;
    });
    for (let i = 0; i < lit.length / 4; i++) uLights.value[i].fromArray(lit, i * 4);
  };
  sendLights();
  const scene = new THREE.Scene();
  const light = new THREE.MeshLambertMaterial({ color: 0xffffff, side: THREE.DoubleSide });
  light.onBeforeCompile = (shader) => {
    shader.uniforms.uLift = uLift;
    shader.uniforms.uSwing = uSwing;
    const turned = shader.vertexShader
      .replace(
        '#include <beginnormal_vertex>',
        '#include <beginnormal_vertex>\nfloat tSwing = swingOf();\nobjectNormal = swung(objectNormal, tSwing, 0.0);',
      )
      .replace('#include <project_vertex>', `transformed = swung(transformed, tSwing, 1.0);\n${PROJECT_GLSL}`);
    shader.vertexShader = `uniform float uLift;\n${SWING_GLSL}\n${turned}`;
  };
  const shader = {
    vertexShader: VERTEX,
    side: THREE.DoubleSide,
    uniforms: { uLift, uSwing, uEvening, uIndoor, uGrid, uSquares, uLights, uLightCount },
  };
  const mats: Record<Pass, THREE.Material> = {
    base: new THREE.ShaderMaterial({ ...shader, fragmentShader: BASE_FRAGMENT }),
    light,
    info: new THREE.ShaderMaterial({ ...shader, fragmentShader: INFO_FRAGMENT }),
  };

  const merged = new THREE.BufferGeometry();
  for (const [name, a] of Object.entries(attributes)) merged.setAttribute(name, new THREE.BufferAttribute(a.array, a.size));
  const mesh = new THREE.Mesh(merged, mats.base);
  mesh.castShadow = mesh.receiveShadow = true;
  // The shaders move every point from where the camera would see it: the box three.js culls by is not where it is drawn.
  mesh.frustumCulled = false;
  scene.add(mesh);

  const sun = new THREE.DirectionalLight(0xffffff, Math.PI); // Lambert divides by pi: the light buffer holds N·L
  const middle = new THREE.Vector3(extent.w / 2, 0, extent.d / 2);
  sun.position.copy(middle).addScaledVector(SUN, -20);
  sun.target.position.copy(middle);
  sun.castShadow = true;
  const r = Math.max(extent.w, extent.d);
  Object.assign(sun.shadow.camera, { left: -r, right: r, top: r, bottom: -r, near: 1, far: 50 });
  sun.shadow.mapSize.set(2048, 2048);
  sun.shadow.bias = -0.0008;
  // A face looks up its shadow a map texel out along its normal: a city's texel is centimetres wide, and a face the sun grazes would
  // otherwise shade itself in specks.
  sun.shadow.normalBias = (2 * r) / 2048;
  scene.add(sun, sun.target);

  /** The mesh takes its material for `pass`. */
  const use = (pass: Pass) => {
    mesh.material = mats[pass];
  };
  /** Door number `door` (from 1, its place in `doors`; 0 none) turned `angle` radians open, toward the viewer when `out`. */
  const swing = ({ door, angle, out }: DoorTurn) => {
    uSwing.value.set(door, angle, out ? 1 : -1);
  };
  /** Evening `evening` (0-1) from the next drawing on, the sun's shadows gone with it, lights on in `indoor` (x0, z0, x1, z1 metres; null none). */
  const daylight = (evening: number, indoor: Indoor | null) => {
    uEvening.value = evening;
    sun.shadow.intensity = 1 - evening;
    uIndoor.value.set(...(indoor ?? [0, 0, 0, 0]));
  };
  /** The floor's squares shown `grid` of the way (0 none, 1 all) inside `squares` (x0, z0, x1, z1 metres). */
  const squaresShown = (grid: number, squares: Indoor) => {
    uGrid.value = grid;
    uSquares.value.set(...squares);
  };
  /** Where every point is as laid out, kept once a piece stands off it. */
  let laid: Float32Array | null = null;
  /** The pieces of `off` drawn so far off from where they were laid out, or not at all, from the next drawing on. */
  const stand = (off: Off) => {
    const [at, ids] = [merged.getAttribute('position'), merged.getAttribute('aId')];
    laid ??= attributes.position.array.slice();
    const byId = meta.map(({ piece }) => (piece ? off.get(piece) : undefined));
    for (let i = 0; i < at.count; i++) {
      const by = byId[ids.getX(i)];
      // One gone is all its points in one place, which covers no pixel.
      if (by === null) at.setXYZ(i, 0, 0, 0);
      else at.setXYZ(i, laid[i * 3] + (by?.[0] ?? 0), laid[i * 3 + 1], laid[i * 3 + 2] + (by?.[1] ?? 0));
    }
    at.needsUpdate = true;
    // Each light goes with its piece, the floor it reaches too; one gone lights nothing.
    lights.pieces.forEach((piece, i) => {
      const by = piece ? off.get(piece) : undefined;
      offs[i] = by === null ? null : (by ?? [0, 0]);
    });
    sendLights();
  };
  /** Whether a light here brightens and dims with an agent's work. */
  const beats = lights.beats.some(Boolean);
  /** Each working screen's light as bright as `gain` has its agent, from the next drawing on; the rest steady. */
  const beat = (gain: (key: string) => number) => {
    lights.beats.forEach((key, i) => {
      gains[i] = key ? gain(key) : 1;
    });
    sendLights();
  };
  /** A camera whose shaders lift by `lift` from the next drawing on (view.ts). */
  const lifted = (lift: number) => {
    uLift.value = lift;
  };
  const dispose = () => {
    for (const m of Object.values(mats)) m.dispose();
    merged.dispose();
    sun.shadow.map?.dispose();
  };
  return { scene, meta, lights: lit, use, swing, daylight, squaresShown, stand, beats, beat, lifted, dispose };
}

/** A pass drawn into its own target: colours as bytes, the info pass as floats, with a float depth buffer (the default 16 bits cannot
 *  part a window frame from its wall a few centimetres behind, from far off). */
export function targetOf(w: number, h: number, type: THREE.TextureDataType) {
  return new THREE.WebGLRenderTarget(w, h, {
    type,
    minFilter: THREE.NearestFilter,
    magFilter: THREE.NearestFilter,
    depthTexture: new THREE.DepthTexture(w, h, THREE.FloatType),
  });
}
