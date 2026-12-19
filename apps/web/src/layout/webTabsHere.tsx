// A layout's side of the Web tabs agents use: the tab marked while one drives it, and closed when its agent lets go of it.
import { useEffect, useSyncExternalStore } from 'react';
import { inTown } from '#src/layout/appMode.ts';
import { panes, type Action, type Node } from '#src/layout/tree.ts';
import { webAgents } from '#src/tools/webAgents.ts';

/** Closes the tabs here the daemon said an agent let go of (webtab_close). */
export function useWebTabCloses(root: Node, dispatch: (a: Action) => void) {
  const closing = useSyncExternalStore(webAgents.subscribe, () => webAgents.get().closing);
  useEffect(() => {
    for (const p of panes(root))
      for (const t of p.tabs)
        if (closing.includes(t.id)) {
          dispatch({ type: 'closeTab', pane: p.id, tab: t.id });
          webAgents.closed(t.id);
        }
  }, [closing, root, dispatch]);
}

const layouts = new Set<(tab: string) => boolean>();
/** Brings up the Web tab `tab` where it is, as the chat's screen button asks; false when no layout open here holds it. In Town, false:
 *  the IDE's layout behind it would take the tab out of sight, and an open there brings the tab up in a town window by its id. */
export const revealWebTab = (tab: string) => !inTown() && [...layouts].some((select) => select(tab));

/** Lets revealWebTab select a Web tab of this layout. */
export function useWebTabReveal(root: Node, dispatch: (a: Action) => void) {
  useEffect(() => {
    const select = (tab: string) => {
      const p = panes(root).find((x) => x.tabs.some((t) => t.id === tab));
      if (p) dispatch({ type: 'select', pane: p.id, tab });
      return !!p;
    };
    layouts.add(select);
    return () => void layouts.delete(select);
  }, [root, dispatch]);
}

export const isWebTab = (opens?: string) => opens === 'web' || !!opens?.startsWith('web:');
