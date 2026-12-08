// What the town's own passes on the graphics card share: they draw with the context three.js already holds (officeGL.ts), onto the same
// canvas and from the same textures, so no picture leaves the card.
import type * as THREE from 'three';

/** How rows lean: `skew` layout pixels across per pixel down and `shift` across at the top (pan.ts). */
export type LeanBy = { skew: number; shift: number };

/** `draw` once for every change made now, before the page paints: a step of a walk and a commit each set several things at a time, and
 *  each is drawn in the frame it was made, with the page placed by it. Nothing while `gone`. */
export function soonOf(draw: () => void, gone: () => boolean) {
  let pending = false;
  return () => {
    if (pending || gone()) return;
    pending = true;
    queueMicrotask(() => {
      pending = false;
      if (!gone()) draw();
    });
  };
}

/** A soft dark oval on the floor: its middle and its two half widths, in picture pixels. */
export type Shadow = { cx: number; cy: number; rx: number; ry: number };

/** The most canvas pixels a picture is drawn on: past that, the page scales it up the rest of the way, still nearest-neighbour. */
const MOST = 16_000_000;

/** Canvas pixels to a layout pixel for a picture `w` by `h` layout pixels: the screen's, unless that would take more than MOST. */
export const ratioFor = (w: number, h: number, screen: number) => Math.min(screen, Math.sqrt(MOST / Math.max(1, w * h)));

/** The scale nearest `scale` at which a picture pixel is a whole number of screen pixels at `screen` to a layout pixel, at least one: pixel
 *  art drawn at it keeps every pixel the same square. With `within`, the nearest not over it, or `scale` itself under one screen pixel. */
export function wholePixels(scale: number, screen: number, how: 'nearest' | 'within'): number {
  if (how === 'within') return scale * screen < 1 ? scale : Math.floor(scale * screen + 1e-9) / screen;
  return Math.max(1, Math.round(scale * screen)) / screen;
}

/** A program of `vertex` and `fragment`, being compiled: `ready` says when it is, `check` warns of a failure then. */
export function programOf(gl: WebGL2RenderingContext, vertex: string, fragment: string) {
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
  // Asked only once it is ready (readyOf), so linking never holds the page.
  const parallel = gl.getExtension('KHR_parallel_shader_compile');
  const ready = () => !parallel || (gl.getProgramParameter(program, parallel.COMPLETION_STATUS_KHR) as boolean);
  const check = () => {
    if (!gl.getProgramParameter(program, gl.LINK_STATUS))
      console.warn('town: shader', made.map((s) => gl.getShaderInfoLog(s)).join(' '), gl.getProgramInfoLog(program));
    for (const s of made) gl.deleteShader(s);
  };
  return { program, ready, check };
}

/** A program of `vertex` and `fragment` to draw with at once: waited for and checked here. */
export function programNow(gl: WebGL2RenderingContext, vertex: string, fragment: string) {
  const made = programOf(gl, vertex, fragment);
  made.check();
  return made.program;
}

/** How often a program not yet ready is asked again, in ms. */
const POLL_MS = 10;

/** Resolves once every one of `programs` is compiled and linked. */
export function readyOf(programs: ReturnType<typeof programOf>[]): Promise<void> {
  return new Promise((resolve) => {
    const poll = () => {
      if (!programs.every((p) => p.ready())) return void setTimeout(poll, POLL_MS);
      for (const p of programs) p.check();
      resolve();
    };
    poll();
  });
}

/** vertexAttribPointer reads the corners as given, not scaled to 0..1. */
const NORMALIZED = false;

/** A program's `corner` attribute fed a unit square's corners, (`from`, `from`) to (1, 1), as a triangle strip, in a vertex array of its
 *  own so three.js's are left alone. */
export function cornersOf(gl: WebGL2RenderingContext, program: WebGLProgram, from: number) {
  const vao = gl.createVertexArray();
  gl.bindVertexArray(vao);
  const buffer = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([from, from, 1, from, from, 1, 1, 1]), gl.STATIC_DRAW);
  const at = gl.getAttribLocation(program, 'corner');
  gl.enableVertexAttribArray(at);
  gl.vertexAttribPointer(at, 2, gl.FLOAT, NORMALIZED, 0, 0);
  gl.bindVertexArray(null);
  return {
    bind: () => gl.bindVertexArray(vao),
    dispose: () => {
      gl.deleteBuffer(buffer);
      gl.deleteVertexArray(vao);
    },
  };
}

/** The graphics card's texture behind three.js's `texture` on `renderer`, once it has been drawn into or uploaded. */
export const textureOf = (renderer: THREE.WebGLRenderer, texture: THREE.Texture) =>
  (renderer.properties.get(texture) as { __webglTexture?: WebGLTexture }).__webglTexture ?? null;

/** `texture` bound on unit `n`. */
export function bindOn(gl: WebGL2RenderingContext, n: number, texture: WebGLTexture | null) {
  gl.activeTexture(gl.TEXTURE0 + n);
  gl.bindTexture(gl.TEXTURE_2D, texture);
}

/** Uploads keep the picture's rows in its own order. */
const ROWS_FROM_BOTTOM = false;

/** How the next upload reads its pixels: as they are, rows from the top, alpha multiplied in when `premultiply`; three.js leaves its
 *  own settings behind. */
export function unpack(gl: WebGL2RenderingContext, { premultiply }: { premultiply: boolean }) {
  gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, ROWS_FROM_BOTTOM);
  gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, premultiply);
  gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, premultiply ? gl.BROWSER_DEFAULT_WEBGL : gl.NONE);
}

/** A texture of `pixels`, RGBA rows `w` wide, each pixel its own value. */
export function dataTextureOf(gl: WebGL2RenderingContext, pixels: Uint8Array, w: number) {
  const t = gl.createTexture();
  gl.bindTexture(gl.TEXTURE_2D, t);
  for (const p of [gl.TEXTURE_MIN_FILTER, gl.TEXTURE_MAG_FILTER]) gl.texParameteri(gl.TEXTURE_2D, p, gl.NEAREST);
  unpack(gl, { premultiply: false });
  gl.pixelStorei(gl.UNPACK_ALIGNMENT, 1);
  gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, w, pixels.length / 4 / w, 0, gl.RGBA, gl.UNSIGNED_BYTE, pixels);
  return t;
}
