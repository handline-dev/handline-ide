// A room drawn live: its scene built once, then drawn again by the graphics card wherever the camera stands and shaded into pixel art
// there, onto a canvas. Nothing is kept per camera place, and nothing is read back.
import * as THREE from 'three';
import { WALLS, type Room } from '#src/town/room.ts';
import { sceneOf, targetOf, type DoorTurn, type Geometry, type Meta, type Pass } from '#src/town/scene3d.ts';
import { FLAT_KINDS } from '#src/town/shade.ts';
import type { View } from '#src/town/view.ts';
import { THROUGH } from '#src/town/palette.ts';
import { boxAround, pixelsOf } from '#src/town/projected.ts';
import type { Hinged } from '#src/town/swing.ts';

/** Pixel art on the GPU: light in three steps, a dark line on the near side of object edges, a light rim where a face turns up. `tFlags`
 *  per object: floor-like, floor, door number, wall. `tUnder`'s walls take no line within `uJoin` (x0 y0 x1 y1); while door `uDoor`
 *  swings, the rest of `uDoorway` is dark. */
const SHADE = /* glsl */ `
  uniform sampler2D tBase;
  uniform sampler2D tLight;
  uniform sampler2D tInfo;
  uniform sampler2D tFlags;
  uniform sampler2D tUnder;
  uniform sampler2D tUnderFlags;
  uniform ivec4 uJoin;
  uniform ivec2 uSize;
  uniform float uDoor;
  uniform ivec4 uDoorway;
  const vec3 THROUGH = vec3(${THROUGH.map((c) => (c / 255).toFixed(4)).join(', ')});
  const vec3 TINT = vec3(0.93, 0.95, 1.05);
  const vec3 INK = vec3(0.04, 0.03, 0.06);
  vec3 normalOf(float p) {
    return vec3(floor(p / 65536.0), mod(floor(p / 256.0), 256.0), mod(p, 256.0)) / 255.0 * 2.0 - 1.0;
  }
  vec4 flagsOf(float id) { return texelFetch(tFlags, ivec2(int(id), 0), 0); }
  void main() {
    ivec2 p = ivec2(gl_FragCoord.xy);
    vec4 me = texelFetch(tInfo, p, 0);
    float id = floor(me.r + 0.5);
    bool doorway = uDoor > 0.0 && p.x >= uDoorway.x && p.y >= uDoorway.y && p.x < uDoorway.z && p.y < uDoorway.w;
    if (doorway && (id == 0.0 || abs(flagsOf(id).b * 255.0 - uDoor) > 0.5)) { gl_FragColor = vec4(THROUGH, 1.0); return; }
    if (id == 0.0) { gl_FragColor = vec4(0.0); return; }
    vec4 b = texelFetch(tBase, p, 0);
    float lam = texelFetch(tLight, p, 0).r;
    float st = b.a > 0.5 ? 1.0 : lam > 0.55 ? 1.0 : lam > 0.2 ? 0.91 : 0.82;
    vec3 col = b.rgb * st * (st < 1.0 ? TINT : vec3(1.0));
    vec4 f = flagsOf(id);
    bool outlined = f.r < 0.5;
    vec3 n = normalOf(me.b);
    bool rim = false;
    for (int k = 0; k < 4; k++) {
      ivec2 q = p + (k == 0 ? ivec2(1, 0) : k == 1 ? ivec2(-1, 0) : k == 2 ? ivec2(0, 1) : ivec2(0, -1));
      bool inside = q.x >= 0 && q.y >= 0 && q.x < uSize.x && q.y < uSize.y;
      vec4 o = inside ? texelFetch(tInfo, q, 0) : vec4(0.0);
      float o2 = floor(o.r + 0.5);
      if (o2 == 0.0 && inside && q.x >= uJoin.x && q.y >= uJoin.y && q.x < uJoin.z && q.y < uJoin.w) {
        float u = floor(texelFetch(tUnder, q, 0).r + 0.5);
        if (texelFetch(tUnderFlags, ivec2(int(u), 0), 0).a > 0.5) continue;
      }
      bool farther = o2 == 0.0 || o.g >= me.g;
      if (o2 != id && outlined && (!inside || flagsOf(o2).r > 0.5 || farther)) {
        gl_FragColor = vec4(col * 0.42 + INK, 1.0);
        return;
      }
      if (o2 != id || f.g > 0.5) continue;
      vec3 n2 = normalOf(o.b);
      rim = rim || (dot(n, n2) < 0.7 && n.y > n2.y);
    }
    gl_FragColor = vec4(rim ? min(col * 1.18, vec3(1.0)) : col, 1.0);
  }`;

