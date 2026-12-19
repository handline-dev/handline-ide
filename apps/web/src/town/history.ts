// The town's places Back and Forward walk: the city, or which office. Entering or leaving an office is a step; the windows stay as they
// are, so an office entered again has them as they were left. Kept for one opening of the town: Back stops at the place it opened on.
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { nav } from '#src/layout/nav.ts';
import { canMove, move, push, start, type Steps } from '#src/layout/steps.ts';
import { createStore } from '#src/persist/store.ts';
import { whereabouts } from '#src/town/whereabouts.ts';

type House = string | null;
type Places = { can: (by: -1 | 1) => boolean; go: (by: -1 | 1) => boolean };

const NONE: Places = { can: () => false, go: () => false };
const places = createStore<Places>(NONE);

/** The town's places, for the bar's arrows and for Back and Forward with no window focused. */
export const townPlaces = () => places.get();
export const useTownPlaces = () => places.useValue();

/** Keeps `house` in the places walked, and shows the one a step goes to with `show`. */
export function useTownHistory(house: House, show: (house: House) => void) {
  const [steps, setSteps] = useState<Steps<House>>(() => start(house));
  const on = steps.list[steps.at];
  // A step goes to its place and shows it in the same render, so a place that differs is one gone to some other way.
  if (on !== house) setSteps(push(steps, house));
  const draw = useRef(show);
  useLayoutEffect(() => {
    draw.current = show;
  });
  useEffect(() => whereabouts.went(house), [house]);
  useEffect(() => {
    places.set({
      can: (by) => canMove(steps, by),
      go: (by) => {
        if (!canMove(steps, by)) return false;
        const next = move(steps, by);
        setSteps(next);
        draw.current(next.list[next.at]);
        return true;
      },
    });
    nav.refresh();
  }, [steps]);
  useEffect(() => () => places.set(NONE), []);
}
