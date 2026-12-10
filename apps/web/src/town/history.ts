// The town in the steps Back and Forward walk (layout/nav.ts): a step carries where the founder is in the town (the office, or the
// city, and whether the office is visited) and its windows. Entering or leaving an office and bringing up a tab are steps; any other change rewrites the step it is on.
// Choosing the town's mode is no step: the town's Back stops at the step the town opened on.
import { useEffect, useLayoutEffect, useRef } from 'react';
import { nav, useTownCanGo } from '#src/layout/nav.ts';
import type { Windows } from '#src/town/windows.ts';

/** `from`: the office `house` is visited from, null when it is not visited. */
export type Place = { house: string | null; from: string | null; windows: Windows };

/** The next town change is a step of its own, not a rewrite of the step it is on. */
const next = { push: false };
/** Where the town last was, so the town drawn again starts there. */
let seen: Place | null = null;
export const lastPlace = () => seen;

export const useCanGo = useTownCanGo;
/** The town's next change is a step Back returns from. */
export const stepTown = () => {
  next.push = true;
};

/** Keeps the town's `place` in the steps, and calls `restore` with the place a Back or Forward brings. */
export function useTownHistory(place: Place, restore: (p: Place) => void) {
  const json = JSON.stringify(place);
  const last = useRef<string | null>(null);
  const draw = useRef(restore);
  const opened = useRef(json);
  useLayoutEffect(() => {
    draw.current = restore;
  });
  useEffect(
    () =>
      nav.enterTown(JSON.parse(opened.current) as Place, (p) => {
        last.current = JSON.stringify(p);
        seen = p;
        draw.current(p);
      }),
    [],
  );
  // Every render: a step that changed nothing, or a restore of the place already shown, is used up here too.
  useEffect(() => {
    const push = next.push;
    next.push = false;
    if (json === last.current) return;
    last.current = json;
    seen = JSON.parse(json) as Place;
    nav.town(seen, { push });
  });
}
