// The time of day the town and every office show, from the app's theme: day in light, evening in dark, the light turning between them
// when the theme changes.
import { useSyncExternalStore } from 'react';

import { isDark, onThemeChange } from '#src/theme.ts';

/** How long the light takes to turn, in ms. */
const TURN_MS = 800;
const still = matchMedia('(prefers-reduced-motion: reduce)');

let evening = isDark() ? 1 : 0;
/** Which turn is running: a newer one stops the one before. */
let turning = 0;
const seen = new Set<() => void>();
const tell = () => seen.forEach((f) => f());

/** Evening moved toward the theme's, `TURN_MS` for the whole way, one step a frame; at once for a viewer who asks for less motion. */
function turn() {
  const goal = isDark() ? 1 : 0;
  const mine = ++turning;
  let last = performance.now();
  const step = (now: number) => {
    if (mine !== turning) return;
    // A frame begun before the theme changed carries a time before `last`.
    const by = still.matches ? 1 : Math.max(0, now - last) / TURN_MS;
    last = Math.max(last, now);
    evening = goal > evening ? Math.min(goal, evening + by) : Math.max(goal, evening - by);
    tell();
    if (evening !== goal && mine === turning) requestAnimationFrame(step);
  };
  requestAnimationFrame(step);
}
onThemeChange(turn);

function subscribe(f: () => void) {
  seen.add(f);
  return () => seen.delete(f);
}

/** How far into evening the town is: 0 in the light theme, 1 in the dark, between them while the light turns. */
export function useEvening(): number {
  return useSyncExternalStore(subscribe, () => evening);
}
