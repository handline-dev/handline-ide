// People drawn by the graphics card on a canvas of their own over the room's picture, at the screen's pixels and leant as it is
// (pixelView.ts): each a quad of its sheet, smoothly scaled, and wherever the room's pixel under it stands in front of it (cover.ts), not
// drawn there, so the room shows through; a wall in front of the founder lets it show faintly.
import { FLAGS_W, hopAt, type Cover, type Sprite } from '#src/town/cover.ts';
import { CHEER_MS } from '#src/town/cheers.ts';
import { programOf, type LeanBy } from '#src/town/pixelView.ts';
import { SEE_THROUGH } from '#src/town/palette.ts';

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
uniform sampler2D sheet;
uniform sampler2D ids;
uniform sampler2D depths;
uniform sampler2D flags;
uniform vec2 size;
uniform float scale;
uniform float ratio;
uniform vec2 lean;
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
float unpack(sampler2D t, ivec2 p) { return dot(round(texelFetch(t, p, 0).rgb * 255.0), vec3(65536.0, 256.0, 1.0)); }
void main() {
  // The finer of the two sheet sizes nearest the screen's, smoothly scaled from there: crisp as the browser draws a picture.
  vec2 texels = uv * vec2(textureSize(sheet, 0));
  float across = max(length(dFdx(texels)), length(dFdy(texels)));
  colour = textureLod(sheet, uv, max(0.0, floor(log2(across))));
  if (colour.a == 0.0 || !ruled) return;
  vec2 at = vec2(gl_FragCoord.x, height - gl_FragCoord.y) / ratio + origin;
  at.x -= lean.x * at.y + lean.y;
  ivec2 p = ivec2(floor(at / scale));
  if (p.x < 0 || p.y < 0 || p.x >= int(size.x) || p.y >= int(size.y)) return;
  int id = int(unpack(ids, p));
  if (id == 0) return;
  vec4 f = texelFetch(flags, ivec2(id % ${FLAGS_W}, id / ${FLAGS_W}), 0) * 255.0;
  int bits = int(round(f.r));
  if ((bits & skip) != 0) return;
  float near = line.x + line.y * float(p.y) + (probe.x >= 0 ? unpack(depths, probe) / 1024.0 : 0.0);
  bool mine = tag > 0 && int(round(f.g)) * 256 + int(round(f.b)) == tag;
  if (!mine && unpack(depths, p) / 1024.0 >= near) return;
  if (see && (bits & 4) != 0) colour *= seeThrough;
  else discard;
}`;

/** The depth packed where nothing is drawn, in metres. */
const FARTHEST = 16_777_215 / 1024;
/** vertexAttribPointer reads the corners as given, not scaled to 0..1. */
const NORMALIZED = false;

/** Where the people are drawn: the picture `size`d, `scale` times as big and leant by `lean`, on a canvas `ratio` canvas pixels to a layout
 *  pixel showing `view` layout pixels from `at` (its top left, leant, from the picture's). */
export type Frame = { size: [number, number]; scale: number; ratio: number; lean: LeanBy; at: [number, number]; view: [number, number] };

export type SpriteView = {
  /** The room's ids and depths to hide people by; drawn again (`fresh`) or another. */
  cover: (cover: Cover | null) => void;
  /** Draws `sprites`, back to front, at `now` (ms, Date.now); true while one of them still moves (a cheer), to draw again next frame. */
  draw: (sprites: readonly Sprite[], frame: Frame, now: number) => boolean;
  dispose: () => void;
};

/** The people's view on `canvas`; `loaded` hears when a sheet it waited for has come. */
export function spriteViewOf(canvas: HTMLCanvasElement, loaded: () => void): SpriteView | null {
  const gl = canvas.getContext('webgl2', { premultipliedAlpha: true, antialias: false });
  if (!gl) return null;
  const program = programOf(gl, VERTEX, FRAGMENT);
  const corners = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, corners);
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([0, 0, 1, 0, 0, 1, 1, 1]), gl.STATIC_DRAW);
  const at = gl.getAttribLocation(program, 'corner');
  gl.enableVertexAttribArray(at);
  gl.vertexAttribPointer(at, 2, gl.FLOAT, NORMALIZED, 0, 0);
  gl.enable(gl.BLEND);
  gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
  const where = (name: string) => gl.getUniformLocation(program, name);
  const unit = (name: string, n: number) => gl.uniform1i(where(name), n);
  for (const [n, name] of ['sheet', 'ids', 'depths', 'flags'].entries()) unit(name, n);
  /** A texture on unit `n`, each pixel its own value (`exact`) or smoothly scaled. */
  const textureOn = (n: number, { exact }: { exact: boolean }) => {
    const t = gl.createTexture();
    gl.activeTexture(gl.TEXTURE0 + n);
    gl.bindTexture(gl.TEXTURE_2D, t);
    const [min, mag] = exact ? [gl.NEAREST, gl.NEAREST] : [gl.LINEAR_MIPMAP_LINEAR, gl.LINEAR];
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, min);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, mag);
    for (const p of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T]) gl.texParameteri(gl.TEXTURE_2D, p, gl.CLAMP_TO_EDGE);
    return t;
  };
  const room = { ids: textureOn(1, { exact: true }), depths: textureOn(2, { exact: true }), flags: textureOn(3, { exact: true }) };
  let tags: ReadonlyMap<string, number> = new Map();
  let has = false;
  /** Packed values go in as they are: no colour change, no alpha multiplied in. */
  const exactly = (on: boolean) => {
    gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, !on);
    gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, on ? gl.NONE : gl.BROWSER_DEFAULT_WEBGL);
  };
  /** Each sheet once loaded, with its size; null while it loads. */
  const sheets = new Map<string, { t: WebGLTexture; w: number; h: number } | null>();
  const sheetOf = (url: string) => {
    if (sheets.has(url)) return sheets.get(url) ?? null;
    sheets.set(url, null);
    const img = new Image();
    img.onload = () => {
      if (!sheets.has(url)) return;
      const t = textureOn(0, { exact: false });
      exactly(false);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, img);
      gl.generateMipmap(gl.TEXTURE_2D);
      sheets.set(url, { t, w: img.naturalWidth, h: img.naturalHeight });
      loaded();
    };
    img.src = url;
    return null;
  };
  return {
    cover: (cover) => {
      has = !!cover;
      if (!cover) return;
      exactly(true);
      for (const [n, t, src] of [
        [1, room.ids, cover.id],
        [2, room.depths, cover.depth],
      ] as const) {
        gl.activeTexture(gl.TEXTURE0 + n);
        gl.bindTexture(gl.TEXTURE_2D, t);
        gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, src);
      }
      gl.activeTexture(gl.TEXTURE3);
      gl.bindTexture(gl.TEXTURE_2D, room.flags);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, FLAGS_W, cover.flags.length / 4 / FLAGS_W, 0, gl.RGBA, gl.UNSIGNED_BYTE, cover.flags);
      tags = cover.tags;
    },
    draw: (sprites, { size, scale, ratio, lean, at, view }, now) => {
      const [w, h] = [Math.round(view[0] * ratio), Math.round(view[1] * ratio)];
      if (canvas.width !== w || canvas.height !== h) [canvas.width, canvas.height] = [w, h];
      // The browser may grant less than asked.
      const [w0, h0] = [gl.drawingBufferWidth, gl.drawingBufferHeight];
      gl.viewport(0, 0, w0, h0);
      gl.clearColor(0, 0, 0, 0);
      gl.clear(gl.COLOR_BUFFER_BIT);
      gl.uniform2f(where('size'), size[0], size[1]);
      gl.uniform1f(where('scale'), scale);
      gl.uniform1f(where('ratio'), (ratio * w0) / w);
      gl.uniform2f(where('lean'), lean.skew, lean.shift);
      gl.uniform2f(where('origin'), ...at);
      gl.uniform2f(where('canvas'), w0, h0);
      gl.uniform1f(where('height'), h0);
      gl.uniform1f(where('seeThrough'), 1 - SEE_THROUGH);
      gl.activeTexture(gl.TEXTURE0);
      let moving = false;
      for (const s of sprites) {
        const sheet = sheetOf(s.url);
        if (!sheet) continue;
        gl.bindTexture(gl.TEXTURE_2D, sheet.t);
        const up = s.hop === undefined ? 0 : hopAt(now - s.hop);
        moving ||= s.hop !== undefined && now - s.hop < CHEER_MS;
        const shown = Math.max(0, Math.min(s.box.h, s.shown ?? s.box.h));
        const part = shown / s.box.h;
        gl.uniform4f(where('box'), s.box.x, s.box.y + up, s.box.w, shown);
        const [sw, sh] = [sheet.w, sheet.h];
        const [u0, u1] = s.flip ? [s.cell.x + s.cell.w, s.cell.x] : [s.cell.x, s.cell.x + s.cell.w];
        gl.uniform4f(where('cell'), u0 / sw, s.cell.y / sh, (u1 - u0) / sw, (s.cell.h * part) / sh);
        const r = has ? s.rule : undefined;
        gl.uniform1i(where('ruled'), r ? 1 : 0);
        if (r) {
          const [px, py] = r.probe ? r.probe.map(Math.round) : [-1, -1];
          const off = px < 0 || py < 0 || px >= size[0] || py >= size[1];
          // A probe off the picture finds nothing there: as far as can be.
          gl.uniform2f(where('line'), r.a + (r.probe && off ? FARTHEST : 0), r.b);
          gl.uniform2i(where('probe'), off ? -1 : px, off ? -1 : py);
          gl.uniform1i(where('tag'), (r.tag && tags.get(r.tag)) || 0);
          gl.uniform1i(where('skip'), r.skip ?? 0);
          gl.uniform1i(where('see'), r.see ? 1 : 0);
        }
        gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
      }
      return moving;
    },
    dispose: () => {
      for (const t of [...Object.values(room), ...[...sheets.values()].map((v) => v?.t)]) if (t) gl.deleteTexture(t);
      sheets.clear();
      gl.deleteBuffer(corners);
      gl.deleteProgram(program);
      gl.getExtension('WEBGL_lose_context')?.loseContext();
    },
  };
}
