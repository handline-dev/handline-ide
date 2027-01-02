// The nearby window as a preview tab (nearIn). It is only drawn (withPreview), never kept in the windows, so the tab that was on top
// stays on top underneath and comes back as it goes; what a tab bar does to it is turned into what it means (throughPreview). Pure.
import type { Action, Node, Tab, Target } from '#src/layout/tree.ts';
import { panes } from '#src/layout/tree.ts';
import { isTab } from '#src/layout/webFrom.ts';
import { isDeskId } from '#src/town/deskTab.ts';
import { reduceWindows, sideOf, type WindowAction, type Windows } from '#src/town/windows.ts';

/** What the nearby window shows, the thing beside the founder (near.ts) or a board's pick, as the tab it is; pinned, it keeps its `id`. */
export type NearShown = { id: string; opens: string; title: string };
/** The preview tab `tab`, last in pane `pane`. */
export type Preview = { pane: string; tab: Tab & { opens: string } };

export const previewOf = ({ id, opens, title }: NearShown, pane: string): Preview => ({
  pane,
  tab: { id, title, opens, preview: true },
});

function withTab(n: Node, pane: string, tab: Tab): Node {
  if (n.kind === 'split') return { ...n, a: withTab(n.a, pane, tab), b: withTab(n.b, pane, tab) };
  return n.id === pane ? { ...n, tabs: [...n.tabs, tab], active: tab.id } : n;
}

/** `w` as drawn with the preview tab on top at the end of its pane. */
export function withPreview(w: Windows, { pane, tab }: Preview): Windows {
  const side = sideOf(w, pane);
  return side ? { ...w, [side]: { ...w[side]!, root: withTab(w[side]!.root, pane, tab) } } : w;
}

const paneIn = (w: Windows, pane: string) => {
  const side = sideOf(w, pane);
  return side ? panes(w[side]!.root).find((p) => p.id === pane) : undefined;
};

/** Whether `a` brings up, in pane `pane` of `after`, a tab that may be on top there already. */
function showsIn(a: WindowAction, after: Windows, pane: string): boolean {
  const t = a.type === 'tree' ? a.action : a;
  if (t.type !== 'show' && t.type !== 'open') return false;
  return !!paneIn(after, pane)?.tabs.some((x) => (t.id && x.id === t.id) || isTab(x, t));
}

/** Whether `a` gives all the room to a tab the preview in `pane` would cover: one under it, or the other window, which it would move to. */
function fillsOver(w: Windows, a: WindowAction, pane: string): boolean {
  if ((a.type !== 'top' && a.type !== 'fill') || !a.side) return false;
  return a.side !== sideOf(w, pane) || (a.type === 'top' && a.tab?.pane === pane);
}

/** What `a` does with the preview `p` up: `act`, what goes to the windows (null: nothing), and `shut`, whether the preview goes for this
 *  stop. Picking another tab of its tab bar, or anything that brings another tab up there, takes its place; its × closes it; its pin, or
 *  a drag of it, makes it a tab that stays. */
export function throughPreview(w: Windows, a: WindowAction, p: Preview): { act: WindowAction | null; shut: boolean } {
  const t = a.type === 'tree' ? a.action : null;
  const id = p.tab.id;
  const tree = (action: Action): WindowAction => ({ type: 'tree', action });
  const keepAt = (to: Target) => tree({ type: 'open', opens: p.tab.opens, title: p.tab.title, id, to });
  if ((t?.type === 'select' || t?.type === 'closeTab') && t.tab === id) return { act: null, shut: t.type !== 'select' };
  // The desk's goes for this stop as it is kept: it would stay up over a tab that held its page already.
  const kept = (to: Target) => ({ act: keepAt(to), shut: isDeskId(id) });
  if (t?.type === 'keep' && t.tab === id) return kept({ pane: p.pane });
  if (t?.type === 'move' && (t.tab === id || t.tabs?.includes(id))) {
    const rest = (t.tabs ?? [t.tab]).filter((x) => x !== id);
    if (!rest.length) return kept(t.to);
    return { act: tree({ ...t, tabs: rest, tab: t.tab === id ? rest[0] : t.tab }), shut: false };
  }
  if (a.type === 'place' && 'tabs' in a.what && a.what.tabs.includes(id)) {
    const rest = a.what.tabs.filter((x) => x !== id);
    if (!rest.length) return { act: { type: 'place', what: { opens: p.tab.opens, title: p.tab.title, id }, side: a.side }, shut: false };
    return { act: { ...a, what: { ...a.what, tabs: rest, shown: rest.includes(a.what.shown) ? a.what.shown : rest[0] } }, shut: false };
  }
  if (a.type === 'top' && a.tab?.tab === id)
    return { act: { ...a, tab: { pane: p.pane, tab: id, made: { opens: p.tab.opens, title: p.tab.title } } }, shut: false };
  // A link followed in it opens in a tab of its own there, as one followed in the floating window does.
  if (t?.type === 'navigate' && t.pane === p.pane)
    return {
      act: tree({ type: 'open', opens: t.opens, from: t.from, running: t.running, title: t.title, to: { pane: p.pane } }),
      shut: true,
    };
  // Its page moved on (another of the page's own tabs, a row chosen) makes it a tab that stays, there, the page it was on behind it.
  if (t?.type === 'choose' && t.tab === id && t.opens !== p.tab.opens) {
    const past = t.replace ? undefined : [{ id, title: p.tab.title, opens: p.tab.opens }];
    return { act: tree({ type: 'open', opens: t.opens, title: t.title, id, past, to: { pane: p.pane } }), shut: true };
  }
  if (a.type === 'closeTabs' && a.tabs.includes(id)) return { act: { ...a, tabs: a.tabs.filter((x) => x !== id) }, shut: true };
  // A tab closed under it leaves it on top.
  if (t?.type === 'closeTab' || t?.type === 'closePane' || t?.type === 'drop' || a.type === 'closeTabs') return { act: a, shut: false };
  const after = reduceWindows(w, a);
  const picked = t?.type === 'select' && t.pane === p.pane;
  if (after !== w && fillsOver(w, a, p.pane)) return { act: a, shut: true };
  return { act: a, shut: picked || showsIn(a, after, p.pane) || paneIn(after, p.pane)?.active !== paneIn(w, p.pane)?.active };
}