/** The last copy onto the canvas. */
const COPY = /* glsl */ `
  uniform sampler2D tShaded;
  void main() { gl_FragColor = texelFetch(tShaded, ivec2(gl_FragCoord.xy), 0); }`;

/** The info pass's object id (`uWhich` 0) or depth (1) as a 24-bit number in the colour, for a picture of colours only to carry (cover.ts
 *  reads it back on the graphics card). Depth is in 1/1024 m; where nothing is drawn, the farthest. */
const PACK = /* glsl */ `
  uniform sampler2D tInfo;
  uniform int uWhich;
  void main() {
    vec4 me = texelFetch(tInfo, ivec2(gl_FragCoord.xy), 0);
    float id = floor(me.r + 0.5);
    float v = uWhich == 0 ? id : id == 0.0 ? 16777215.0 : floor(clamp(me.g * 1024.0 + 0.5, 0.0, 16777215.0));
    gl_FragColor = vec4(floor(v / 65536.0), mod(floor(v / 256.0), 256.0), mod(v, 256.0), 255.0) / 255.0;
  }`;

export type Live = {
  /** What each object id in the drawing is. */
  meta: Meta[];
  /** Has the graphics card compile every program a drawing through `view` takes, without waiting on it, while still `wanted`; resolves
   *  once they are ready or no longer wanted. */
  compile: (view: View, wanted: () => boolean) => Promise<void>;
  /** Draws the room through `view`, onto the renderer's canvas when it shows it. */
  draw: (view: View) => void;
  /** The last drawing's object ids and depths onto `id` and `depth`, packed in their colours (PACK): copied, nothing read back. */
  packTo: (id: HTMLCanvasElement, depth: HTMLCanvasElement) => void;
  /** The last drawing, shaded, and its object ids and depths (the info pass), each a texture on the renderer, rows from the bottom. */
  shaded: THREE.Texture;
  info: THREE.Texture;
  /** This drawing's object ids and which are walls, for a picture drawn over it to join. */
  under: Under;
  /** Joins the walls of `under`, a picture of the same size drawn under this one, taking no line against them: its latest drawing, so
   *  draw it first from the same place. */
  join: (under: Under) => void;
  /** The door tagged `tag` turned `angle` radians open (toward the viewer when `out`) from the next drawing on; null shuts every door. */
  swing: (to: Swing | null) => void;
  /** Draws only picture rows `rows` (from the top, the last left out) from the next drawing on, the rest left clear; null all of them. */
  clip: (rows: [number, number] | null) => void;
  dispose: () => void;
};

export type Under = { info: THREE.Texture; flags: THREE.Texture };

/** setSize leaves the canvas's CSS size alone. */
const KEEP_CSS_SIZE = false;

/** A renderer drawing pictures of up to `w` by `h` pixels, onto `canvas` when given. */
export function rendererOf(w: number, h: number, canvas?: HTMLCanvasElement | OffscreenCanvas): THREE.WebGLRenderer {
  const renderer = new THREE.WebGLRenderer({ canvas, antialias: false, alpha: true });
  renderer.setPixelRatio(1);
  renderer.setSize(w, h, KEEP_CSS_SIZE);
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.type = THREE.BasicShadowMap;
  // The sun and the rooms stand still: each room's shadows are drawn once, on its first drawing.
  renderer.shadowMap.autoUpdate = false;
  return renderer;
}

const QUAD = 'void main() { gl_Position = vec4(position.xy, 0.0, 1.0); }';

/** A pass over the whole picture by `fragment`. */
const flatOf = (fragment: string, uniforms: Record<string, THREE.IUniform>) =>
  new THREE.ShaderMaterial({ vertexShader: QUAD, fragmentShader: fragment, uniforms, depthTest: false, depthWrite: false });

type Swing = { tag: string; angle: number; out: boolean };

/** How `room`'s doors (numbered by tag in `doorOf`) swing: `swing` says which and how far, `doorway` turns it in the scene (`turn`) and
 *  sets the shading's uniforms for where it stands in a view, on a picture `h` pixels high. */
