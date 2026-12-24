// One animation frame for everything in Town that moves (the founder's walk, the people's, the camera's easing, a door, the screens, the
// canvases' own animations): they all step in one task, so what they set on a canvas is drawn once (gl.ts soonOf) in the frame they
// stepped in, with the page placed by them. Used as requestAnimationFrame and cancelAnimationFrame are.

const due = new Map<number, FrameRequestCallback>();
let [last, frame] = [0, 0];
/** The pace the frames may keep (the phone's small office draws at about 10 a second) and whether they stop: the steps wait, kept, till
 *  they may go on. Unset, every display frame runs. */
let pace = { gap: 0, paused: false };
let ranAt = -Infinity;

function run(now: number) {
  frame = 0;
  if (pace.paused) return;
  ranAt = now;
  const steps = [...due.values()];
  due.clear();
  for (const step of steps) step(now);
}

/** A frame asked for, after the pace's gap and not while paused. */
function arm() {
  if (frame || pace.paused || !due.size) return;
  const wait = pace.gap > 0 ? pace.gap - (performance.now() - ranAt) : 0;
  if (wait <= 0) {
    frame = requestAnimationFrame(run);
    return;
  }
  frame = setTimeout(() => {
    frame = 0;
    arm();
  }, wait) as unknown as number;
}

/** Holds the frames to at most `fps` a second, or stops them all (`paused`) until they are let go. */
export function paceFrames({ fps = 0, paused = false }: { fps?: number; paused?: boolean }) {
  pace = { gap: fps > 0 ? 1000 / fps : 0, paused };
  arm();
}

/** `step` in the next frame, with whatever else steps then; an id for cancelFrame, never 0. */
export function requestFrame(step: FrameRequestCallback): number {
  const id = ++last;
  due.set(id, step);
  arm();
  return id;
}

/** `id`'s step not taken after all. */
export function cancelFrame(id: number) {
  due.delete(id);
}
