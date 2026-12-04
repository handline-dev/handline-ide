// A picture shown on a canvas of its own at the screen's pixels by the graphics card: each screen pixel takes the picture pixel under it,
// nearest-neighbour, the rows leant across as the walk leans the rest of the office (pan.ts), so it stays crisp at any zoom and lean. A
// moving screen's pixels (monitors.tsx), found by their object ids, take the frame of the moment from its strip instead.
import { FLAGS_W, type Pixels } from '#src/town/cover.ts';
import type { Lit } from '#src/town/monitors.tsx';

/** The most shadows a picture darkens. */
const SHADOWS = 64;
/** The most moving screens a picture shows. The shadows and screens take 3 uniform vectors in all a piece, near the 224 a fragment
 *  shader is sure of: raise either only with the other lowered. */
const SCREENS = 64;

const VERTEX = `#version 300 es
in vec2 corner;
void main() { gl_Position = vec4(corner, 0.0, 1.0); }`;

const FRAGMENT = `#version 300 es
precision highp float;
uniform sampler2D picture;
uniform vec2 size;
uniform float scale;
uniform float ratio;
uniform vec2 lean;
uniform float height;
uniform float pad;
uniform int shadows;
uniform vec4 shadow[${SHADOWS}];
uniform vec3 shade;
uniform sampler2D ids;
uniform sampler2D flags;
uniform sampler2D atlas;
uniform int screens;
uniform ivec4 screenBox[${SCREENS}];
uniform ivec3 screenAt[${SCREENS}];
out vec4 colour;
/** The frame of the moment where p is a moving screen's pixel (screenAt: its tag's number and the frame's top left in the atlas). */
void screen(ivec2 p) {
  int id = int(dot(round(texelFetch(ids, p, 0).rgb * 255.0), vec3(65536.0, 256.0, 1.0)));
  if (id == 0) return;
  vec4 f = texelFetch(flags, ivec2(id % ${FLAGS_W}, id / ${FLAGS_W}), 0) * 255.0;
  int tag = int(round(f.g)) * 256 + int(round(f.b));
  if (tag == 0) return;
  for (int k = 0; k < screens; k++) {
    if (screenAt[k].x != tag) continue;
    ivec2 q = p - screenBox[k].xy;
    if (q.x >= 0 && q.y >= 0 && q.x < screenBox[k].z && q.y < screenBox[k].w) colour = texelFetch(atlas, screenAt[k].yz + q, 0);
    return;
  }
}
void main() {
  // The canvas pixel in the office's layout pixels, top-down, from the picture's left edge; then back before the lean, then in the
  // picture's pixels.
  vec2 at = vec2(gl_FragCoord.x, height - gl_FragCoord.y) / ratio - vec2(pad, 0.0);
  at.x -= lean.x * at.y + lean.y;
  ivec2 p = ivec2(floor(at / scale));
  if (p.x < 0 || p.y < 0 || p.x >= int(size.x) || p.y >= int(size.y)) { colour = vec4(0.0); return; }
  colour = texelFetch(picture, p, 0);
  if (screens > 0) screen(p);
  // Under a standing person, the floor darkened as one picture pixel each.
  for (int k = 0; k < shadows; k++) {
    vec2 d = (vec2(p) - shadow[k].xy) / shadow[k].zw;
    if (dot(d, d) <= 1.0) { colour.rgb *= shade; break; }
  }
}`;

/** How the office's rows lean: `skew` layout pixels across per pixel down and `shift` across at the top (pan.ts). */
export type LeanBy = { skew: number; shift: number };

/** A soft dark oval on the floor: its middle and its two half widths, in picture pixels. */
export type Shadow = { cx: number; cy: number; rx: number; ry: number };

/** How big a picture is drawn: see PixelView.draw. */
export type DrawAt = { scale: number; ratio: number; lean: LeanBy; pad: number };

export type PixelView = {
  /** The picture to show, at its own size, with `shadows` darkening it `shade` (0-1 a colour) times. */
  show: (source: Pixels, shadows?: readonly Shadow[], shade?: [number, number, number]) => void;
  /** Draws it `scale` times as big, leant by `lean`, on a canvas `ratio` canvas pixels to a layout pixel that reaches `pad` layout
   *  pixels past the picture each side, where its rows lean out. */
  draw: (at: DrawAt) => void;
  /** The moving screens on the picture, none when null; the next draw shows them. */
  lit: (lit: Lit | null) => void;
  /** Where in the atlas the frame each screen shows now starts (in `lit.screens` order); draws again as last drawn. */
  frames: (at: readonly (readonly [number, number])[]) => void;
  dispose: () => void;
};

/** The most canvas pixels a picture is drawn on: past that, the page scales it up the rest of the way, still nearest-neighbour. */
const MOST = 16_000_000;
/** vertexAttribPointer reads the corners as given, not scaled to 0..1. */
const NORMALIZED = false;

/** Canvas pixels to a layout pixel for a picture `w` by `h` layout pixels: the screen's, unless that would take more than MOST. */
export const ratioFor = (w: number, h: number, screen: number) => Math.min(screen, Math.sqrt(MOST / Math.max(1, w * h)));

