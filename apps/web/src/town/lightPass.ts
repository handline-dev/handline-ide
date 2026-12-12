// The light a lit screen casts round it where it faces away from the camera, over the desk and the one at it: a soft glow added onto
// what the canvas holds, in steps a picture pixel each, as pixel art lights. Placed from where the camera stood, it leans to where it stands
// now (pan.ts), as the shadows do (copyPass.ts).
import { cornersOf, programOf, readyOf, type LeanBy, type Shadow } from '#src/town/gl.ts';

/** The most lights a picture shows. */
const LIGHTS = 32;
/** How many steps the glow falls off in. */
const STEPS = 3;

const VERTEX = `#version 300 es
in vec2 corner;
void main() { gl_Position = vec4(corner, 0.0, 1.0); }`;

const FRAGMENT = `#version 300 es
precision highp float;
uniform float scale;
uniform float ratio;
uniform vec2 lean;
uniform float height;
uniform vec2 origin;
uniform int lights;
uniform vec4 light[${LIGHTS}];
uniform vec3 glow;
out vec4 colour;
void main() {
  vec2 at = vec2(gl_FragCoord.x, height - gl_FragCoord.y) / ratio + origin;
  at.x -= lean.x * at.y + lean.y;
  vec2 r = floor(at / scale) + 0.5;
  float g = 0.0;
  for (int k = 0; k < lights; k++) {
    vec2 d = (r - light[k].xy) / light[k].zw;
    float q = 1.0 - dot(d, d);
    if (q > 0.0) g = max(g, q * q);
  }
  g = floor(g * ${STEPS.toFixed(1)} + 0.5) / ${STEPS.toFixed(1)};
  // Added onto the canvas: no alpha, so what is under it stays and only brightens.
  colour = vec4(glow * g, 0.0);
}`;

/** Lights (`cx`, `cy` their middle, `rx`, `ry` how far they reach, in picture pixels) placed as Copy places a picture, `glow` the colour at
 *  their middle (0-1 each). */
export type Lit = {
  scale: number;
  ratio: number;
  origin: [number, number];
  lean: LeanBy;
  lights: readonly Shadow[];
  glow: readonly [number, number, number];
};

export function lightPassOf(gl: WebGL2RenderingContext) {
  const made = programOf(gl, VERTEX, FRAGMENT);
  const { program } = made;
  const corners = cornersOf(gl, program, -1);
  const places = new Map<string, WebGLUniformLocation | null>();
  const where = (name: string) => {
    if (!places.has(name)) places.set(name, gl.getUniformLocation(program, name));
    return places.get(name)!;
  };
  const ready = readyOf([made]);
  /** Adds `lit`'s lights onto the canvas; none, nothing is drawn. */
  const draw = (lit: Lit) => {
    const kept = lit.lights.slice(0, LIGHTS);
    if (!kept.length) return;
    const [w0, h0] = [gl.drawingBufferWidth, gl.drawingBufferHeight];
    gl.useProgram(program);
    corners.bind();
    gl.uniform1f(where('scale'), lit.scale);
    gl.uniform1f(where('ratio'), (lit.ratio * w0) / gl.canvas.width);
    gl.uniform2f(where('lean'), lit.lean.skew, lit.lean.shift);
    gl.uniform1f(where('height'), h0);
    gl.uniform2f(where('origin'), ...lit.origin);
    gl.uniform3f(where('glow'), ...lit.glow);
    gl.uniform1i(where('lights'), kept.length);
    gl.uniform4fv(
      where('light'),
      kept.flatMap((l) => [l.cx, l.cy, l.rx, l.ry]),
    );
    gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
  };
  const dispose = () => {
    corners.dispose();
    gl.deleteProgram(program);
  };
  return { ready, draw, dispose };
}
export type LightPass = ReturnType<typeof lightPassOf>;
