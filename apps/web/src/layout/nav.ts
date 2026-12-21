// The one owner of Back and Forward (the sidebar's arrows, the mouse's side buttons, the browser's and the desktop app's Go menu):
// the screen in front says what they walk. The IDE walks its focused pane's shown tab; the town, its focused window's tab, else its
// places. Each tab keeps its own pages (layout/tree.ts), so nothing here keeps a step.
import { createStore } from '#src/persist/store.ts';

/** `over`: it covers the whole app, so it is in front of a screen that comes up under it later. */
export type Walker = { go: (by: -1 | 1) => boolean; can: (by: -1 | 1) => boolean; over?: boolean };

/** The screens that walk, the one in front last. */
const walkers: Walker[] = [];
const shown = createStore({ back: false, forward: false });

/** The pages of its own that what the focused town window shows has (Settings); walked before the window's tab. */
let inPage: Walker | null = null;

const top = () => [...walkers].reverse().find((w) => w.over) ?? walkers[walkers.length - 1];
const refresh = () => {
  const w = top();
  const now = { back: !!w?.can(-1), forward: !!w?.can(1) };
  const was = shown.get();
  if (was.back !== now.back || was.forward !== now.forward) shown.set(now);
};

export const nav = {
  /** Whether it did anything. */
  back: () => !!top()?.go(-1),
  forward: () => !!top()?.go(1),
  /** The screen in front walks with `w` until the returned leave. */
  walk: (w: Walker) => {
    walkers.push(w);
    refresh();
    return () => {
      const i = walkers.indexOf(w);
      if (i >= 0) walkers.splice(i, 1);
      refresh();
    };
  },
  /** The focused window's page walks its own pages with `w` until the returned leave. */
  walkPage: (w: Walker) => {
    inPage = w;
    refresh();
    return () => {
      if (inPage !== w) return;
      inPage = null;
      refresh();
    };
  },
  page: () => inPage,
  /** What a walker can go to changed. */
  refresh,
};

/** Whether Back and Forward have a page to go to. */
export const useCanGo = () => shown.useValue();
