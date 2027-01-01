// The stages a task's move goes through, in the daemon's order (wait, stopping, handoff, copying, starting, done): a stage with nothing
// to do is passed over, and task.move_now turns a move that still waits for its turn's end into one that stops it.

export type Walk = {
  /** How long each stage is held, and the stage the move stays at, for a test. */
  pace: { stepMs: number; holdAt: string | null; failNext: string | null };
  stage: (name: string) => void;
  fail: (reason: string) => void;
  done: (said: string) => void;
  /** Whether a turn runs on the agent that holds the task. */
  turnRuns: () => boolean;
  stopTurn: () => void;
  /** Puts the task on its new machine; what the move says of it, and whether a session starts there. */
  place: () => { said: string; starts: boolean };
};

export type Walking = { moveNow: () => void; stop: () => void };

/** Starts the walk; `now` stops a running turn instead of waiting for it. A waiting task's send has only `wait`, then its end. */
export function walkMove(walk: Walk, { now, waiting }: { now: boolean; waiting: boolean }): Walking {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const later = (run: () => void) => {
    timer = setTimeout(() => {
      try {
        run();
      } catch (e) {
        walk.fail((e as Error).message);
      }
    }, walk.pace.stepMs);
    timer.unref();
  };
  const enter = (name: string, next: () => void) => {
    walk.stage(name);
    if (walk.pace.holdAt !== name) later(next);
  };
  const place = () => {
    const failed = walk.pace.failNext;
    walk.pace.failNext = null;
    if (failed) throw new Error(failed);
    const { said, starts } = walk.place();
    if (starts) enter('starting', () => walk.done(said));
    else walk.done(said);
  };
  const copy = () => enter('copying', place);
  // The turn ends by itself, so the wait looks again each step.
  const awaitTurn = () => later(() => (walk.turnRuns() || walk.pace.holdAt === 'wait' ? awaitTurn() : copy()));
  const atOnce = () => {
    if (!walk.turnRuns()) return copy();
    enter('stopping', () => {
      walk.stopTurn();
      enter('handoff', copy);
    });
  };
  if (waiting) enter('wait', place);
  else if (now) atOnce();
  else if (walk.turnRuns()) {
    walk.stage('wait');
    awaitTurn();
  } else copy();
  return {
    moveNow: () => {
      clearTimeout(timer);
      atOnce();
    },
    stop: () => clearTimeout(timer),
  };
}
