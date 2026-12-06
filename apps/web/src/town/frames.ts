// One animation frame for everything in Town that moves (the founder's walk, the people's, the camera's easing, a door, the screens, the
// canvases' own animations): they all step in one task, so what they set on a canvas is drawn once (gl.ts soonOf) in the frame they
// stepped in, with the page placed by them. Used as requestAnimationFrame and cancelAnimationFrame are.

const due = new Map<number, FrameRequestCallback>();
let [last, frame] = [0, 0];

function run(now: number) {
  frame = 0;
  const steps = [...due.values()];
  due.clear();
  for (const step of steps) step(now);
}

/** `step` in the next frame, with whatever else steps then; an id for cancelFrame, never 0. */
export function requestFrame(step: FrameRequestCallback): number {
  const id = ++last;
  due.set(id, step);
  frame ||= requestAnimationFrame(run);
  return id;
}

/** `id`'s step not taken after all. */
export function cancelFrame(id: number) {
  due.delete(id);
}
