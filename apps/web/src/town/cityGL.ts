// The city drawn live on one canvas the size of its pane, by one graphics context: three.js draws the city from wherever the camera stands
// (live.ts), then onto the canvas at the screen's pixels the city where the camera's framing puts it and the founder over it, hidden where
// the city stands nearer (copyPass.ts, spritePass.ts), all from the same textures, nothing handed over or read back.
import * as THREE from 'three';
import type { Town } from '#src/town/cityPicture.ts';
import { copyPassOf } from '#src/town/copyPass.ts';
import { FLAGS_W, type Sprite } from '#src/town/cover.ts';
import { dataTextureOf, soonOf, textureOf, type LeanBy } from '#src/town/gl.ts';
import { liveOf, rendererOf, type Live } from '#src/town/live.ts';
import { geometryOf } from '#src/town/scene3d.ts';
import { spritePassOf } from '#src/town/spritePass.ts';
import { viewOf, type View } from '#src/town/view.ts';
import { ABOVE_PITCH } from '#src/town/city.ts';
import { cancelFrame, requestFrame } from '#src/town/frames.ts';

/** setSize leaves the canvas's CSS size alone. */
const KEEP_CSS_SIZE = false;
/** Every channel of the canvas is drawn. */
const WRITE = true;
/** The city is drawn from where the camera stands, so nothing on it leans. */
const UPRIGHT = { skew: 0, shift: 0 };
/** The city is drawn again each time the camera moves on by this part of a metre: its nearest rows move about a pixel for it. */
const EYE_STEPS = 16;

/** What the city's canvas shows: `town` seen by a camera across from `eye` metres with its door swung so (`swing`), its top left at `o`
 *  in the pane, drawn `scale` times as big on a canvas of `canvas` pixels, `ratio` to a layout pixel; and `sprites` over it, placed from
 *  where the camera stood before and leaning by `lean` (pan.ts). */
export type CityLook = {
  town: Town;
  eye: number;
  lean: LeanBy;
  swing: Parameters<Live['swing']>[0];
  o: [number, number];
  scale: number;
  ratio: number;
  canvas: [number, number];
  sprites: readonly Sprite[];
  /** How far into evening it is, 0-1 (daylight.ts). */
  evening: number;
  /** How steeply the camera looks down, when not as the city is laid out: the city seen from higher, at the same scale. */
  pitch?: number;
};

/** The city drawn by `renderer`: its scene, its objects' flags, and where the camera stood, the door was and the time of day when last
 *  drawn. */
type Built = {
  town: Town;
  live: Live;
  flags: WebGLTexture;
  /** A picture pixel to a metre, kept whatever the pitch. */
  s: number;
  view: View | null;
  eye: number | null;
  swing: string | null;
  evening: number | null;
  pitch: number | null;
};

/** The city on `canvas`; `lost` hears when the page takes its graphics context away, after which it draws nothing; `shown` hears once,
 *  when the first picture of the city is on the canvas. */
