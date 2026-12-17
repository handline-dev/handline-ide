// The town in the steps Back and Forward walk (layout/nav.ts): a step carries where the founder is in the town (the office, or the
// city, and whether the office is visited) and its windows. Entering or leaving an office and bringing up a tab are steps; any other change rewrites the step it is on.
// Choosing the town's mode is no step: the town's Back stops at the step the town opened on.
import { useEffect, useLayoutEffect, useRef } from 'react';
import { nav, useTownCanGo } from '#src/layout/nav.ts';
import type { Side, Windows } from '#src/town/windows.ts';
import { whereabouts } from '#src/town/whereabouts.ts';

/** `from`: the office `house` is visited from, null when it is not visited. */
export type Place = { house: string | null; from: string | null; windows: Windows };
/** The Nearby window by the thing `key` (near.ts), at `side`, as a step keeps it: `up` on the one left from it, which Back brings up again;
 *  not `up` on the one gone to, where Forward shuts it. */
export type NearStop = { key: string; opens: string; title: string; side: Side; up: boolean };
type Stop = Omit<NearStop, 'up'>;
type Kept = Place & { near: NearStop | null };

/** The next town change is a step of its own, not a rewrite of the step it is on; `near`: what that step keeps. */
const next: { push: boolean; near: NearStop | null } = { push: false, near: null };
/** The step the town is on, as last recorded: its place as JSON, and the Nearby window it keeps. */
const on: { place: string | null; near: NearStop | null } = { place: null, near: null };
const rewrite = (near: NearStop | null) => {
  on.near = near;
  if (on.place) nav.town({ ...(JSON.parse(on.place) as Place), near } satisfies Kept, { push: false });
};

export const useCanGo = useTownCanGo;
/** The town's next change is a step Back returns from. */
export const stepTown = () => {
  next.push = true;
};

/** The step the town is on keeps its Nearby window, as something else comes up in its place; a step that follows keeps it shut. */
export const keepNear = (stop: Stop) => {
  rewrite({ ...stop, up: true });
  if (next.push) next.near = { ...stop, up: false };
};
/** Whether the town is still on the step that keeps `near`. */
export const keeping = (near: NearStop) => on.near === near;
/** The Nearby window by `key` is shut or walked off from: Back to the step the town is on no longer brings it up. */
export const dropNear = (key: string) => {
  if (on.near?.up && on.near.key === key) rewrite(null);
};

/** Keeps the town's `place` in the steps, and calls `restore` with the place and the Nearby window a Back or Forward brings. */
export function useTownHistory(place: Place, restore: (p: Place, near: NearStop | null) => void) {
  const json = JSON.stringify(place);
  const draw = useRef(restore);
  const opened = useRef(json);
  useLayoutEffect(() => {
    draw.current = restore;
  });
  useEffect(() => {
    Object.assign(on, { place: null, near: null });
    return nav.enterTown<Kept>({ ...(JSON.parse(opened.current) as Place), near: null }, ({ near, ...p }) => {
      Object.assign(on, { place: JSON.stringify(p), near });
      whereabouts.went(p.house, p.from);
      draw.current(p, near);
    });
  }, []);
  // Every render: a step that changed nothing, or a restore of the place already shown, is used up here too.
  useEffect(() => {
    const { push, near } = next;
    Object.assign(next, { push: false, near: null });
    if (json === on.place && !near) return;
    on.place = json;
    if (push) on.near = near;
    const at = JSON.parse(json) as Place;
    whereabouts.went(at.house, at.from);
    nav.town({ ...at, near: on.near } satisfies Kept, { push });
  });
}
