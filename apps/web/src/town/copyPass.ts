// A drawing on the graphics card shown on the canvas at the screen's pixels, nearest-neighbour, so it stays crisp at any zoom; the shadows
// under those standing and the working agents' screens, placed from where the camera stood, lean to where it stands now (pan.ts). A
// screen's pixels, found by their object ids, show the frame of the moment of what its agent does, as bright as its beat (monitors.tsx).
import { FLAGS_W, IS } from '#src/town/cover.ts';
import { bindOn, cornersOf, programOf, readyOf, type LeanBy, type Shadow } from '#src/town/gl.ts';
import { DARK, DIM, KIND_NUMBER, LINES, PAGE, type ScreenAt } from '#src/town/monitors.tsx';

/** The most shadows a picture darkens. */
const SHADOWS = 64;
/** The most moving screens a picture shows. The shadows and screens take about 130 uniform vectors in all, under the 224 a fragment
 *  shader is sure of: raise either only with the other lowered. */
const SCREENS = 32;
/** How much of its beat a working screen's picture takes (monitors.tsx beatAt): less than the light it gives off, so its lines still read. */
const PANEL_BEAT = 0.5;
/** A beat sent as a whole number, of this. */
const BEAT_ONE = 1000;

const VERTEX = `#version 300 es
in vec2 corner;
void main() { gl_Position = vec4(corner, 0.0, 1.0); }`;

/** A screen's frame `f` at (x, y) of a screen w by h: 0 blank, 1 ink, 2 the cursor (the sums of monitors.tsx). */
const PAINTER = `
int lengthOf(int line, int w) { return max(3, (w * (455 + 55 * ((line * 7919) % 13)) + 650) / 1300); }
bool ink(int line, int x, int w) { return x >= 1 && x < lengthOf(line, w) && (x + line * 3) % 6 != 5; }
int painted(int kind, int f, int x, int y, int w, int h) {
  if (kind != ${KIND_NUMBER.type}) return ((y + f) % 2 == 0 && ink(((y + f) / 2) % ${LINES}, x, w)) ? 1 : 0;
  int rows = max(1, (h + 1) / 2);
  int line = 0;
  int start = 0;
  int n = 0;
  for (int l = 0; l < ${LINES}; l++) {
    if (n <= f) { line = l; start = n; }
    n += lengthOf(l, w);
  }
  if (y % 2 != 0) return 0;
  int l = max(0, line - rows + 1) + y / 2;
  if (l > line) return 0;
  int typed = l < line ? lengthOf(l, w) : f - start + 1;
  if (l == line && x == typed) return 2;
  return x < typed && ink(l, x, w) ? 1 : 0;
}`;

const FRAGMENT = `#version 300 es
precision highp float;
precision highp int;
uniform sampler2D picture;
uniform vec2 size;
uniform float scale;
uniform float ratio;
uniform vec2 lean;
uniform float height;
uniform vec2 origin;
uniform float alpha;
uniform int shadows;
uniform vec4 shadow[${SHADOWS}];
uniform vec3 shade;
uniform sampler2D info;
uniform sampler2D flags;
uniform vec3 glow;
uniform int screens;
uniform ivec4 screenBox[${SCREENS}];
uniform ivec4 screenAt[${SCREENS}];
out vec4 colour;
${PAINTER}
ivec2 texel(ivec2 p) { return ivec2(p.x, int(size.y) - 1 - p.y); }
/** The flags of the object the picture shows at p (cover.ts); 0 where it shows none. */
vec4 flagsAt(ivec2 p) {
  int id = int(round(texelFetch(info, texel(p), 0).r));
  return id == 0 ? vec4(0.0) : texelFetch(flags, ivec2(id % ${FLAGS_W}, id / ${FLAGS_W}), 0) * 255.0;
}
/** Where p is a moving screen's pixel, its frame of the moment: r is p where the screens were placed. */
void screen(ivec2 p, ivec2 r) {
  vec4 f = flagsAt(p);
  int tag = int(round(f.g)) * 256 + int(round(f.b));
  if (tag == 0) return;
  for (int k = 0; k < screens; k++) {
    if (screenAt[k].x != tag) continue;
    ivec2 q = r - screenBox[k].xy;
    if (q.x < 0 || q.y < 0 || q.x >= screenBox[k].z || q.y >= screenBox[k].w) return;
    int kind = screenAt[k].y;
    int ink = painted(kind, screenAt[k].z, q.x, q.y, screenBox[k].z, screenBox[k].w);
    bool terminal = kind == ${KIND_NUMBER.terminal};
    float s = ink == 2 ? ${(DIM * DIM).toFixed(4)} : ink == 1 ? (terminal ? 1.0 : ${DIM.toFixed(4)}) : (terminal ? ${DARK.toFixed(4)} : 1.0);
    float page = kind == ${KIND_NUMBER.type} && ink == 0 ? ${PAGE.toFixed(4)} : 0.0;
    float beat = mix(1.0, float(screenAt[k].w) / ${BEAT_ONE.toFixed(1)}, ${PANEL_BEAT.toFixed(2)});
    colour = vec4((glow * s + (1.0 - glow * s) * page) * beat, 1.0);
    return;
  }
}
void main() {
  // The canvas pixel in layout pixels, top-down, from the picture's top left, then in the picture's pixels.
  vec2 at = vec2(gl_FragCoord.x, height - gl_FragCoord.y) / ratio + origin;
  ivec2 p = ivec2(floor(at / scale));
  if (p.x < 0 || p.y < 0 || p.x >= int(size.x) || p.y >= int(size.y)) { colour = vec4(0.0); return; }
  colour = texelFetch(picture, texel(p), 0);
  at.x -= lean.x * at.y + lean.y;
  ivec2 r = ivec2(floor(at / scale));
  if (screens > 0) screen(p, r);
  // Under a standing person, the floor darkened as one picture pixel each: only the floor, so a desk or chair in front of its feet is not.
  bool onFloor = shadows > 0 && (int(round(flagsAt(p).r)) & ${IS.flat}) != 0;
  for (int k = 0; onFloor && k < shadows; k++) {
    vec2 d = (vec2(r) - shadow[k].xy) / shadow[k].zw;
    if (dot(d, d) <= 1.0) { colour.rgb *= shade; break; }
  }
  colour *= alpha;
}`;