export function cityGLOf(canvas: HTMLCanvasElement, lost: () => void, shown: () => void) {
  const renderer = rendererOf(1, 1, canvas);
  // three.js only draws the city into textures, which take it unconverted.
  renderer.outputColorSpace = THREE.LinearSRGBColorSpace;
  const gl = renderer.getContext() as WebGL2RenderingContext;
  let built: Built | null = null;
  const drop = () => {
    if (!built) return;
    built.live.dispose();
    gl.deleteTexture(built.flags);
    built = null;
  };
  /** `town` made ready to draw, in place of the last. */
  const build = (town: Town): Built => {
    drop();
    const { room, doors, frame, cover } = town;
    // Its pictures are as big as the larger of the city seen as laid out and seen from above, at one scale.
    const { s } = viewOf(room);
    const above = viewOf({ ...room, eye: room.w / 2, pitch: ABOVE_PITCH }, { s });
    const live = liveOf({
      renderer,
      room,
      geometry: geometryOf(room, doors),
      view: { w: Math.max(frame.w, above.w), h: Math.max(frame.h, above.h) },
      doors,
    });
    const flags = dataTextureOf(gl, cover.flags, FLAGS_W);
    renderer.resetState();
    return { town, live, flags, s, view: null, eye: null, swing: null, evening: null, pitch: null };
  };
  let [frame, gone, passes, seen] = [0, false, false, false];
  const onLost = () => {
    gone = true;
    lost();
  };
  canvas.addEventListener('webglcontextlost', onLost);
  const copy = copyPassOf(gl);
  const people = spritePassOf(gl, () => schedule());
  void Promise.all([copy.ready, people.ready]).then(() => {
    passes = true;
    draw();
  });
  const look: Partial<CityLook> = { swing: null, sprites: [], lean: UPRIGHT, evening: 0 };

  const paint = ({ town, live, flags, view }: Built, { o, scale, ratio, canvas: [w, h], sprites, lean }: CityLook) => {
    if (gl.canvas.width !== w || gl.canvas.height !== h) renderer.setSize(w, h, KEEP_CSS_SIZE);
    renderer.setRenderTarget(null);
    gl.viewport(0, 0, gl.drawingBufferWidth, gl.drawingBufferHeight);
    for (const cap of [gl.DEPTH_TEST, gl.CULL_FACE, gl.SCISSOR_TEST, gl.STENCIL_TEST]) gl.disable(cap);
    gl.colorMask(WRITE, WRITE, WRITE, WRITE);
    gl.enable(gl.BLEND);
    gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
    gl.clearColor(0, 0, 0, 0);
    gl.clear(gl.COLOR_BUFFER_BIT);
    const at = {
      size: [view?.w ?? town.frame.w, view?.h ?? town.frame.h] as [number, number],
      scale,
      ratio,
      origin: [-o[0], -o[1]] as [number, number],
    };
    copy.draw({ ...at, lean: UPRIGHT, picture: textureOf(renderer, live.shaded) });
    const room = { info: textureOf(renderer, live.info), flags, tags: town.cover.tags };
    const { moving } = people.draw({ sprites, room, frame: { ...at, lean }, now: Date.now() });
    // three.js takes no VAO bound as its own, so none is left bound.
    gl.bindVertexArray(null);
    renderer.resetState();
    return moving;
  };

  function draw() {
    cancelFrame(frame);
    frame = 0;
    const { town, eye } = look;
    const placed = !!(look.o && look.scale && look.ratio && look.canvas);
    const ready = passes && !gone;
    if (!ready || !town || eye === undefined || !placed) return;
    const b = built?.town === town ? built : (built = build(town));
    const swing = JSON.stringify(look.swing);
    const at = Math.round(eye * EYE_STEPS) / EYE_STEPS;
    const evening = look.evening ?? 0;
    const pitch = look.pitch ?? town.room.pitch ?? null;
    if (b.eye !== at || b.swing !== swing || b.evening !== evening || b.pitch !== pitch) {
      b.live.swing(look.swing ?? null);
      b.live.evening(evening);
      b.evening = evening;
      b.view = viewOf({ ...town.room, eye: at, pitch: pitch ?? undefined }, pitch === (town.room.pitch ?? null) ? {} : { s: b.s });
      b.live.draw(b.view);
      [b.eye, b.swing, b.pitch] = [at, swing, pitch];
    }
    if (paint(b, look as CityLook)) schedule();
    if (!seen) {
      seen = true;
      shown();
    }
  }
  const drawSoon = soonOf(draw, () => gone);
  function schedule() {
    // Its own animations step with the rest of the town, and are drawn with what that sets.
    if (!gone)
      frame ||= requestFrame(() => {
        frame = 0;
        drawSoon();
      });
  }

  return {
    /** Shows `change` in this frame, so the canvas moves with what the page places over it. */
    set: (change: Partial<CityLook>) => {
      Object.assign(look, change);
      drawSoon();
    },
    dispose: () => {
      canvas.removeEventListener('webglcontextlost', onLost);
      gone = true;
      cancelFrame(frame);
      drop();
      copy.dispose();
      people.dispose();
      renderer.dispose();
      // Let go of the context itself: the page keeps only a few.
      gl.getExtension('WEBGL_lose_context')?.loseContext();
    },
  };
}
export type CityGL = ReturnType<typeof cityGLOf>;
