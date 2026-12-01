// A picture shown on a canvas of its own at the screen's pixels by the graphics card: each screen pixel takes the picture pixel under it,
// nearest-neighbour, the rows leant across as the walk leans the rest of the office (pan.ts), so it stays crisp at any zoom and lean.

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
out vec4 colour;
void main() {
  // The canvas pixel in the office's layout pixels, top-down, from the picture's left edge; then back before the lean, then in the
  // picture's pixels.
  vec2 at = vec2(gl_FragCoord.x, height - gl_FragCoord.y) / ratio - vec2(pad, 0.0);
  at.x -= lean.x * at.y + lean.y;
  ivec2 p = ivec2(floor(at / scale));
  if (p.x < 0 || p.y < 0 || p.x >= int(size.x) || p.y >= int(size.y)) { colour = vec4(0.0); return; }
  colour = texelFetch(picture, p, 0);
}`;

/** How the office's rows lean: `skew` layout pixels across per pixel down and `shift` across at the top (pan.ts). */
export type LeanBy = { skew: number; shift: number };

export type PixelView = {
  /** The picture to show, at its own size. */
  show: (source: HTMLCanvasElement) => void;
  /** Draws it `scale` times as big, leant by `lean`, on a canvas `ratio` canvas pixels to a layout pixel that reaches `pad` layout
   *  pixels past the picture each side, where its rows lean out. */
  draw: (scale: number, ratio: number, lean: LeanBy, pad: number) => void;
  dispose: () => void;
};

/** The most canvas pixels a picture is drawn on: past that, the page scales it up the rest of the way, still nearest-neighbour. */
const MOST = 16_000_000;

/** Canvas pixels to a layout pixel for a picture `w` by `h` layout pixels: the screen's, unless that would take more than MOST. */
export const ratioFor = (w: number, h: number, screen: number) => Math.min(screen, Math.sqrt(MOST / Math.max(1, w * h)));

export function pixelViewOf(canvas: HTMLCanvasElement): PixelView | null {
  const gl = canvas.getContext('webgl2', { premultipliedAlpha: true, antialias: false });
  if (!gl) return null;
  const shader = (kind: number, text: string) => {
    const s = gl.createShader(kind)!;
    gl.shaderSource(s, text);
    gl.compileShader(s);
    return s;
  };
  const program = gl.createProgram();
  gl.attachShader(program, shader(gl.VERTEX_SHADER, VERTEX));
  gl.attachShader(program, shader(gl.FRAGMENT_SHADER, FRAGMENT));
  gl.linkProgram(program);
  gl.useProgram(program);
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
    show: (source) => {
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, source);
      size = [source.width, source.height];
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