function swingerOf({
  room,
  h,
  doorOf,
  turn,
  uniforms,
}: {
  room: Pick<Room, 'blocks'>;
  h: number;
  doorOf: Map<string, number>;
  turn: (t: DoorTurn) => void;
  uniforms: { [name: string]: THREE.IUniform };
}) {
  let swung: Swing | null = null;
  const swing = (to: Swing | null) => {
    swung = to && doorOf.has(to.tag) ? to : null;
  };
  const doorway = (view: View) => {
    const door = swung ? doorOf.get(swung.tag)! : 0;
    uniforms.uDoor.value = door;
    if (!swung) return turn({ door: 0, angle: 0, out: false, doorway: [0, 0, 0, 0] });
    const tag = swung.tag;
    const box = pixelsOf(
      room.blocks.filter((b) => b.tag === tag),
      view.toPixel,
    );
    const [x0, y0, x1, y1] = [box.x, h - box.y - box.h, box.x + box.w, h - box.y];
    (uniforms.uDoorway.value as THREE.Vector4).set(x0, y0, x1, y1);
    // A leaf swung toward the viewer reaches down past its doorway.
    turn({ door, angle: swung.angle, out: swung.out, doorway: [x0, swung.out ? 0 : y0, x1, y1] });
  };
  return { swing, doorway };
}

/** Per object id, for the shading: floor-like (no line), floor, its door's number and whether it is a wall. */
function flagsOf(meta: Meta[], doorOf: Map<string, number>) {
  const flags = new Uint8Array(meta.length * 4);
  meta.forEach((m, k) => {
    flags[k * 4] = k === 0 || FLAT_KINDS.has(m.kind) ? 255 : 0;
    flags[k * 4 + 1] = m.kind === 'floor' ? 255 : 0;
    flags[k * 4 + 2] = (m.tag && doorOf.get(m.tag)) || 0;
    flags[k * 4 + 3] = m.part === WALLS ? 255 : 0;
  });
  const texture = new THREE.DataTexture(flags, meta.length, 1);
  texture.needsUpdate = true;
  return texture;
}

/** What a room is drawn into, each pass's picture `w` by `h` pixels. Making them takes the graphics card a while: one whose room
 *  changes but not its size keeps them. */
export type Targets = Record<Pass | 'shaded', THREE.WebGLRenderTarget>;

export const targetsOf = (w: number, h: number): Targets => ({
  base: targetOf(w, h, THREE.UnsignedByteType),
  light: targetOf(w, h, THREE.UnsignedByteType),
  info: targetOf(w, h, THREE.FloatType),
  shaded: targetOf(w, h, THREE.UnsignedByteType),
});

export function disposeTargets(targets: Targets) {
  for (const t of Object.values(targets)) {
    t.depthTexture?.dispose();
    t.dispose();
  }
}

/** Every program `built`'s passes through `camera` and the flat passes (`flat`, its `quad` taking each of `shaders`) take, compiled
 *  without waiting on the graphics card, while still `wanted`. */
async function compiled({
  renderer,
  built,
  camera,
  flat,
  shaders,
  wanted,
}: {
  renderer: THREE.WebGLRenderer;
  built: ReturnType<typeof sceneOf>;
  camera: THREE.Camera;
  flat: { scene: THREE.Scene; quad: THREE.Mesh; still: THREE.Camera };
  shaders: THREE.Material[];
  wanted: () => boolean;
}) {
  for (const p of ['base', 'light', 'info'] as const) {
    if (!wanted()) return;
    built.use(p);
    await renderer.compileAsync(built.scene, camera);
  }
  for (const m of shaders) {
    if (!wanted()) return;
    flat.quad.material = m;
    await renderer.compileAsync(flat.scene, flat.still);
  }
}

/** A room's `geometry` (scene3d.ts geometryOf) drawn live by `renderer`, a picture `w` by `h` pixels whose shaders lift by `lift`
 *  (view.ts), shown on the renderer's canvas when `show`; `doors` can swing. `room`: its blocks, for where a door swings and where a
 *  picture under it joins. */
