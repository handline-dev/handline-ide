// What the mode switch carries over: what was open in the mode left opens in the mode come to. The IDE's shown tab goes to Town (an
// agent's chat to that agent's office), Town's windows' tabs come back as the IDE's tabs. A tab carried is the same tab on both sides,
// by its id, so a web page goes on as it is rather than load again.
import { useEffect, useRef } from 'react';
import type { AppMode } from '#src/layout/appMode.ts';
import { openOnScreen } from '#src/layout/openTab.tsx';
import { askedOf, type Asked } from '#src/layout/webFrom.ts';
import { findPane, panes, type Node } from '#src/layout/tree.ts';

/** `tab`: the tab's id, which it keeps on the other side. */
export type Carried = Asked & { title: string; tab: string };

const readers = new Map<AppMode, () => Carried[]>();
let carried: Carried[] = [];

/** While mounted, `read` says what `mode` has open, asked as the switch leaves it. */
export function useCarryOut(mode: AppMode, read: () => Carried[]) {
  const latest = useRef(read);
  useEffect(() => {
    latest.current = read;
  });
  useEffect(() => {
    const mine = () => latest.current();
    readers.set(mode, mine);
    return () => {
      if (readers.get(mode) === mine) readers.delete(mode);
    };
  }, [mode]);
}

/** Read by the switch as it leaves `mode`. */
export function carryOut(mode: AppMode) {
  carried = readers.get(mode)?.() ?? [];
}

/** What the switch carried, given once. */
export function takeCarried(): Carried[] {
  const was = carried;
  carried = [];
  return was;
}

/** The tabs of `roots` with something open, each tab bar's shown one last, so it is the one up after they open again. */
export function openTabsOf(roots: readonly Node[]): Carried[] {
  return roots.flatMap(panes).flatMap((p) => {
    const tabs = p.tabs.filter((t) => t.opens);
    const up = tabs.filter((t) => t.id === p.active);
    return [...tabs.filter((t) => t.id !== p.active), ...up].map((t) => ({
      ...askedOf({ ...t, opens: t.opens! }),
      title: t.title,
      tab: t.id,
    }));
  });
}

/** The IDE's side: it carries its focused tab bar's shown tab, and opens what Town carried as tabs when it comes back. */
export function useIdeCarry({ layout, focus, town }: { layout: Node; focus: string; town: boolean }) {
  useCarryOut('ide', () => {
    const pane = findPane(layout, focus);
    const tab = pane?.tabs.find((t) => t.id === pane.active);
    return tab?.opens ? [{ ...askedOf({ ...tab, opens: tab.opens }), title: tab.title, tab: tab.id }] : [];
  });
  useEffect(() => {
    if (town) return;
    for (const c of takeCarried()) openOnScreen(c.opens, 'tab', { from: c.from, running: c.running, id: c.tab });
  }, [town]);
}
