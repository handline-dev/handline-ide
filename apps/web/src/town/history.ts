// The town in the browser's history, as the main screen's layout is (layout/screenLayout.ts): an entry carries where the founder is in
// the town (the office, or the city) and its windows. Entering or leaving an office and bringing up a tab are steps Back and Forward
// walk; any other change rewrites the entry it is on. Choosing the town's mode is no step: Back stops at the entry the town opened on.
import { useEffect, useRef } from 'react';
import { createStore } from '#src/persist/store.ts';
import type { Windows } from '#src/town/windows.ts';

export type Place = { house: string | null; windows: Windows };
/** `townDepth`: how many town steps this entry is past the one the town opened on. */
type Entry = { town?: Place; townDepth?: number; modal?: boolean } & Record<string, unknown>;

const entry = (): Entry => (history.state as Entry | null) ?? {};

/** The place a Back or Forward brought: the town on screen takes it. */
const restored = createStore<Place | null>(null);
const depth = createStore(0);
/** The next town change is a step of its own, not a rewrite of the entry it is on. */
const next = { push: false };
/** Where the town last was, so the town drawn again starts there. */
let seen: Place | null = null;
export const lastPlace = () => seen;

// A reload starts in the city: the entry it lands on forgets the place.
if (entry().town) {
  const { town: _town, townDepth: _depth, ...rest } = entry();
  history.replaceState(rest, '');
}

/** Whether Back has a town step to go back to. */
export const useCanGoBack = () => depth.useValue() > 0;
/** The town's next change is a step Back returns from. */
export const stepTown = () => {
  next.push = true;
};
addEventListener('popstate', (e) => {
  const at = (e.state as Entry | null) ?? {};
  depth.set(at.town ? (at.townDepth ?? 0) : 0);
  if (!at.town) return;
  seen = at.town;
  restored.set(at.town);
});

/** Keeps the town's `place` in the history entry, and calls `restore` with the place a Back or Forward brings. */
export function useTownHistory(place: Place, restore: (p: Place) => void) {
  const json = JSON.stringify(place);
  const last = useRef<string | null>(null);
  const back = restored.useValue();
  // A town drawn again starts where it last was (lastPlace), so a Back it has not seen is the only one it takes.
  const taken = useRef<Place | null>(restored.get());
  // A restore asked and not drawn yet: the entry is not rewritten with what is about to go.
  const pending = useRef(false);
  // The entry the town opens on is where Back stops.
  useEffect(() => depth.set(0), []);
  useEffect(() => {
    if (!back || back === taken.current) return;
    taken.current = back;
    last.current = JSON.stringify(back);
    pending.current = true;
    restore(back);
  }, [back, restore]);
  // Every render: a step that changed nothing, or a restore of the place already shown, is used up here too.
  useEffect(() => {
    if (json === last.current) {
      pending.current = false;
      next.push = false;
      return;
    }
    if (pending.current) return;
    last.current = json;
    const push = next.push;
    next.push = false;
    const town = JSON.parse(json) as Place;
    seen = town;
    if (!push) return history.replaceState({ ...entry(), town, townDepth: depth.get() }, '');
    // A modal's mark stays on its own entry (ui/backCloses.ts).
    const { modal: _modal, ...rest } = entry();
    depth.set(depth.get() + 1);
    history.pushState({ ...rest, town, townDepth: depth.get() }, '');
  });
}
