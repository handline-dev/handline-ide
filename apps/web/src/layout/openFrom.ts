import type { How, Made } from '#src/layout/openTab.tsx';
import { labelOf, ownedBy } from '#src/layout/kinds.tsx';
import { panes, whereTo, withRoom, type Action, type Node } from '#src/layout/tree.ts';
import { askedIn, carryIn, isLiveTab } from '#src/layout/screenLayout.ts';
import { fitsOnScreen } from '#src/layout/paneMin.ts';
import { askedOf, isTab } from '#src/layout/webFrom.ts';

export type Context = {
  root: Node;
  agent: string | null;
  dispatch: (a: Action) => void;
  nameOf: (key: string) => string;
  focus: (pane: string) => void;
};

/** Opens `opens` from pane `from`, where `how` asks (whereTo). Something already open is brought up where it is, not opened twice.
 * An agent's kind asked for bare (the chat's Agent terminal button) is opened naming the agent it was asked from: a tab that named
 * none would draw with whichever agent the focused tab shows, and once it is the focused tab itself, with none, and go blank. */
export function openFrom(
  { root, agent, dispatch, nameOf, focus }: Context,
  { from, bare, how = 'here', made = {} }: { from: string; bare: string; how?: How; made?: Made },
) {
  const opens = carryIn(bare, agent);
  const title = labelOf(opens, nameOf);
  const { id, from: by, running } = made;
  const asked = running
    ? { opens, from: by, running }
    : id
      ? askedOf({ id, opens, from: by })
      : by === undefined
        ? askedIn(opens, agent)
        : { opens, from: by };
  // Open already (and asked for here, or an agent's one screen): its pane takes the focus. Else beside or below opens a new pane there.
  const at =
    how === 'here' || how === 'tab' || ownedBy(opens)?.kind === 'screen'
      ? (panes(root).find((p) => p.tabs.some((t) => t.id === id)) ?? panes(root).find((p) => p.tabs.some((t) => isTab(t, asked))))
      : undefined;
  if (at) {
    dispatch({ type: 'show', ...asked, title, id });
    return focus(at.id);
  }
  // A plain click takes the shown tab there, as a browser's does, unless that tab or the target is live (isLiveTab) or pinned.
  const p = panes(root).find((x) => x.id === from);
  const shown = p?.tabs.find((t) => t.id === p.active);
  const replaceable = !!shown && shown.closable !== false && !isLiveTab(shown.opens) && !isLiveTab(opens);
  if (how === 'here' && !id && replaceable) {
    dispatch({ type: 'navigate', pane: from, ...asked, title });
    return focus(from);
  }
  dispatch({ type: 'open', ...asked, title, to: withRoom(whereTo(root, from, how), fitsOnScreen), ...(id ? { id } : {}) });
}
