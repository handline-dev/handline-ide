// How the nearby window (NearWindow.tsx) becomes a window that stays: by its pin, or by a link pressed in it, which is then followed
// there (pinThen.ts), so Back in that window returns to what it showed.
import { useState } from 'react';
import { splitSpace } from '#src/connection/clusters.tsx';
import { openFrom } from '#src/layout/openFrom.ts';
import type { Open } from '#src/layout/openTab.tsx';
import { labelOf } from '#src/layout/kinds.tsx';
import { agentOf, askedIn } from '#src/layout/screenLayout.ts';
import type { Pinned } from '#src/town/pinThen.ts';
import { useTownShown } from '#src/town/Windows.tsx';
import type { Side } from '#src/town/windows.ts';
import { useNamesHere } from '#src/Workspace.tsx';

/** `open`: the window is up; `what` it shows as a tab, at `side` once pinned; `shut` is done with it for this stop. */
export function useNearGo({
  open,
  what,
  side,
  desk,
  shut,
}: {
  open: boolean;
  what: { opens: string; title: string; id: string } | null;
  side: Side;
  desk: boolean;
  shut: () => void;
}) {
  const { pin, pinThen, keeps } = useTownShown();
  // Pinned, the window it becomes stands in its place: it goes at once.
  const [kept, setKept] = useState(false);
  if (open && kept) setKept(false);
  const agent = what && agentOf(what.opens);
  // The town's own agent list names them by their key alone.
  const nameOf = useNamesHere(agent && splitSpace(agent).agent);
  const goOn = (then: (at: Pinned) => void) => {
    setKept(true);
    pinThen(what!, side, then);
    shut();
  };
  const pinShown = () => {
    if (!what) return;
    setKept(true);
    pin(what.opens, what.title, { side, id: what.id });
    // The desk's page is done with for this stop, though a tab may have held it already.
    if (desk) shut();
  };
  const follow: Open = (opens, how, made) => {
    // What a tab holds already comes up where it is.
    const held = keeps(opens, made?.running);
    goOn(({ pane, root, dispatch, focus }) => {
      if (held) {
        const from = made?.from ?? askedIn(opens, agent).from;
        return dispatch({ type: 'show', opens, from, running: made?.running, title: labelOf(opens, nameOf) });
      }
      openFrom({ root, agent, dispatch, nameOf, focus }, { from: pane, bare: opens, how, made });
    });
  };
  const choose = (opens: string, title: string) => goOn(({ pane, tab, dispatch }) => dispatch({ type: 'choose', pane, tab, opens, title }));
  return { kept, keptNow: () => setKept(true), pinShown, follow, choose };
}
