// The ease of a step by a button or a key, shared by the city's camera and the office's zoom: a value goes to where it is going over a few
// frames, fast at first, slowing into it.
import { cancelFrame, requestFrame } from '#src/town/frames.ts';
import { eased } from '#src/town/zoom.ts';

/** How long a step by a button or a key takes to ease to its level. */
const EASE_MS = 150;

/** An ease of a value read by `get` and moved by `set`: `ease` goes to a value, `aim` is where it is going (or is), `still` ends it where
 *  it is going (`settled`) or where it has got to. `ready` says whether `set` takes effect now; none is easing before it does. */
export function glideOf({ get, set, ready = () => true }: { get: () => number; set: (value: number) => void; ready?: () => boolean }) {
  const glide = { goal: null as number | null, frame: 0 };
  const still = (settled: boolean) => {
    cancelFrame(glide.frame);
    if (settled && glide.goal !== null) set(glide.goal);
    glide.goal = null;
  };
  const ease = (value: number) => {
    still(false);
    if (!ready() || value === get()) return;
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) return set(value);
    const [from, start] = [get(), performance.now()];
    glide.goal = value;
    const tick = (now: number) => {
      const k = Math.min(1, (now - start) / EASE_MS);
      set(eased(from, value, k));
      if (k < 1) glide.frame = requestFrame(tick);
      else glide.goal = null;
    };
    glide.frame = requestFrame(tick);
  };
  return { ease, still, aim: () => glide.goal ?? get() };
}
