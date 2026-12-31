// The nearby window pinned and gone on from at once (NearWindow.tsx): a link pressed in it is followed in the window it became, as a
// pinned one follows it, so Back there returns to what it showed.
import { useLayoutEffect, useRef } from 'react';
import { panes, type Action, type Node } from '#src/layout/tree.ts';
import { isTab } from '#src/layout/webFrom.ts';
import { SIDES, type Side, type Windows } from '#src/town/windows.ts';

/** The pinned window's tab bar as it stands once pinned: its pane, the tab, the window's tree and what changes it. */
export type Pinned = { pane: string; tab: string; root: Node; dispatch: (a: Action) => void; focus: (pane: string) => void };
export type PinThen = (what: { opens: string; title: string; id: string }, side: Side, then: (at: Pinned) => void) => void;

export function usePinThen({
  w,
  pin,
  dispatch,
  focus,
}: {
  w: Windows;
  pin: (opens: string, title: string, at: { side: Side; id: string }) => void;
  dispatch: Pinned['dispatch'];
  focus: Pinned['focus'];
}): PinThen {
  const waiting = useRef<{ opens: string; id: string; then: (at: Pinned) => void } | null>(null);
  useLayoutEffect(() => {
    const job = waiting.current;
    if (!job) return;
    // The pin is in this commit or never comes: a press kept would fire by itself later.
    waiting.current = null;
    for (const side of SIDES) {
      const root = w[side]?.root;
      for (const p of root ? panes(root) : []) {
        // A page a tab held already comes as that tab, with its own id.
        const tab = p.tabs.find((t) => t.id === p.active && (t.id === job.id || isTab(t, { opens: job.opens })));
        if (!tab) continue;
        focus(p.id);
        return job.then({ pane: p.id, tab: tab.id, root: root!, dispatch, focus });
      }
    }
  });
  return ({ opens, title, id }, side, then) => {
    waiting.current = { opens, id, then };
    pin(opens, title, { side, id });
  };
}
