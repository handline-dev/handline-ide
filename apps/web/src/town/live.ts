// A room drawn live: its scene built once, then drawn again by the graphics card wherever the camera stands and shaded into pixel art
// there, onto a canvas or for reading back. Nothing is kept per camera place.
import * as THREE from 'three';
import type { Room } from '#src/town/room.ts';
import { sceneOf, targetOf, type Meta, type Pass } from '#src/town/scene3d.ts';
import { FLAT_KINDS, type Picture } from '#src/town/shade.ts';
import type { Box } from '#src/town/people.ts';
import type { View } from '#src/town/view.ts';

/** Pixel art on the graphics card: light in three steps, a dark line on the near side of every edge between objects, a light rim where
 *  a face turns up from the one below it. `tFlags` holds, per object id, whether it is floor-like (no line) and whether it is floor. */
const SHADE = /* glsl */ `
  uniform sampler2D tBase;
  uniform sampler2D tLight;
  uniform sampler2D tInfo;
  uniform sampler2D tFlags;
  uniform sampler2D tJoined;
  uniform ivec2 uSize;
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
      if (o2 == 0.0 && inside && texelFetch(tJoined, q, 0).r > 0.5) continue;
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
  /** Draws the room through `view`, onto the renderer's canvas when it shows it. */
  draw: (view: View) => void;
  /** Reads an area of the last drawing, in picture pixels, into `pic`: its colours, object ids and depths. */
  read: (area: Box, pic: Picture) => void;
  /** As read, without waiting for the graphics card: the page goes on while it finishes and hands the pixels back. */
  readSoon: (area: Box, pic: Picture) => Promise<void>;
  /** The last drawing onto `canvas`, `w` by `h` pixels: copied by the graphics card, nothing read back. */
  copyTo: (canvas: HTMLCanvasElement) => void;
  /** The last drawing's object ids and depths onto `id` and `depth`, packed in their colours (PACK): copied, nothing read back. */
  packTo: (id: HTMLCanvasElement, depth: HTMLCanvasElement) => void;
  /** The pixels, picture rows top-down, of a picture drawn under this one that its objects join, taking no line against them. */
  join: (mask: Uint8Array) => void;
  dispose: () => void;
};

/** A renderer drawing pictures of up to `w` by `h` pixels, onto `canvas` when given. */
export function rendererOf(w: number, h: number, canvas?: HTMLCanvasElement): THREE.WebGLRenderer {
  const renderer = new THREE.WebGLRenderer({ canvas, antialias: false, alpha: true });
  renderer.setPixelRatio(1);
  renderer.setSize(w, h, false);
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

/** The pixels `area` takes in of a picture `w` by `h`, clipped to it: its corner, size, GL row (rows run bottom-up there) and buffers for
 *  its colours and info. */
function spanOf(area: Box, w: number, h: number) {
  const [x0, y0] = [Math.max(0, Math.floor(area.x)), Math.max(0, Math.floor(area.y))];
  const [x1, y1] = [Math.min(w, Math.ceil(area.x + area.w)), Math.min(h, Math.ceil(area.y + area.h))];
  const [aw, ah] = [Math.max(0, x1 - x0), Math.max(0, y1 - y0)];
  return { x0, y0, aw, ah, gy: h - y1, colour: new Uint8Array(aw * ah * 4), info: new Float32Array(aw * ah * 4) };
}

/** Lays an area read back into `pic`. */
function fill({ x0, y0, aw, ah, colour, info }: ReturnType<typeof spanOf>, pic: Picture) {
  for (let r = 0; r < ah; r++) {
    const row = (ah - 1 - r) * aw * 4;
    const at = (y0 + r) * pic.w + x0;
    // A row's colours in one copy: one per pixel is most of a drawing's time.
    pic.rgba.set(colour.subarray(row, row + aw * 4), at * 4);
    for (let c = 0; c < aw; c++) {
      const g = row + c * 4;
      const id = Math.round(info[g]);
      pic.id[at + c] = id;
      pic.depth[at + c] = id ? info[g + 1] : 1e9;
    }
  }
}

/** `room` drawn live by `renderer`, a picture `w` by `h` pixels whose shaders lift by `lift` (view.ts), shown on the renderer's canvas
 *  when `show`. */
export function liveOf(renderer: THREE.WebGLRenderer, room: Room, { w, h, lift }: Pick<View, 'w' | 'h' | 'lift'>, show: boolean): Live {
  const built = sceneOf(room, lift);
  const targets: Record<Pass | 'shaded', THREE.WebGLRenderTarget> = {
    base: targetOf(w, h, THREE.UnsignedByteType),
    light: targetOf(w, h, THREE.UnsignedByteType),
    info: targetOf(w, h, THREE.FloatType),
    shaded: targetOf(w, h, THREE.UnsignedByteType),
  };
  const flags = new Uint8Array(built.meta.length * 4);
  built.meta.forEach((m, k) => {
    flags[k * 4] = k === 0 || FLAT_KINDS.has(m.kind) ? 255 : 0;
    flags[k * 4 + 1] = m.kind === 'floor' ? 255 : 0;
  });
  const tFlags = new THREE.DataTexture(flags, built.meta.length, 1);
  tFlags.needsUpdate = true;
  const joined = new Uint8Array(w * h * 4);
  const tJoined = new THREE.DataTexture(joined, w, h);
  tJoined.needsUpdate = true;
  const shading = flatOf(SHADE, {
    tBase: { value: targets.base.texture },
    tLight: { value: targets.light.texture },
    tInfo: { value: targets.info.texture },
    tFlags: { value: tFlags },
    tJoined: { value: tJoined },
    uSize: { value: new THREE.Vector2(w, h) },
  });
  const copy = flatOf(COPY, { tShaded: { value: targets.shaded.texture } });
  const pack = flatOf(PACK, { tInfo: { value: targets.info.texture }, uWhich: { value: 0 } });
  const flat = new THREE.Scene();
  const quad = new THREE.Mesh(new THREE.PlaneGeometry(2, 2), shading);
  quad.frustumCulled = false;
  flat.add(quad);
  const still = new THREE.OrthographicCamera();

  /** Reads one area of the last drawing into `pic`. */
  const read = (area: Box, pic: Picture) => {
    const a = spanOf(area, w, h);
    if (!a.aw || !a.ah) return;
    renderer.readRenderTargetPixels(targets.shaded, a.x0, a.gy, a.aw, a.ah, a.colour);
    renderer.readRenderTargetPixels(targets.info, a.x0, a.gy, a.aw, a.ah, a.info);
    fill(a, pic);
  };
  const readSoon = async (area: Box, pic: Picture) => {
    const a = spanOf(area, w, h);
    if (!a.aw || !a.ah) return;
    const reads = [
      renderer.readRenderTargetPixelsAsync(targets.shaded, a.x0, a.gy, a.aw, a.ah, a.colour),
      renderer.readRenderTargetPixelsAsync(targets.info, a.x0, a.gy, a.aw, a.ah, a.info),
    ];
    // three leaves its pixel buffer bound while it waits, and a read at once (another office's first drawing) would read nothing.
    const gl = renderer.getContext() as WebGL2RenderingContext;
    gl.bindBuffer(gl.PIXEL_PACK_BUFFER, null);
    await Promise.all(reads);
    fill(a, pic);
  };
  const join = (mask: Uint8Array) => {
    for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) joined[((h - 1 - y) * w + x) * 4] = mask[y * w + x] ? 255 : 0;
    tJoined.needsUpdate = true;
  };

  const pass = (target: THREE.WebGLRenderTarget | null, scene: THREE.Scene, camera: THREE.Camera) => {
    renderer.setRenderTarget(target);
    renderer.setClearColor(0x000000, 0);
    renderer.clear();
    renderer.render(scene, camera);
  };
  let first = true;
  const draw = (view: View) => {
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

  const copyTo = (canvas: HTMLCanvasElement) => {
    renderer.setSize(w, h, false);
    quad.material = copy;
    pass(null, flat, still);
    // Straight after the drawing, before the page shows it, the renderer's canvas still holds it.
    canvas.getContext('2d')?.drawImage(renderer.domElement, 0, 0);
  };

  const packTo = (id: HTMLCanvasElement, depth: HTMLCanvasElement) => {
    renderer.setSize(w, h, false);
    quad.material = pack;
    for (const [which, canvas] of [id, depth].entries()) {
      pack.uniforms.uWhich.value = which;
      pass(null, flat, still);
      canvas.getContext('2d')?.drawImage(renderer.domElement, 0, 0);
    }
    // A shown drawing goes back on its canvas.
    if (!show) return;
    quad.material = copy;
    pass(null, flat, still);
  };

  const dispose = () => {
    built.dispose();
    for (const t of Object.values(targets)) {
      t.depthTexture?.dispose();
      t.dispose();
    }
    tFlags.dispose();
    tJoined.dispose();
    shading.dispose();
    copy.dispose();
    pack.dispose();
    quad.geometry.dispose();
  };
  return { meta: built.meta, draw, read, readSoon, copyTo, packTo, join, dispose };
}
