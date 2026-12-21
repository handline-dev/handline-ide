// A web page in the nearby window counts as laid out while it is up (persist/laid.ts), as a tab's does, so a sweep of the pages no tab
// shows leaves it; gone from beside it, its page ends.
import { useEffect } from 'react';
import type { Node } from '#src/layout/tree.ts';
import { laysTabs } from '#src/persist/laid.ts';
import { sweepLaid } from '#src/persist/tabState.ts';

let up: Node[] = [];
laysTabs('near', () => up);

const isWeb = (opens: string) => /^(?:@[^/]+\/)?web:/.test(opens);

export function useLaidNear(tab: { id: string; opens: string } | null) {
  const { id, opens } = tab && isWeb(tab.opens) ? tab : { id: null, opens: '' };
  useEffect(() => {
    if (id === null) return;
    up = [{ kind: 'pane', id: 'near', tabs: [{ id, opens, title: '' }], active: id }];
    sweepLaid();
    return () => {
      up = [];
      sweepLaid();
    };
  }, [id, opens]);
}
