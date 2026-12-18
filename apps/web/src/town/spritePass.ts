// People drawn onto their room's canvas at the screen's pixels, each a quad of its sheet, leant from where it was placed (pan.ts); where
// the room's own drawing of ids and depths stands in front of it (cover.ts), not drawn, so the room shows through; a wall in front of the
// founder lets it show faintly.
import type { AgentLook } from '@handline/client';
import { CHEER_MS } from '#src/town/cheers.ts';
import { SCREEN_LIT } from '#src/town/furniture.ts';
import { FLAGS_W, hopAt, type Sprite } from '#src/town/cover.ts';
import { dressed, UP } from '#src/town/dress.ts';
import { bindOn, cornersOf, programOf, readyOf, unpack, type LeanBy } from '#src/town/gl.ts';
import { SEE_THROUGH } from '#src/town/palette.ts';
import { WALK_URLS } from '#src/town/poses.ts';
import { beatAt } from '#src/town/monitors.tsx';
import { OWN, lookKey } from '@handline/app-core/look';

/** The depth taken where nothing is drawn, in metres. */
const FARTHEST = 16_777_215 / 1024;
/** How many steps a light on someone falls off in. */
const STEPS = 4;
/** At a lit screen's light's middle, how much it brightens what it lights, and how much of its own colour it adds there. */
const LIGHT = { brighten: 0.6, tint: 0.3 };
/** What a sprite's colours are multiplied by when nothing darkens it. */
const NO_DARK = [1, 1, 1] as const;
/** A lit screen's colour, 0-1 each. */
const SCREEN = SCREEN_LIT.map((c) => c / 255) as [number, number, number];

const VERTEX = `#version 300 es
in vec2 corner;
uniform vec4 box;
uniform vec4 cell;
uniform float scale;
uniform float ratio;
uniform vec2 lean;
uniform vec2 origin;
uniform vec2 canvas;
uniform float up;
out vec2 uv;
/** Picture point q on the canvas, in its pixels, leant as picture row row is. */
vec2 placed(vec2 q, float row) {
  vec2 p = q * scale;
  p.x += lean.x * row * scale + lean.y;
  return (p - origin) * ratio;
}
void main() {
  vec2 q = box.xy + corner * box.zw;
  vec2 p = placed(q, q.y);
  // Pixel art moves whole as its feet lean, unslanted, from a canvas pixel: at a whole number of canvas pixels to its own, each of them
  // covers the same ones.
  if (up > 0.0) {
    float feet = box.y + box.zw.y;
    vec2 start = placed(box.xy, feet);
    p = placed(q, feet) + floor(start + 0.5) - start;
  }
  gl_Position = vec4(p.x / canvas.x * 2.0 - 1.0, 1.0 - p.y / canvas.y * 2.0, 0.0, 1.0);
  uv = cell.xy + corner * cell.zw;
}`;