/** What a copy shows and how: the `picture` (`size` pixels) drawn `scale` times as big on a canvas `ratio` canvas pixels to a layout pixel
 *  whose top left is layout pixel `origin` of the picture; what was placed leans by `lean`; the whole `alpha` see-through. */
export type Copy = {
  picture: WebGLTexture | null;
  size: [number, number];
  scale: number;
  ratio: number;
  origin: [number, number];
  lean: LeanBy;
  alpha?: number;
  /** Only these picture rows (from the top, the last left out), the rest of the canvas left as it is. */
  rows?: [number, number];
  shadows?: readonly Shadow[];
  shade?: readonly [number, number, number];
  /** The moving screens: found by the drawing's object ids (`info`) and their flags (cover.ts), lit `glow` (0-1 a colour); the ids and flags
   *  also keep the shadows to the floor. */
  screens?: { info: WebGLTexture | null; flags: WebGLTexture | null; glow: readonly number[]; list: readonly ScreenAt[] };
};

export function copyPassOf(gl: WebGL2RenderingContext) {
  const made = programOf(gl, VERTEX, FRAGMENT);
  const { program } = made;
  const corners = cornersOf(gl, program, -1);
  const places = new Map<string, WebGLUniformLocation | null>();
  const where = (name: string) => {
    if (!places.has(name)) places.set(name, gl.getUniformLocation(program, name));
    return places.get(name)!;
  };
  /** Resolves once the program is compiled; drawing before then would hold the page till it is. */
  const ready = readyOf([made]);
  /** Draws `copy` over what the canvas holds. */
  const draw = (copy: Copy) => {
    const [w0, h0] = [gl.drawingBufferWidth, gl.drawingBufferHeight];
    gl.useProgram(program);
    for (const [n, name] of ['picture', 'info', 'flags'].entries()) gl.uniform1i(where(name), n);
    corners.bind();
    bindOn(gl, 0, copy.picture);
    gl.uniform2f(where('size'), ...copy.size);
    gl.uniform1f(where('scale'), copy.scale);
    gl.uniform1f(where('ratio'), (copy.ratio * w0) / gl.canvas.width);
    gl.uniform2f(where('lean'), copy.lean.skew, copy.lean.shift);
    gl.uniform1f(where('height'), h0);
    gl.uniform2f(where('origin'), ...copy.origin);
    gl.uniform1f(where('alpha'), copy.alpha ?? 1);
    const kept = (copy.shadows ?? []).slice(0, SHADOWS);
    gl.uniform1i(where('shadows'), kept.length);
    if (kept.length)
      gl.uniform4fv(
        where('shadow'),
        kept.flatMap((s) => [s.cx, s.cy, s.rx, s.ry]),
      );
    gl.uniform3f(where('shade'), ...(copy.shade ?? [1, 1, 1]));
    const screens = copy.screens?.list.slice(0, SCREENS) ?? [];
    gl.uniform1i(where('screens'), screens.length);
    if (copy.screens) {
      bindOn(gl, 1, copy.screens.info);
      bindOn(gl, 2, copy.screens.flags);
    }
    if (copy.screens && screens.length) {
      gl.uniform3f(where('glow'), ...(copy.screens.glow.map((c) => c / 255) as [number, number, number]));
      gl.uniform4iv(
        where('screenBox'),
        screens.flatMap((s) => [s.box.x, s.box.y, s.box.w, s.box.h]),
      );
      gl.uniform4iv(
        where('screenAt'),
        screens.flatMap((s) => [s.tag, KIND_NUMBER[s.kind], s.frame, Math.round(s.bright * BEAT_ONE)]),
      );
    }
    const rows = copy.rows;
    if (rows) {
      // Canvas rows from the bottom: the picture's lower rows are the canvas's first.
      const rowOf = (r: number) => (r * copy.scale - copy.origin[1]) * copy.ratio * (h0 / gl.canvas.height);
      gl.enable(gl.SCISSOR_TEST);
      gl.scissor(0, Math.floor(h0 - rowOf(rows[1])), w0, Math.ceil(rowOf(rows[1]) - rowOf(rows[0])) + 1);
    }
    gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    if (rows) gl.disable(gl.SCISSOR_TEST);
  };
  const dispose = () => {
    corners.dispose();
    gl.deleteProgram(program);
  };
  return { ready, draw, dispose };
}
export type CopyPass = ReturnType<typeof copyPassOf>;
