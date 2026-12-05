// A room built for three.js, drawn in three passes that live.ts turns into pixel art: each surface's flat colour, how much sunlight
// reaches it (with shadows), and per pixel which object it shows, how far away and which way it faces. Floor boards, the view out
// of the window and the lines on a lit screen are drawn from world positions, so they line up whatever the room's size.
import * as THREE from 'three';
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js';
import type { Kind, Room } from '#src/town/room.ts';
import { PROJECT_GLSL, type View } from '#src/town/view.ts';
import type { Rect } from '#src/town/walk.ts';
import { KIND_COLOUR, LIT_KINDS, WALL_TOP } from '#src/town/palette.ts';
import { MODELS } from '#src/town/models.gen.ts';
import { DIM, hingesOf, SHUT_DEPTH_GLSL, SWING_GLSL, SWUNG_GLSL, type Hinged } from '#src/town/swing.ts';

const SUN = new THREE.Vector3(0.45, -1, -0.3).normalize(); // from the windows, back and upper left

/** What a pixel's object is: its block's kind, and the tag the room gave it. */
export type Meta = { kind: Kind | 'none'; tag?: string; part?: string };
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
    ${SHUT_DEPTH_GLSL}
    // A leaf's colours and patterns turn with it: they are worked out where it stands shut (the light pass turns its normal).
    vWorld = (modelMatrix * vec4(position, 1.0)).xyz;
    vNormal = normalize(mat3(modelMatrix) * normal);
    vDepth = tSwing != 0.0 ? -tShut.z : -tTrue.z;
    vShade = 1.0 - ${DIM.toFixed(2)} * abs(sin(tSwing));
    vColour = aColour;
    vTop = aTop;
    vGlow = aGlow;
    vPattern = aPattern;
    vId = aId;
  }`;

/** Flat colour (uTop on a face turned up, where set), or floor boards, the window's view, a screen's lines, bricks, paving, asphalt or a
 *  curtain wall (uPattern 1 to 7); alpha marks a surface lit from within. */
const BASE_FRAGMENT = /* glsl */ `
  varying vec3 vColour;
  varying vec3 vTop;
  varying float vGlow;
  varying float vPattern;
  varying vec3 vWorld;
  varying vec3 vNormal;
  varying float vShade;
  ${SWUNG_GLSL}
  void main() {
    swungOut();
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
      float bh = 0.62 + 0.18 * abs(sin(floor(w.x / 0.22) * 7.3));
      bool building = w.y < bh && w.y > 0.47;
      bool lit = building && mod(floor(w.x / 0.05), 2.0) == 0.0 && mod(floor(w.y / 0.05), 2.0) == 0.0;
      if (building) c = vec3(150.0, 170.0, 200.0) / 255.0;
      if (lit) c = vec3(200.0, 220.0, 240.0) / 255.0;
      if (w.y < 0.56 + 0.04 * sin(w.x * 31.0)) c = vec3(100.0, 170.0, 90.0) / 255.0;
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
    gl_FragColor = vec4(c * vShade, vGlow);
  }`;

/** Object id, true depth, and the facing normal packed into one float, 8 bits a component. */
const INFO_FRAGMENT = /* glsl */ `
  precision highp float;
  varying float vId;
  varying vec3 vNormal;
  varying float vDepth;
  ${SWUNG_GLSL}
  void main() {
    swungOut();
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
    const id = (b.part && parts.get(b.part)) || meta.push({ kind: b.kind, tag: b.tag, part: b.part }) - 1;
    if (b.part) parts.set(b.part, id);
    return id;
  });
  return { meta, ids };
}

/** What stands on the floor, as footprints. */
export const footprints = (blocks: Room['blocks']): Rect[] =>
  blocks.filter((b) => b.solid).map((b) => ({ x0: b.from[0], z0: b.from[2], x1: b.to[0], z1: b.to[2] }));

/** Door `door` turned `angle` radians open, toward the viewer when `out`, drawn only in `doorway`. */
export type DoorTurn = { door: number; angle: number; out: boolean; doorway: [number, number, number, number] };

/** A model's part (models.gen.ts) stretched to fill a box of `size`, centred on the origin as a box is: the whole model's bounds fill
 *  the box, so its parts stay in place against each other. */
function modelOf([name, piece]: [string, number], size: [number, number, number]): THREE.BufferGeometry {
  const parts = MODELS[name] ?? [];
  const all = parts.flatMap((p) => p.tris);
  const lo = [0, 1, 2].map((a) => Math.min(...all.filter((_, i) => i % 3 === a)));
  const hi = [0, 1, 2].map((a) => Math.max(...all.filter((_, i) => i % 3 === a)));
  const tris = parts[piece]?.tris ?? [];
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
      ? modelOf(b.model, size)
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
    g.setAttribute('aGlow', each([LIT_KINDS.includes(b.kind) ? 1 : 0]));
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
  return { attributes, meta, extent: { w: room.w, d: room.d } };
}

/** The room built for three.js from its geometry: one mesh with its material for each pass, and the sun with its shadows, for a camera
 *  whose shaders lift by `lift` (view.ts). One mesh is one draw a pass, however many blocks. */
export function sceneOf({ attributes, meta, extent }: Geometry, lift: number) {
  const uLift = { value: lift };
  const uSwing = { value: new THREE.Vector3() };
  const uDoorway = { value: new THREE.Vector4() };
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
      .replace('#include <project_vertex>', `transformed = swung(transformed, tSwing, 1.0);\n${PROJECT_GLSL}\n${SHUT_DEPTH_GLSL}`);
    shader.vertexShader = `uniform float uLift;\n${SWING_GLSL}\n${turned}`;
    shader.uniforms.uDoorway = uDoorway;
    shader.fragmentShader = `${SWUNG_GLSL}\n${shader.fragmentShader.replace('void main() {', 'void main() {\nswungOut();')}`;
  };
  const shader = { vertexShader: VERTEX, side: THREE.DoubleSide, uniforms: { uLift, uSwing, uDoorway } };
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
  /** Door number `door` (from 1, its place in `doors`; 0 none) turned `angle` radians open, toward the viewer when `out`, drawn only in
   *  `doorway` (GL pixels: x0, y0, x1, y1). */
  const swing = ({ door, angle, out, doorway }: DoorTurn) => {
    uSwing.value.set(door, angle, out ? 1 : -1);
    uDoorway.value.set(...doorway);
  };
  const dispose = () => {
    for (const m of Object.values(mats)) m.dispose();
    merged.dispose();
    sun.shadow.map?.dispose();
  };
  return { scene, meta, use, swing, dispose };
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