const FRAGMENT = `#version 300 es
precision highp float;
precision highp int;
uniform sampler2D sheet;
uniform sampler2D info;
uniform sampler2D flags;
uniform vec2 size;
uniform float scale;
uniform float ratio;
uniform vec2 origin;
uniform float height;
uniform bool ruled;
uniform vec2 line;
uniform ivec2 probe;
uniform int tag;
uniform int skip;
uniform bool see;
uniform float seeThrough;
uniform float up;
uniform float shown;
uniform vec2 lean;
uniform vec4 glow;
uniform vec3 light;
uniform vec3 dark;
in vec2 uv;
out vec4 colour;
/** The room's object id (x) and depth in metres (y) at picture pixel p, top-down. */
vec2 roomAt(ivec2 p) { return texelFetch(info, ivec2(p.x, int(size.y) - 1 - p.y), 0).rg; }
void paint() {
  // A sheet pixel bigger than a screen pixel is one flat square whose edge blends over one screen pixel, so every line keeps one width at
  // any size; smaller, the finer of the two sheet sizes nearest the screen's, smoothly scaled from there.
  vec2 texels = uv * vec2(textureSize(sheet, 0));
  float across = max(length(dFdx(texels)), length(dFdy(texels)));
  vec2 dots = texels / max(up, 1.0);
  vec2 seam = floor(dots + 0.5);
  vec2 square = seam + clamp((dots - seam) / fwidth(dots), -0.5, 0.5);
  colour = up > 0.0 && across < up
    ? textureLod(sheet, square * up / vec2(textureSize(sheet, 0)), 0.0)
    : textureLod(sheet, uv, max(0.0, floor(log2(across))));
  if (colour.a == 0.0 || !ruled) return;
  vec2 at = vec2(gl_FragCoord.x, height - gl_FragCoord.y) / ratio + origin;
  ivec2 p = ivec2(floor(at / scale));
  if (p.x < 0 || p.y < 0 || p.x >= int(size.x) || p.y >= int(size.y)) return;
  vec2 room = roomAt(p);
  int id = int(round(room.x));
  if (id == 0) return;
  vec4 f = texelFetch(flags, ivec2(id % ${FLAGS_W}, id / ${FLAGS_W}), 0) * 255.0;
  int bits = int(round(f.r));
  if ((bits & skip) != 0) return;
  float near = line.x + line.y * float(p.y);
  if (probe.x >= 0) {
    vec2 under = roomAt(probe);
    near += under.x == 0.0 ? ${FARTHEST.toFixed(1)} : under.y;
  }
  bool mine = tag > 0 && int(round(f.g)) * 256 + int(round(f.b)) == tag;
  if (!mine && room.y >= near) return;
  if (see && (bits & 4) != 0) colour *= seeThrough;
  else discard;
}
/** A light from glow's middle out to its reach (zw), on what is drawn here, a picture pixel a step. */
void lit() {
  if (glow.z <= 0.0) return;
  vec2 at = vec2(gl_FragCoord.x, height - gl_FragCoord.y) / ratio + origin;
  at.x -= lean.x * at.y + lean.y;
  vec2 d = (floor(at / scale) + 0.5 - glow.xy) / glow.zw;
  float q = max(0.0, 1.0 - dot(d, d));
  float g = floor(q * q * ${STEPS.toFixed(1)} + 0.5) / ${STEPS.toFixed(1)};
  colour.rgb += (colour.rgb * ${LIGHT.brighten.toFixed(2)} + colour.a * ${LIGHT.tint.toFixed(2)}) * light * g;
  colour.rgb = min(colour.rgb, vec3(colour.a));
}
/** The people fade out together as the office is arranged (shown 0-1). */
void main() {
  paint();
  colour.rgb = min(colour.rgb * dark, vec3(colour.a));
  lit();
  colour *= shown;
}`;

/** Where the people are drawn: the picture `size`d, `scale` times as big, on a canvas `ratio` canvas pixels to a layout pixel whose top
 *  left is layout pixel `origin` of the picture; what is placed leans by `lean`. */
export type Frame = { size: [number, number]; scale: number; ratio: number; lean: LeanBy; origin: [number, number] };

/** The room the people stand in: its drawing's ids and depths (`info`, rows from the bottom), its objects' flags (cover.ts) and their
 *  tags' numbers. */
export type Room = { info: WebGLTexture | null; flags: WebGLTexture | null; tags: ReadonlyMap<string, number> };

/** What one drawing of the people takes: `shown`, how much they show (0-1), as they fade out for the office to be arranged. */
/** `beat`: the time (ms, performance.now) a working screen's light on someone beats at (monitors.tsx beatAt); null steady. */
type Drawing = { sprites: readonly Sprite[]; room: Room; frame: Frame; now: number; shown?: number; beat?: number | null };

/** The frame of `frames` shown at `now` (ms), and when the next one is due. With `idle`, it holds the first frame and plays the `n` once
 *  in each stretch of about `idle` ms, at a point in it that looks random, its own for each stretch and `phase`. */