export function liveOf({
  renderer,
  room,
  geometry,
  view: { w, h, lift },
  show,
  doors = [],
  targets: given,
}: {
  renderer: THREE.WebGLRenderer;
  room: Pick<Room, 'blocks'>;
  geometry: Geometry;
  view: Pick<View, 'w' | 'h' | 'lift'>;
  show: boolean;
  doors?: Hinged[];
  /** Where it draws, kept by whoever gave them; its own when left out. */
  targets?: Targets;
}): Live {
  const built = sceneOf(geometry, lift);
  const doorOf = new Map(doors.map((d, i) => [d.tag, i + 1]));
  const targets = given ?? targetsOf(w, h);
  const tFlags = flagsOf(built.meta, doorOf);
  const shading = flatOf(SHADE, {
    tBase: { value: targets.base.texture },
    tLight: { value: targets.light.texture },
    tInfo: { value: targets.info.texture },
    tFlags: { value: tFlags },
    tUnder: { value: targets.info.texture },
    tUnderFlags: { value: tFlags },
    uJoin: { value: new THREE.Vector4() },
    uSize: { value: new THREE.Vector2(w, h) },
    uDoor: { value: 0 },
    uDoorway: { value: new THREE.Vector4() },
  });
  const copy = flatOf(COPY, { tShaded: { value: targets.shaded.texture } });
  const pack = flatOf(PACK, { tInfo: { value: targets.info.texture }, uWhich: { value: 0 } });
  const flat = new THREE.Scene();
  const quad = new THREE.Mesh(new THREE.PlaneGeometry(2, 2), shading);
  quad.frustumCulled = false;
  flat.add(quad);
  const still = new THREE.OrthographicCamera();

  let joined = false;
  const join = (under: Under) => {
    shading.uniforms.tUnder.value = under.info;
    shading.uniforms.tUnderFlags.value = under.flags;
    joined = true;
  };
  /** Where the picture under joins: round the blocks as `view` shows them, the door shut. */
  const joinArea = (view: View) => {
    const box = boxAround(room.blocks, view.toPixel);
    const [x0, y0, x1, y1] = [Math.floor(box.x), Math.floor(box.y), Math.ceil(box.x + box.w), Math.ceil(box.y + box.h)];
    (shading.uniforms.uJoin.value as THREE.Vector4).set(x0, h - y1, x1, h - y0);
  };

  const pass = (target: THREE.WebGLRenderTarget | null, scene: THREE.Scene, camera: THREE.Camera) => {
    renderer.setRenderTarget(target);
    renderer.setClearColor(0x000000, 0);
    renderer.clear();
    renderer.render(scene, camera);
  };
  const { swing, doorway } = swingerOf({ room, h, doorOf, turn: built.swing, uniforms: shading.uniforms });
  let first = true;
  const draw = (view: View) => {
    doorway(view);
    if (joined) joinArea(view);
    renderer.shadowMap.needsUpdate = first;
    first = false;
    for (const p of ['base', 'light', 'info'] as const) {
      built.use(p);
      pass(targets[p], built.scene, view.camera);
      // The shadows were drawn with the first pass.
      renderer.shadowMap.needsUpdate = false;
    }
    quad.material = shading;
    pass(targets.shaded, flat, still);
    if (!show) return;
    quad.material = copy;
    pass(null, flat, still);
  };

  /** Onto the renderer's own canvas at the picture's size: the shaded drawing, or with `which` its ids (0) or depths (1) packed. */
  const onCanvas = (which?: number) => {
    renderer.setSize(w, h, KEEP_CSS_SIZE);
    quad.material = which === undefined ? copy : pack;
    pack.uniforms.uWhich.value = which ?? 0;
    pass(null, flat, still);
    return renderer.domElement;
  };
  // Straight after the drawing, before the page shows it, the renderer's canvas still holds it.
  const packTo = (id: HTMLCanvasElement, depth: HTMLCanvasElement) => {
    for (const [which, canvas] of [id, depth].entries()) canvas.getContext('2d')?.drawImage(onCanvas(which), 0, 0);
    // A shown drawing goes back on its canvas.
    if (show) onCanvas();
  };
  const dispose = () => {
    built.dispose();
    if (!given) disposeTargets(targets);
    tFlags.dispose();
    shading.dispose();
    copy.dispose();
    pack.dispose();
    quad.geometry.dispose();
  };
  const under = { info: targets.info.texture, flags: tFlags };
  const clip = (rows: [number, number] | null) => {
    for (const t of Object.values(targets)) {
      t.scissorTest = !!rows;
      if (rows) t.scissor.set(0, h - rows[1], w, rows[1] - rows[0]);
    }
  };
  const compile = (view: View, wanted: () => boolean) =>
    compiled({ renderer, built, camera: view.camera, flat: { scene: flat, quad, still }, shaders: [shading, copy, pack], wanted });
  return {
    meta: built.meta,
    compile,
    clip,
    draw,
    packTo,
    shaded: targets.shaded.texture,
    info: targets.info.texture,
    under,
    join,
    swing,
    dispose,
  };
}
