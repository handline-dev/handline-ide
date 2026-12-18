// An office drawn live on its canvas by one graphics context: the room and its front wall drawn by three.js from wherever the camera
// stands now (live.ts), then onto the canvas at the screen's pixels the room, the people standing in it and the front wall over them
// (copyPass.ts, spritePass.ts), all from the same textures, nothing handed over or read back. Changes are drawn before the next paint.
import * as THREE from 'three';
import type { Sprite } from '#src/town/cover.ts';
import { buildsOf, type Built } from '#src/town/officeBuilds.ts';
import { copyPassOf, type CopyPass } from '#src/town/copyPass.ts';
import { soonOf, textureOf, type LeanBy, type Shadow } from '#src/town/gl.ts';
import { rendererOf } from '#src/town/live.ts';
import type { Off } from '#src/town/laid.ts';
import { BEAT_MS, beatAt, stillWanted, type ScreenAt } from '#src/town/monitors.tsx';
import type { Plan, Swing } from '#src/town/officeWork.ts';
import { SCREEN_LIT } from '#src/town/furniture.ts';
import { SEE_THROUGH, SHADOW } from '#src/town/palette.ts';
import { DOOR, FRONT } from '#src/town/room.ts';
import { spritePassOf, type SpritePass } from '#src/town/spritePass.ts';
import { viewAt } from '#src/town/view.ts';
import { cancelFrame, requestFrame } from '#src/town/frames.ts';
import { lightOn } from '#src/town/nightLight.ts';

/** setSize leaves the canvas's CSS size alone. */
const KEEP_CSS_SIZE = false;
/** Every channel of the canvas is drawn. */
const WRITE = true;
/** How long the front wall takes to go see-through or back, in ms. */
const FADE_MS = 150;
/** The room is drawn again each time the camera moves on by this part of a metre: its nearest rows move about a pixel for it. */
const EYE_STEPS = 16;

/** What the office's canvas shows: the room laid out by `plan`, the camera across from `eye` metres; drawn `scale` times as big on a
 *  canvas of `canvas` pixels, `ratio` to a layout pixel, whose top left is layout pixel `origin` of the picture; what was placed from
 *  where the camera stood before leans by `lean` (pan.ts). */
export type Look = {
  plan: Plan;
  eye: number;
  scale: number;
  ratio: number;
  origin: [number, number];
  canvas: [number, number];
  lean: LeanBy;
  shadows: readonly Shadow[];
  screens: readonly ScreenAt[];
  sprites: readonly Sprite[];
  /** The door turned so; null shut. */
  swing: Swing;
  /** Someone reaches into the front wall, which then goes see-through. */
  seeThrough: boolean;
  /** The picture rows the front wall takes (from the top, the last left out); null none. */
  wallRows: [number, number] | null;
  /** How far into evening it is, 0-1 (daylight.ts). */
  evening: number;
  /** How steeply the camera looks down, in radians, while it tilts to arrange the office; null as the room has it. */
  pitch: number | null;
  /** How far the floor's squares are shown, 0-1, while the office is arranged. */
  grid: number;
  /** How much the people show, 0-1: they fade out for the office to be arranged. */
  people: number;
  /** The pieces that stand elsewhere than `plan` has them: moved, or taken away, since it was laid out. */
  off: Off;
};

/** `b` onto the renderer's canvas, at `look`'s size: the room, the people in it, the front wall over them, `wallAlpha` see-through, a
 *  working screen's light on a face as bright as its beat at `beat` (ms, performance.now; null steady). `moving` while one of the
 *  people still moves, `next` when one steps to its next frame (ms, Date.now). */
function paint({
  gl,
  renderer,
  passes: { copy, people },
  built: b,
  look,
  wallAlpha,
  beat,
}: {
  gl: WebGL2RenderingContext;
  renderer: THREE.WebGLRenderer;
  passes: { copy: CopyPass; people: SpritePass };
  built: Built;
  look: Look;
  wallAlpha: number;
  beat: number | null;
}) {
  const [w, h] = look.canvas;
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
    size: [b.view.w, b.view.h] as [number, number],
    scale: look.scale,
    ratio: look.ratio,
    origin: look.origin,
    lean: look.lean,
  };
  const info = textureOf(renderer, b.inside.info);
  // A lit screen's lines are placed for the room's own camera: tilted to arrange it, the screens show dark.
  const screens = { info, flags: b.flags, glow: SCREEN_LIT, list: look.pitch === null ? look.screens : [] };
  copy.draw({ ...at, picture: textureOf(renderer, b.inside.shaded), shadows: look.people < 1 ? [] : look.shadows, shade: SHADOW, screens });
  const room = { info, flags: b.flags, tags: b.plan.tags };
  const shown = look.people;
  const sprites = darkened(look.sprites, b.inside.lights, look.evening);
  const drawn = shown > 0 ? people.draw({ sprites, room, frame: at, now: Date.now(), shown, beat }) : { moving: false, next: Infinity };
  const rows = look.wallRows;
  if (rows) copy.draw({ ...at, picture: textureOf(renderer, b.front.shaded), alpha: wallAlpha, rows });
  // three.js takes no VAO bound as its own, so none is left bound.
  gl.bindVertexArray(null);
  renderer.resetState();
  return drawn;
}