export function frameAt({ n, ms, phase, idle }: NonNullable<Sprite['frames']>, now: number): { col: number; until: number } {
  const k = Math.floor((now + phase) / ms);
  const at = (step: number) => step * ms - phase;
  if (!idle) return { col: ((k % n) + n) % n, until: at(k + 1) };
  const hold = Math.max(0, Math.round(idle / ms));
  const span = hold + n;
  const c = Math.floor(k / span);
  const start = (cycle: number) => cycle * span + (scatter(cycle, phase) % (hold + 1));
  const s = start(c);
  if (k < s) return { col: 0, until: at(s + 1) };
  if (k < s + n) return { col: k - s, until: at(k + 1) };
  return { col: 0, until: at(start(c + 1) + 1) };
}

/** A whole number that looks random, the same for the same `a` and `b`. */
function scatter(a: number, b: number): number {
  let h = Math.imul(a ^ 0x9e3779b9, 0x85ebca6b) ^ Math.imul(b | 0, 0xc2b2ae35);
  h ^= h >>> 15;
  h = Math.imul(h, 0x2c1b3c6d);
  h ^= h >>> 12;
  return h >>> 0;
}

/** The people's pass on `gl`; `loaded` hears when a sheet it waited for has come. */
export function spritePassOf(gl: WebGL2RenderingContext, loaded: () => void) {
  const made = programOf(gl, VERTEX, FRAGMENT);
  const { program } = made;
  const corners = cornersOf(gl, program, 0);
  const places = new Map<string, WebGLUniformLocation | null>();
  const where = (name: string) => {
    if (!places.has(name)) places.set(name, gl.getUniformLocation(program, name));
    return places.get(name)!;
  };
  /** Resolves once the program is compiled; drawing before then would hold the page till it is. */
  const ready = readyOf([made]);
  /** Each sheet once loaded, with its size and its pixel-art enlargement (0 for a picture that is not pixel art); null while it loads. */
  const sheets = new Map<string, { t: WebGLTexture; w: number; h: number; up: number } | null>();
  /** `per`: the picture's pixels to a sheet pixel, for pixel art enlarged that many times. */
  const upload = (key: string, img: HTMLImageElement | HTMLCanvasElement, per = 0) => {
    if (!sheets.has(key)) return;
    const t = gl.createTexture();
    bindOn(gl, 0, t);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
    for (const p of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T]) gl.texParameteri(gl.TEXTURE_2D, p, gl.CLAMP_TO_EDGE);
    unpack(gl, { premultiply: true });
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, img);
    gl.generateMipmap(gl.TEXTURE_2D);
    sheets.set(key, { t, w: img.width / Math.max(per, 1), h: img.height / Math.max(per, 1), up: per });
    loaded();
  };
  /** The sheet at `url`, worn by `look` when it is a person's (dress.ts). */
  const sheetOf = (url: string, look?: AgentLook) => {
    const key = look ? `${url}#${lookKey(look)}` : url;
    if (sheets.has(key)) return sheets.get(key) ?? null;
    sheets.set(key, null);
    if (look) {
      dressed(url, look).then(
        (c) => upload(key, c, UP),
        (e: unknown) => {
          sheets.delete(key); // asked again on a later draw
          console.error(e);
        },
      );
      // Its walks too, so one getting up to walk shows at once instead of only once they have come.
      if (look.head !== OWN.head) for (const walk of WALK_URLS) sheetOf(walk, look);
      return null;
    }
    const img = new Image();
    img.onload = () => upload(key, img);
    img.src = url;
    return null;
  };
  /** One sprite's rule, as the shader takes it: its probe, placed from where the camera stood, leant to where the room is drawn now. */
  const rule = (s: Sprite, room: Room, { size, scale, lean }: Frame) => {
    const r = s.rule;
    gl.uniform1i(where('ruled'), r ? 1 : 0);
    if (!r) return;
    const [px, py] = r.probe ? [Math.round(r.probe[0] + lean.skew * r.probe[1] + lean.shift / scale), Math.round(r.probe[1])] : [-1, -1];
    const off = px < 0 || py < 0 || px >= size[0] || py >= size[1];
    // A probe off the picture finds nothing there: as far as can be.
    gl.uniform2f(where('line'), r.a + (r.probe && off ? FARTHEST : 0), r.b);
    gl.uniform2i(where('probe'), off ? -1 : px, off ? -1 : py);
    gl.uniform1i(where('tag'), (r.tag && room.tags.get(r.tag)) || 0);
    gl.uniform1i(where('skip'), r.skip ?? 0);
    gl.uniform1i(where('see'), r.see ? 1 : 0);
  };
  /** Draws `sprites`, back to front, at `now` (ms, Date.now), over what the canvas holds. `moving` while one of them still moves (a cheer),
   *  `next` when one steps to its next frame (ms, Date.now; Infinity for none). */
  const draw = ({ sprites, room, frame, now, shown = 1, beat = null }: Drawing): { moving: boolean; next: number } => {
    const { size, scale, ratio, lean, origin } = frame;
    const [w0, h0] = [gl.drawingBufferWidth, gl.drawingBufferHeight];
    gl.useProgram(program);
    for (const [n, name] of ['sheet', 'info', 'flags'].entries()) gl.uniform1i(where(name), n);
    corners.bind();
    bindOn(gl, 1, room.info);
    bindOn(gl, 2, room.flags);
    const r0 = (ratio * w0) / gl.canvas.width;
    gl.uniform2f(where('size'), ...size);
    gl.uniform1f(where('scale'), scale);
    gl.uniform1f(where('ratio'), r0);
    gl.uniform2f(where('lean'), lean.skew, lean.shift);
    gl.uniform2f(where('origin'), ...origin);
    gl.uniform2f(where('canvas'), w0, h0);
    gl.uniform1f(where('height'), h0);
    gl.uniform1f(where('seeThrough'), 1 - SEE_THROUGH);
    gl.uniform1f(where('shown'), shown);
    let [moving, next] = [false, Infinity];
    for (const s of sprites) {
      const sheet = sheetOf(s.url, s.look) ?? (s.until ? sheetOf(s.until, s.look) : null);
      if (!sheet) continue;
      bindOn(gl, 0, sheet.t);
      gl.uniform1f(where('up'), sheet.up);
      const up = s.hop === undefined ? 0 : hopAt(now - s.hop);
      moving ||= s.hop !== undefined && now - s.hop < CHEER_MS;
      const shown = Math.max(0, Math.min(s.box.h, s.shown ?? s.box.h));
      gl.uniform4f(where('box'), s.box.x, s.box.y + up, s.box.w, shown);
      const step = s.frames ? frameAt(s.frames, now) : { col: 0, until: Infinity };
      next = Math.min(next, step.until);
      const x0 = s.cell.x + step.col * s.cell.w;
      const [u0, u1] = s.flip ? [x0 + s.cell.w, x0] : [x0, x0 + s.cell.w];
      gl.uniform4f(where('cell'), u0 / sheet.w, s.cell.y / sheet.h, (u1 - u0) / sheet.w, (s.cell.h * (shown / s.box.h)) / sheet.h);
      rule(s, room, frame);
      const g = s.glow;
      gl.uniform4f(where('glow'), g?.cx ?? 0, g?.cy ?? 0, g?.rx ?? 0, g?.ry ?? 0);
      const bright = g?.beat && beat !== null ? beatAt(s.key, beat) : 1;
      gl.uniform3f(where('light'), ...(SCREEN.map((c) => c * bright) as [number, number, number]));
      gl.uniform3f(where('dark'), ...(s.dark ?? NO_DARK));
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    }
    return { moving, next };
  };
  const dispose = () => {
    for (const v of sheets.values()) if (v) gl.deleteTexture(v.t);
    sheets.clear();
    corners.dispose();
    gl.deleteProgram(program);
  };
  return { ready, draw, dispose };
}
export type SpritePass = ReturnType<typeof spritePassOf>;
