// Tabs between the app's windows. The shell owns which window holds which tab (by id); the page carries what a tab shows: it writes each
// tab's description before asking the shell to move it, and the window that comes to hold the tab opens it again under the same id.
import { ArrowLeftToLine } from 'lucide-react';
import { createContext, useContext, useEffect, useState } from 'react';
import type { ShellApi } from '@handline/app-core/shared';
import { Button } from '#src/ui/Button.tsx';
import { shell } from '#src/shell.ts';
import { askedOf } from '#src/layout/webFrom.ts';
import { panes, type Action, type Node } from '#src/layout/tree.ts';
import { laysTabs } from '#src/persist/laid.ts';
import { names, read, write } from '#src/persist/kv.ts';
import { isExtraWindow } from '#src/layout/windowId.ts';

export { isExtraWindow };

type Windows = NonNullable<ShellApi['windows']>;
type View = Parameters<Parameters<Windows['onView']>[0]>[0];
type Carried = { opens: string; title: string; from?: string | null };

/** True under the IDE's own workspace: its tabs can move to another window (the town's windows hold theirs). */
export const WindowMoves = createContext(false);

const carriedName = (tab: string) => `window-tab/${tab}`;
// A tab on its way between windows counts as laid out, so a sweep of kept tab state (draft, scroll) does not take it before the other
// window has opened it.
laysTabs('windows', () => [
  {
    kind: 'pane',
    id: 'windows',
    active: '',
    tabs: names('window-tab/').map((n) => ({ id: n.slice('window-tab/'.length), title: '', opens: read<Carried | null>(n, null)?.opens })),
  },
]);

/** The pane at the top right, where an extra window puts Move back. */
export function topRightPane(root: Node): string {
  let n = root;
  while (n.kind === 'split') n = n.axis === 'x' ? n.b : n.a;
  return n.id;
}

const tabsOf = (root: Node) => panes(root).flatMap((p) => p.tabs);

/** Whether moving `ids` out leaves this window a tab: the main window must keep one. */
const leavesATab = (root: Node, ids: string[]) => isExtraWindow() || tabsOf(root).some((t) => !ids.includes(t.id));

/** Writes what each of `ids` shows, for the window that comes to hold it; the ids that have something open come back. */
function carry(root: Node, ids: string[]): string[] {
  const want = new Set(ids);
  return tabsOf(root)
    .filter((t) => want.has(t.id) && t.opens)
    .map((t) => {
      const asked = askedOf({ ...t, opens: t.opens! });
      write<Carried>(carriedName(t.id), { opens: asked.opens, title: t.title, from: asked.from });
      return t.id;
    });
}

/** Keeps this page's layout to the tabs its window holds: what the shell moved away goes, and what it moved here opens as the same tab. */
export function useWindowTabs(root: Node, dispatch: (a: Action) => void) {
  const [view, setView] = useState<View | null>(null);
  useEffect(() => {
    const windows = shell()?.windows;
    if (!windows) return;
    void windows.view().then((v) => v.ok && setView(v));
    return windows.onView(setView);
  }, []);
  const mine = view?.main ? null : new Set(view?.tabs);
  const held = tabsOf(root);
  const stray = view && held.filter((t) => t.opens && (mine ? !mine.has(t.id) : view.away.includes(t.id))).map((t) => t.id);
  // The main window holds every tab no extra window does: a tab that came back is one described and held by neither.
  const inLayout = (id: string) => held.some((t) => t.id === id);
  const described = names('window-tab/').map((n) => n.slice('window-tab/'.length));
  const arrived = mine
    ? [...mine].filter((id) => !inLayout(id))
    : view
      ? described.filter((id) => !inLayout(id) && !view.away.includes(id))
      : [];
  const arrivedKey = arrived.join(' ');
  const strayKey = (stray ?? []).join(' ');
  useEffect(() => {
    if (strayKey) dispatch({ type: 'drop', tabs: strayKey.split(' ') });
    const gone: string[] = [];
    for (const id of arrivedKey ? arrivedKey.split(' ') : []) {
      const c = read<Carried | null>(carriedName(id), null);
      if (c) dispatch({ type: 'open', opens: c.opens, from: c.from, title: c.title, id, to: { pane: panes(root)[0].id } });
      else gone.push(id);
    }
    // A tab this window holds that nothing describes no longer exists.
    if (gone.length) void shell()?.windows?.forget(gone);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [strayKey, arrivedKey]);
  // A first, Empty tab gives way once the tabs that came are open.
  const emptyKey = held.some((t) => t.opens)
    ? held
        .filter((t) => !t.opens)
        .map((t) => t.id)
        .join(' ')
    : '';
  useEffect(() => {
    if (emptyKey && isExtraWindow()) dispatch({ type: 'drop', tabs: emptyKey.split(' ') });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [emptyKey]);
  // A description is kept until the tab shows in a layout.
  const shownKey = view
    ? held
        .filter((t) => !(stray ?? []).includes(t.id))
        .map((t) => t.id)
        .join(' ')
    : '';
  useEffect(() => {
    const shown = new Set(shownKey.split(' '));
    for (const n of names('window-tab/')) if (shown.has(n.slice('window-tab/'.length))) write(n, undefined);
  }, [shownKey]);
}

/** What a pane's tab bar gives for moving tabs between windows; none where the tabs cannot move (the town's). */
export function useWindowMoves(root: Node) {
  const windows = shell()?.windows;
  const movable = useContext(WindowMoves) && !!windows;
  const extra = isExtraWindow();
  const to: 'main' | 'new' = extra ? 'main' : 'new';
  const send = async (ids: string[], where: 'main' | 'new', at?: { x: number; y: number }) => {
    const tabs = carry(root, ids);
    if (!windows || !tabs.length) return;
    if (at) await windows.drop({ tabs, at });
    else if (where === 'main') await windows.move({ tabs, to: 'main' });
    else await windows.open({ tabs });
  };
  return {
    move: movable
      ? {
          to,
          can: (ids: string[]) => tabsOf(root).some((t) => ids.includes(t.id) && t.opens) && leavesATab(root, ids),
          onMove: (ids: string[]) => void send(ids, to),
        }
      : undefined,
    onDragOut: movable ? (ids: string[], at: { x: number; y: number }) => void send(ids, 'new', at) : undefined,
    /** Present in an extra window: every tab goes back to the main window. */
    back:
      movable && extra
        ? () =>
            void send(
              tabsOf(root).map((t) => t.id),
              'main',
            )
        : undefined,
  };
}

/** Move back: an extra window's tabs all return to the main window, and it closes. */
export const MoveBack = ({ onClick }: { onClick: () => void }) => (
  <Button size="sm" icon={<ArrowLeftToLine />} className="mr-1" onClick={onClick}>
    Move back
  </Button>
);