/** How high on someone the lights after dark are taken, in metres: about its face, seated. */
const FACE_Y = 0.45;

/** `sprites` darkened `evening` of the way by the dark and the `lights` where each stands. */
function darkened(sprites: readonly Sprite[], lights: Float32Array, evening: number): readonly Sprite[] {
  if (evening <= 0) return sprites;
  return sprites.map((s) => {
    if (!s.at) return s;
    const lit = lightOn(lights, [s.at[0], FACE_Y, s.at[1]]);
    return { ...s, dark: lit.map((v) => 1 + (v - 1) * evening) as [number, number, number] };
  });
}

/** The step of the working screens' beat at `now` (ms, performance.now; null when the viewer asks for less motion) that `b`'s lights are
 *  drawn at: only after dark, the room as its camera has it, for a room with such a light; null steady. */
function beatStep(b: Built, look: Partial<Look>, now: number | null) {
  const dark = (look.evening ?? 0) > 0 && (look.pitch ?? null) === null;
  return b.inside.beats && dark && now !== null ? Math.floor(now / BEAT_MS) : null;
}

/** `b`'s working screens' lights set to their beat at `now` (as beatStep); true when they changed, for the room to be drawn again. */
function beatRoom(b: Built, look: Partial<Look>, now: number | null) {
  const step = beatStep(b, look, now);
  if (b.beat === step) return false;
  b.inside.beat(step === null || now === null ? () => 1 : (key) => beatAt(key, now));
  b.beat = step;
  return true;
}

/** Whether a working screen's light in `b`, on the room or on a face, beats at `now` (as beatStep). */
const beating = (b: Built, look: Partial<Look>, now: number | null) =>
  b.beat !== null || (now !== null && !!look.sprites?.some((s) => s.glow?.beat));

/** The front wall's see-through, a step further toward `goal` at `now`; true while it is still on its way. */
function fadeOf(wall: { alpha: number; at: number }, goal: number, now: number) {
  const step = (now - wall.at) / FADE_MS;
  wall.at = now;
  wall.alpha = wall.alpha < goal ? Math.min(goal, wall.alpha + step) : Math.max(goal, wall.alpha - step);
  return wall.alpha !== goal;
}

/** The office on `canvas`; `lost` hears when the page takes its graphics context away, after which it draws nothing; `shown`, once, when
 *  the room is first on it. */
