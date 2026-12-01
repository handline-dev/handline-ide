// A picture shown on a canvas of its own at the screen's pixels by the graphics card: each screen pixel takes the picture pixel under it,
// nearest-neighbour, the rows leant across as the walk leans the rest of the office (pan.ts), so it stays crisp at any zoom and lean.

/** The most shadows a picture darkens. */
const SHADOWS = 64;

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
out vec4 colour;
void main() {
  // The canvas pixel in the office's layout pixels, top-down, from the picture's left edge; then back before the lean, then in the
  // picture's pixels.
  vec2 at = vec2(gl_FragCoord.x, height - gl_FragCoord.y) / ratio - vec2(pad, 0.0);
  at.x -= lean.x * at.y + lean.y;
  ivec2 p = ivec2(floor(at / scale));
  if (p.x < 0 || p.y < 0 || p.x >= int(size.x) || p.y >= int(size.y)) { colour = vec4(0.0); return; }
  colour = texelFetch(picture, p, 0);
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

export type PixelView = {
  /** The picture to show, at its own size, with `shadows` darkening it `shade` (0-1 a colour) times. */
  show: (source: HTMLCanvasElement, shadows?: readonly Shadow[], shade?: [number, number, number]) => void;
  /** Draws it `scale` times as big, leant by `lean`, on a canvas `ratio` canvas pixels to a layout pixel that reaches `pad` layout
   *  pixels past the picture each side, where its rows lean out. */
  draw: (scale: number, ratio: number, lean: LeanBy, pad: number) => void;
  dispose: () => void;
};

/** The most canvas pixels a picture is drawn on: past that, the page scales it up the rest of the way, still nearest-neighbour. */
const MOST = 16_000_000;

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
  gl.vertexAttribPointer(at, 2, gl.FLOAT, false, 0, 0);
  const texture = gl.createTexture();
  gl.bindTexture(gl.TEXTURE_2D, texture);
  for (const p of [gl.TEXTURE_MIN_FILTER, gl.TEXTURE_MAG_FILTER]) gl.texParameteri(gl.TEXTURE_2D, p, gl.NEAREST);
  gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true);
  const where = (name: string) => gl.getUniformLocation(program, name);
  let size = [0, 0];
  let [w0, h0] = [0, 0];
  return {
    show: (source, shadows = [], shade = [1, 1, 1]) => {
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
    draw: (scale, ratio, lean, pad) => {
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
    },
    dispose: () => {
      gl.deleteTexture(texture);
      gl.deleteBuffer(corners);
      gl.deleteProgram(program);
      // Let go of the context itself: the page keeps only a few, and drops the oldest, the office's own drawing's among them.
      gl.getExtension('WEBGL_lose_context')?.loseContext();
    },
  };
}
