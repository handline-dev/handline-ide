// The tab keys over the town while no window's tab bar holds them (Windows.tsx): only the nearby tab is up, which takes the keys only
// when clicked, or no window is. Cmd+W and the tab keys act on the nearby tab's window, and Cmd+Shift+T opens the last close again.
// A window that holds the keys handles them itself, in its tab bars (Workspace.tsx).
import { useEffect } from 'react';
import { panes } from '#src/layout/tree.ts';
import { isCloseChord, isReopenChord, useTabKeys } from '#src/layout/tabKeys.ts';
import { SIDES, type WindowAction, type Windows } from '#src/town/windows.ts';

const behindModal = () => !!document.querySelector('[role="dialog"], [role="alertdialog"]');

/** `on`: no tab bar holds the keys; `reopen`: opens the last close again. */
export function useLooseKeys({ w, act, reopen, on }: { w: Windows; act: (a: WindowAction) => void; reopen: () => void; on: boolean }) {
  const side = w.max ?? SIDES.find((s) => w[s]);
  const pane = side ? panes(w[side]!.root)[0] : undefined;
  useTabKeys(
    () => pane ?? { id: '', tabs: [], active: '' },
    (id, tab) => act({ type: 'tree', action: { type: 'select', pane: id, tab } }),
    on && !!pane,
  );
  useEffect(() => {
    if (!on) return;
    const key = (e: KeyboardEvent) => {
      if (behindModal()) return;
      if (isReopenChord(e)) {
        e.preventDefault();
        reopen();
      } else if (isCloseChord(e) && pane) {
        e.preventDefault();
        act({ type: 'tree', action: { type: 'closeTab', pane: pane.id, tab: pane.active } });
      }
    };
    addEventListener('keydown', key);
    return () => removeEventListener('keydown', key);
  });
}