export function officeGLOf(canvas: HTMLCanvasElement, lost: () => void, shown?: () => void) {
  const renderer = rendererOf(1, 1, canvas);
  // three.js only ever draws the office into pictures, which take it unconverted: its shaders compiled ahead are then the ones it draws with.
  renderer.outputColorSpace = THREE.LinearSRGBColorSpace;
  const gl = renderer.getContext() as WebGL2RenderingContext;
  let [frame, gone, first] = [0, false, true];
  /** The wait for a person's next frame, while nothing else moves. */
  let later: ReturnType<typeof setTimeout> | undefined;
  const schedule = () => {
    // Its own animations step with the rest of the town, and are drawn with what that sets.
    if (!gone)
      frame ||= requestFrame(() => {
        frame = 0;
        drawSoon();
      });
  };
  const onLost = () => {
    gone = true;
    lost();
  };
  canvas.addEventListener('webglcontextlost', onLost);
  const copy = copyPassOf(gl);
  const people = spritePassOf(gl, schedule);
  let passes = false;
  void Promise.all([copy.ready, people.ready]).then(() => {
    passes = true;
    schedule();
  });
  const look: Partial<Look> = {
    lean: { skew: 0, shift: 0 },
    shadows: [],
    screens: [],
    sprites: [],
    swing: null,
    seeThrough: false,
    wallRows: null,
    evening: 0,
    pitch: null,
    grid: 0,
    people: 1,
    off: new Map(),
  };
  const builds = buildsOf({ renderer, gone: () => gone, shown: schedule });
  const wall = { alpha: 1, at: 0 };

  /** `b`'s room and front wall drawn again by three.js where the camera, the door, the wall's rows, the time of day or the working
   *  screens' beat at `beat` (as beatStep) moved. */
  const drawRoom = (b: Built, eye: number, beat: number | null) => {
    const at = Math.round(eye * EYE_STEPS) / EYE_STEPS;
    const [evening, pitch, grid] = [look.evening ?? 0, look.pitch ?? null, look.grid ?? 0];
    const off = JSON.stringify([...(look.off ?? [])]);
    const restood = b.off !== off;
    const beaten = beatRoom(b, look, beat);
    const seen = b.eye !== at || b.evening !== evening || b.pitch !== pitch || b.grid !== grid;
    const moved = restood || seen;
    if (moved) {
      if (restood) b.inside.stand(look.off ?? new Map());
      b.inside.evening(evening);
      b.front.evening(evening);
      b.inside.squares(grid, [0, 0, b.plan.frame.w, b.plan.frame.d - FRONT]);
      [b.evening, b.pitch, b.grid, b.off] = [evening, pitch, grid, off];
      [b.view, b.eye] = [viewAt(b.plan.frame, at, pitch), at];
    }
    if (moved || beaten) b.inside.draw(b.view);
    const [swing, rows] = [JSON.stringify(look.swing), JSON.stringify(look.wallRows)];
    if (!moved && swing === b.swing && rows === b.rows) return;
    b.front.swing(look.swing ? { tag: DOOR, ...look.swing } : null);
    b.front.clip(look.wallRows ?? null);
    b.front.draw(b.view);
    [b.swing, b.rows] = [swing, rows];
  };

  /** Onto the canvas: the room, the people in it, the front wall over them. True while something on it still moves; a person's next frame
   *  and the working screens' next beat are drawn when they are due. */
  const drawCanvas = (b: Built, now: number, beat: number | null) => {
    const fading = fadeOf(wall, look.seeThrough ? SEE_THROUGH : 1, now);
    const { moving, next } = paint({ gl, renderer, passes: { copy, people }, built: b, look: look as Look, wallAlpha: wall.alpha, beat });
    clearTimeout(later);
    const wait = Math.min(next - Date.now(), beating(b, look, beat) ? BEAT_MS - (now % BEAT_MS) : Infinity);
    if (wait < Infinity) later = setTimeout(schedule, Math.max(0, wait));
    return moving || fading;
  };

  function draw(now: number) {
    cancelFrame(frame);
    frame = 0;
    const { plan, eye, canvas: size } = look;
    if (!plan || eye === undefined || !size) return;
    builds.want(plan, eye);
    const built = builds.built();
    // The people, screens and wall rows are already placed for the new plan: the last drawing stays till its room is ready.
    if (!built || !passes || built.plan !== plan) return;
    const beat = stillWanted() ? null : now;
    drawRoom(built, eye, beat);
    if (drawCanvas(built, now, beat)) schedule();
    if (first) {
      first = false;
      shown?.();
    }
  }

  const drawSoon = soonOf(
    () => draw(performance.now()),
    () => gone,
  );

  return {
    /** Shows `change` in this frame, so the canvas moves with the pane that places it. */
    set: (change: Partial<Look>) => {
      if (change.seeThrough !== undefined && change.seeThrough !== look.seeThrough) wall.at = performance.now();
      Object.assign(look, change);
      drawSoon();
    },
    /** The kept layout's piece shown at picture pixel (x, y) of the room as drawn now, the people and the front wall left out; null
     *  for none. One pixel read back from the room's object ids, for a press. */
    pieceAt: (x: number, y: number): string | null => {
      const b = builds.built();
      const [px, py] = [Math.floor(x), Math.floor(y)];
      if (!b || Math.min(px, py) < 0 || px >= b.view.w || py >= b.view.h) return null;
      const read = new Float32Array(4);
      renderer.readRenderTargetPixels(b.targets.inside.info, px, b.view.h - 1 - py, 1, 1, read);
      return b.inside.meta[Math.round(read[0])]?.piece ?? null;
    },
    dispose: () => {
      canvas.removeEventListener('webglcontextlost', onLost);
      gone = true;
      cancelFrame(frame);
      clearTimeout(later);
      builds.dispose();
      copy.dispose();
      people.dispose();
      renderer.dispose();
      // Let go of the context itself: the page keeps only a few.
      gl.getExtension('WEBGL_lose_context')?.loseContext();
    },
  };
}
export type OfficeGL = ReturnType<typeof officeGLOf>;
