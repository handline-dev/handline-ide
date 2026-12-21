// Back and Forward in the town (layout/nav.ts): the focused window's shown tab goes through its pages, Settings
// through its own pages first; with no window focused (the map pressed last), the town walks its places (history.ts).
import { useEffect, useRef } from 'react';
import { nav } from '#src/layout/nav.ts';
import { canStep, findPane, type Action, type Tab } from '#src/layout/tree.ts';
import { townPlaces } from '#src/town/history.ts';
import { SIDES, reduceWindows, type Windows } from '#src/town/windows.ts';

type SetWindows = (next: Windows | ((v: Windows) => Windows)) => void;

/** The tab pane `pane` shows, and the step that takes it `by` one page; none when it has no page there. */
export function stepIn(w: Windows, pane: string, by: -1 | 1): Action | null {
  const p = SIDES.map((s) => w[s] && findPane(w[s].root, pane)).find((x) => !!x);
  const tab: Tab | undefined = p?.tabs.find((t) => t.id === p.active);
  return p && tab && canStep(tab, by) ? { type: 'step', pane: p.id, tab: tab.id, by } : null;
}

/** `pane`: the focused window's pane, or '' when no window is focused. */
export function useWindowWalk(w: Windows, setW: SetWindows, pane: string) {
  const now = useRef({ w, pane });
  useEffect(() => {
    now.current = { w, pane };
    nav.refresh();
  });
  useEffect(
    () =>
      nav.walk({
        can: (by) => {
          const { w: at, pane: on } = now.current;
          return on ? !!nav.page()?.can(by) || !!stepIn(at, on, by) : townPlaces().can(by);
        },
        go: (by) => {
          const { w: at, pane: on } = now.current;
          if (!on) return townPlaces().go(by);
          if (nav.page()?.go(by)) return true;
          const step = stepIn(at, on, by);
          if (step) setW((v) => reduceWindows(v, { type: 'tree', action: step }));
          return !!step;
        },
      }),
    [setW],
  );
}