/** A program of `vertex` and `fragment`, in use. */
export function programOf(gl: WebGL2RenderingContext, vertex: string, fragment: string): WebGLProgram {
  const shader = (kind: number, text: string) => {
    const s = gl.createShader(kind)!;
    gl.shaderSource(s, text);
    gl.compileShader(s);
    return s;
  };
  const program = gl.createProgram();
  const made = [shader(gl.VERTEX_SHADER, vertex), shader(gl.FRAGMENT_SHADER, fragment)];
  for (const s of made) gl.attachShader(program, s);
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS))
    console.warn('town: shader', made.map((s) => gl.getShaderInfoLog(s)).join(' '), gl.getProgramInfoLog(program));
  for (const s of made) gl.deleteShader(s);
  gl.useProgram(program);
  return program;
}

export function pixelViewOf(canvas: HTMLCanvasElement): PixelView | null {
  const gl = canvas.getContext('webgl2', { premultipliedAlpha: true, antialias: false });
  if (!gl) return null;
  const program = programOf(gl, VERTEX, FRAGMENT);
  const corners = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, corners);
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
  const at = gl.getAttribLocation(program, 'corner');
  gl.enableVertexAttribArray(at);
  gl.vertexAttribPointer(at, 2, gl.FLOAT, NORMALIZED, 0, 0);
  const places = new Map<string, WebGLUniformLocation | null>();
  const where = (name: string) => {
    if (!places.has(name)) places.set(name, gl.getUniformLocation(program, name));
    return places.get(name)!;
  };
  /** A texture of exact pixels on unit `n`, bound there to be filled; packed values (`packed`) go in untouched. */
  const textures: WebGLTexture[] = [];
  const onUnit = (n: number, { packed = false } = {}) => {
    gl.activeTexture(gl.TEXTURE0 + n);
    textures[n] ??= gl.createTexture();
    gl.bindTexture(gl.TEXTURE_2D, textures[n]);
    for (const p of [gl.TEXTURE_MIN_FILTER, gl.TEXTURE_MAG_FILTER]) gl.texParameteri(gl.TEXTURE_2D, p, gl.NEAREST);
    gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, !packed);
    gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, packed ? gl.NONE : gl.BROWSER_DEFAULT_WEBGL);
  };
  for (const [n, name] of ['picture', 'ids', 'flags', 'atlas'].entries()) gl.uniform1i(where(name), n);
  let size = [0, 0];
  let [w0, h0] = [0, 0];
  let screens: Lit['screens'] = [];
  let last: (() => void) | null = null;
  const draw = ({ scale, ratio, lean, pad }: DrawAt) => {
    const [w, h] = [Math.round((size[0] * scale + 2 * pad) * ratio), Math.round(size[1] * scale * ratio)];
    if (canvas.width !== w || canvas.height !== h) [canvas.width, canvas.height] = [w, h];
    // The browser may grant less than asked.
    [w0, h0] = [gl.drawingBufferWidth, gl.drawingBufferHeight];
    gl.viewport(0, 0, w0, h0);
    gl.uniform2f(where('size'), size[0], size[1]);
    gl.uniform1f(where('scale'), scale);
    gl.uniform1f(where('ratio'), (ratio * w0) / w);
    gl.uniform2f(where('lean'), lean.skew, lean.shift);
    gl.uniform1f(where('height'), h0);
    gl.uniform1f(where('pad'), pad);
    gl.clearColor(0, 0, 0, 0);
    gl.clear(gl.COLOR_BUFFER_BIT);
    gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
  };
  return {
    show: (source, shadows = [], shade = [1, 1, 1]) => {
      onUnit(0);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, source);
      size = [source.width, source.height];
      const kept = shadows.slice(0, SHADOWS);
      gl.uniform1i(where('shadows'), kept.length);
      if (kept.length)
        gl.uniform4fv(
          where('shadow'),
          kept.flatMap((s) => [s.cx, s.cy, s.rx, s.ry]),
        );
      gl.uniform3f(where('shade'), ...shade);
    },
    draw: (at) => {
      last = () => draw(at);
      last();
    },
    lit: (lit) => {
      screens = lit?.screens.slice(0, SCREENS) ?? [];
      gl.uniform1i(where('screens'), screens.length);
      if (!lit || !screens.length) return;
      onUnit(1, { packed: true });
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, lit.ids);
      onUnit(2, { packed: true });
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, FLAGS_W, lit.flags.length / 4 / FLAGS_W, 0, gl.RGBA, gl.UNSIGNED_BYTE, lit.flags);
      onUnit(3);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, lit.atlas);
      gl.uniform4iv(
        where('screenBox'),
        screens.flatMap((s) => [s.box.x, s.box.y, s.box.w, s.box.h]),
      );
    },
    frames: (at) => {
      if (!screens.length) return;
      gl.uniform3iv(
        where('screenAt'),
        screens.flatMap((s, k) => [s.tag, ...(at[k] ?? [s.strips.scroll.x, 0])]),
      );
      last?.();
    },
    dispose: () => {
      for (const t of textures) gl.deleteTexture(t);
      gl.deleteBuffer(corners);
      gl.deleteProgram(program);
      // Let go of the context itself: the page keeps only a few, and drops the oldest, the office's own drawing's among them.
      gl.getExtension('WEBGL_lose_context')?.loseContext();
    },
  };
}
