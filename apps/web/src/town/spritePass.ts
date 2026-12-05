// People drawn onto their room's canvas at the screen's pixels, each a quad of its sheet, leant from where it was placed (pan.ts); where
// the room's own drawing of ids and depths stands in front of it (cover.ts), not drawn, so the room shows through; a wall in front of the
// founder lets it show faintly.
import { CHEER_MS } from '#src/town/cheers.ts';
import { FLAGS_W, hopAt, type Sprite } from '#src/town/cover.ts';
import { bindOn, cornersOf, programOf, readyOf, unpack, type LeanBy } from '#src/town/gl.ts';
import { SEE_THROUGH } from '#src/town/palette.ts';

/** The depth taken where nothing is drawn, in metres. */
const FARTHEST = 16_777_215 / 1024;

const VERTEX = `#version 300 es
in vec2 corner;
uniform vec4 box;
uniform vec4 cell;
uniform float scale;
uniform float ratio;
uniform vec2 lean;
uniform vec2 origin;
uniform vec2 canvas;
out vec2 uv;
void main() {
  vec2 p = (box.xy + corner * box.zw) * scale;
  p.x += lean.x * p.y + lean.y;
  p = (p - origin) * ratio;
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
in vec2 uv;
out vec4 colour;
/** The room's object id (x) and depth in metres (y) at picture pixel p, top-down. */
vec2 roomAt(ivec2 p) { return texelFetch(info, ivec2(p.x, int(size.y) - 1 - p.y), 0).rg; }
void main() {
  // The finer of the two sheet sizes nearest the screen's, smoothly scaled from there: crisp as the browser draws a picture.
  vec2 texels = uv * vec2(textureSize(sheet, 0));
  float across = max(length(dFdx(texels)), length(dFdy(texels)));
  colour = textureLod(sheet, uv, max(0.0, floor(log2(across))));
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
}`;

/** Where the people are drawn: the picture `size`d, `scale` times as big, on a canvas `ratio` canvas pixels to a layout pixel whose top
 *  left is layout pixel `origin` of the picture; what is placed leans by `lean`. */
export type Frame = { size: [number, number]; scale: number; ratio: number; lean: LeanBy; origin: [number, number] };

/** The room the people stand in: its drawing's ids and depths (`info`, rows from the bottom), its objects' flags (cover.ts) and their
 *  tags' numbers. */
export type Room = { info: WebGLTexture | null; flags: WebGLTexture | null; tags: ReadonlyMap<string, number> };

/** What one drawing of the people takes. */
type Drawing = { sprites: readonly Sprite[]; room: Room; frame: Frame; now: number };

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
  /** Each sheet once loaded, with its size; null while it loads. */
  const sheets = new Map<string, { t: WebGLTexture; w: number; h: number } | null>();
  const sheetOf = (url: string) => {
    if (sheets.has(url)) return sheets.get(url) ?? null;
    sheets.set(url, null);
    const img = new Image();
    img.onload = () => {
      if (!sheets.has(url)) return;
      const t = gl.createTexture();
      bindOn(gl, 0, t);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
      for (const p of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T]) gl.texParameteri(gl.TEXTURE_2D, p, gl.CLAMP_TO_EDGE);
      unpack(gl, { premultiply: true });
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, img);
      gl.generateMipmap(gl.TEXTURE_2D);
      sheets.set(url, { t, w: img.naturalWidth, h: img.naturalHeight });
      loaded();
    };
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
  /** Draws `sprites`, back to front, at `now` (ms, Date.now), over what the canvas holds; true while one of them still moves (a cheer). */
  const draw = ({ sprites, room, frame, now }: Drawing) => {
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
    let moving = false;
    for (const s of sprites) {
      const sheet = sheetOf(s.url);
      if (!sheet) continue;
      bindOn(gl, 0, sheet.t);
      const up = s.hop === undefined ? 0 : hopAt(now - s.hop);
      moving ||= s.hop !== undefined && now - s.hop < CHEER_MS;
      const shown = Math.max(0, Math.min(s.box.h, s.shown ?? s.box.h));
      gl.uniform4f(where('box'), s.box.x, s.box.y + up, s.box.w, shown);
      const [u0, u1] = s.flip ? [s.cell.x + s.cell.w, s.cell.x] : [s.cell.x, s.cell.x + s.cell.w];
      gl.uniform4f(where('cell'), u0 / sheet.w, s.cell.y / sheet.h, (u1 - u0) / sheet.w, (s.cell.h * (shown / s.box.h)) / sheet.h);
      rule(s, room, frame);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    }
    return moving;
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
