// The town's windows as data: at most two, floating over the town in a place at its left and one at its right, one maybe as big as the
// town. Each is a layout tree of the app's own (layout/tree.ts); this file only moves tabs between the two and drops one with nothing
// open left. Pure, for the tests.
import {
  closedBy,
  dropTabs,
  holds,
  initial,
  newId,
  panes,
  placeTabs,
  reduce,
  reopen,
  type Action,
  type Closed,
  type Node,
  type Pane,
  type Tab,
  type Target,
} from '#src/layout/tree.ts';
import { sameTab } from '#src/layout/address.ts';

export type Side = 'left' | 'right';
export const SIDES: Side[] = ['left', 'right'];
/** A window: its tab bars, and its width in px. */
export type Win = { root: Node; w: number };
/** `max`: the window made as big as the town; `near`: the tab that shows what the founder stands beside, which nothing keeps. */
export type Windows = { left: Win | null; right: Win | null; max: Side | null; near: string | null };

/** A window's width when it opens, and the least it is dragged to. */
export const WIN_W = 480;
export const WIN_MIN = 280;
/** The most of the town's width one window is dragged to. */
export const WIN_MOST = 2 / 3;
/** The space a window keeps from the town's edges and from the other window, in px. */
export const GAP = 16;

/** What goes somewhere: tabs taken from a pane, or a thing to open (a link dragged in, a person clicked). */
export type Moving = { from: string; tabs: string[]; shown: string } | { opens: string; title: string };

export type WindowAction =
  /** A tab bar's own change, made in the window that holds the pane it names; a move into the other window goes across. */
  | { type: 'tree'; action: Action }
  /** Brings up the tab that opens this wherever it is, else opens it in `pane` while a window holds it, else in a new window in the
   *  place at `side` while it is free, else in the other place. */
  | { type: 'show'; opens: string; title: string; pane?: string; side?: Side }
  /** Into the place at `side`: a window of its own there, or tabs joining the one there. */
  | { type: 'place'; what: Moving; side: Side }
  | { type: 'width'; side: Side; w: number }
  /** Makes the window at `side` as big as the town, or none. */
  | { type: 'max'; side: Side | null }
  /** What the founder stands beside, in the nearby tab, or none: the tab goes. */
  | { type: 'near'; opens: string | null; title: string }
  /** Closes these tabs of a pane at once (a window's Close), so they open again together. */
  | { type: 'closeTabs'; pane: string; tabs: string[] }
  /** Opens a close again (closedIn): in its window while it is there, else in a window of its own at its side. */
  | { type: 'reopen'; closed: ClosedWin };

/** Tabs a close took, from the window at `side`, `w` px wide then. */
export type ClosedWin = { side: Side; w: number; closed: Closed };

export const NONE: Windows = { left: null, right: null, max: null, near: null };

const wins = (w: Windows): Win[] => SIDES.flatMap((s) => w[s] ?? []);
const allPanes = (w: Windows): Pane[] => wins(w).flatMap((x) => panes(x.root));
const opened = (n: Node) => panes(n).some((p) => p.tabs.some((t) => t.opens));
const sideHolding = (w: Windows, id: string) => SIDES.find((s) => w[s] && holds(w[s].root, id));

/** Where tab `tab` is: its window's side and its pane. */
function whereTab(w: Windows, tab: string): { side: Side; pane: Pane } | undefined {
  for (const side of SIDES) {
    const root = w[side]?.root;
    const pane = root && panes(root).find((p) => p.tabs.some((t) => t.id === tab));
    if (pane) return { side, pane };
  }
}

/** `w` with the window that holds node `id` given f(its tree). */
function onTree(w: Windows, id: string, f: (n: Node) => Node): Windows {
  const side = sideHolding(w, id);
  return side ? { ...w, [side]: { ...w[side]!, root: f(w[side]!.root) } } : w;
}

/** A window with nothing open left goes, and so do a `max` and a `near` that name nothing. */
function prune(w: Windows): Windows {
  const keep = (x: Win | null) => (x && opened(x.root) ? x : null);
  const next: Windows = { ...w, left: keep(w.left), right: keep(w.right) };
  if (next.max && !next[next.max]) next.max = null;
  if (next.near && !whereTab(next, next.near)) next.near = null;
  const same = SIDES.every((s) => next[s] === w[s]) && next.max === w.max && next.near === w.near;
  return same ? w : next;
}

/** The node an action names, to find the window it is in. */
function named(a: Action): string | null {
  if (a.type === 'move') return a.from;
  if (a.type === 'resize') return a.split;
  if (a.type === 'open') return a.to.pane;
  if (a.type === 'show' || a.type === 'drop') return null;
  return a.pane;
}

/** `w` without the tabs `what` takes, and those tabs as a pane: the source pane itself (its id kept) when they are all of it. */
function take(w: Windows, what: Moving): [Windows, Pane] | null {
  if ('opens' in what) {
    // Open already: that tab goes, so nothing is open twice.
    const at = allPanes(w).find((p) => p.tabs.some((t) => sameTab(t.opens, what.opens)));
    if (!at) return [w, initial(what.opens, what.title) as Pane];
    const t = at.tabs.find((x) => sameTab(x.opens, what.opens))!;
    return take(w, { from: at.id, tabs: [t.id], shown: t.id });
  }
  const src = allPanes(w).find((p) => p.id === what.from);
  const group: Tab[] = src?.tabs.filter((t) => what.tabs.includes(t.id)) ?? [];
  if (!src || !group.length) return null;
  const active = group.some((t) => t.id === what.shown) ? what.shown : group[0].id;
  const ids = new Set(group.map((t) => t.id));
  const rest = onTree(w, src.id, (n) => dropTabs(n, ids));
  const whole = group.length === src.tabs.length;
  return [rest, { kind: 'pane', id: whole ? src.id : newId(), tabs: group, active }];
}

/** The last pane of a tree: tabs that join a window go there. */
const last = (n: Node) => panes(n)[panes(n).length - 1];

/** `pane` into the place at `side`: a window of its own `wide` px when the place is free, else its tabs join the window there. */
function into(w: Windows, { pane, side, wide = WIN_W }: { pane: Pane; side: Side; wide?: number }): Windows {
  const there = w[side];
  if (!there) return { ...w, [side]: { root: pane, w: wide } };
  const root = placeTabs({ root: there.root, group: pane.tabs, active: pane.active, to: { pane: last(there.root).id } });
  return { ...w, [side]: { ...there, root } };
}

/** Tree `n` with pane `pane` going back to tab `back` when the tab shown over it closes. */
const backTo = (n: Node, pane: string, back: string): Node =>
  n.kind === 'split' ? { ...n, a: backTo(n.a, pane, back), b: backTo(n.b, pane, back) } : n.id === pane ? { ...n, back } : n;

/** The free place, `side` first; none when both are taken. */
const freeOf = (w: Windows, side: Side): Side | undefined => [side, other(side)].find((s) => !w[s]);
export const other = (s: Side): Side => (s === 'left' ? 'right' : 'left');

export function reduceWindows(w: Windows, a: WindowAction): Windows {
  const next = prune(change(w, a));
  return a.type === 'near' ? next : prune(settle(w, next, a));
}

/** The nearby tab moved, given a tab beside it while it was a window alone, or its window alone resized, stays as a tab of its own. */
function settle(was: Windows, w: Windows, a: WindowAction): Windows {
  const before = was.near ? whereTab(was, was.near) : undefined;
  const after = w.near ? whereTab(w, w.near) : undefined;
  if (!before || !after) return w;
  const alone = before.pane.tabs.length === 1;
  const moved = before.side !== after.side || before.pane.id !== after.pane.id;
  const grew = alone && after.pane.tabs.length > 1;
  const sized = alone && (a.type === 'width' || a.type === 'max') && a.side === after.side;
  return moved || grew || sized ? { ...w, near: null } : w;
}

/** The windows less the nearby tab, which keeps nothing. */
export function kept(w: Windows): Windows {
  const at = w.near ? whereTab(w, w.near) : undefined;
  if (!at) return w.near ? { ...w, near: null } : w;
  return prune({ ...onTree(w, at.pane.id, (n) => dropTabs(n, new Set([w.near!]))), near: null });
}

/** `to` with the nearby tab `from` has, so a step back keeps what the founder stands beside. */
export function withNear(to: Windows, from: Windows): Windows {
  const at = from.near ? whereTab(from, from.near) : undefined;
  const t = at?.pane.tabs.find((x) => x.id === from.near);
  return t?.opens ? reduceWindows(kept(to), { type: 'near', opens: t.opens, title: t.title }) : kept(to);
}

/** What the nearby tab shows, if one is up. */
export function nearOpens(w: Windows): string | null {
  const at = w.near ? whereTab(w, w.near) : undefined;
  return at?.pane.tabs.find((t) => t.id === w.near)?.opens ?? null;
}

function change(w: Windows, a: WindowAction): Windows {
  switch (a.type) {
    case 'tree': {
      const act = a.action;
      // Nothing is open twice in the town: what a tab bar asks to show or open comes up wherever it is open already.
      if (act.type === 'show' || (act.type === 'open' && holdsOpen(w, act.opens)))
        return change(w, { type: 'show', opens: act.opens, title: act.title });
      if (act.type === 'move') {
        const from = sideHolding(w, act.from);
        if (from && !holds(w[from]!.root, act.to.pane))
          return across({ w, from: act.from, tabs: act.tabs ?? [act.tab], shown: act.tab, to: act.to });
      }
      const id = named(act);
      return id ? onTree(w, id, (n) => reduce(n, act)) : w;
    }
    case 'show': {
      const at = allPanes(w).find((p) => p.tabs.some((t) => sameTab(t.opens, a.opens)));
      if (at) return onTree(w, at.id, (n) => reduce(n, { type: 'show', opens: a.opens, title: a.title }));
      if (a.pane && allPanes(w).some((p) => p.id === a.pane))
        return onTree(w, a.pane, (n) => reduce(n, { type: 'open', opens: a.opens, title: a.title, to: { pane: a.pane! } }));
      const side = a.side ?? 'right';
      return into(w, { pane: initial(a.opens, a.title) as Pane, side: freeOf(w, side) ?? side });
    }
    case 'place': {
      const from = 'from' in a.what ? sideHolding(w, a.what.from) : undefined;
      const got = take(w, a.what);
      if (!got) return w;
      const [rest, pane] = got;
      const left = prune(rest);
      // A whole window carried to the free place keeps its width.
      const whole = from && !left[from];
      const placed = into(left, { pane, side: a.side, wide: whole ? w[from]!.w : WIN_W });
      // A big window carried whole stays big.
      const max = whole && w.max === from ? a.side : placed.max;
      return { ...placed, max, near: pane.tabs.some((t) => t.id === w.near) ? null : placed.near };
    }
    case 'width': {
      const there = w[a.side];
      return there ? { ...w, [a.side]: { ...there, w: a.w } } : w;
    }
    case 'max':
      return { ...w, max: a.side && w[a.side] ? a.side : null };
    case 'closeTabs':
      return onTree(w, a.pane, (n) => dropTabs(n, new Set(a.tabs)));
    case 'reopen':
      return reopenIn(w, a.closed);
    case 'near': {
      const at = w.near ? whereTab(w, w.near) : undefined;
      const gone = at ? prune({ ...onTree(w, at.pane.id, (n) => dropTabs(n, new Set([w.near!]))), near: null }) : { ...w, near: null };
      if (!a.opens) return gone;
      const pane = initial(a.opens, a.title) as Pane;
      // Into the big window while there is one, else a free place, else the right window, which shows what it showed when it goes.
      const side = gone.max ?? freeOf(gone, 'right') ?? 'right';
      const host = gone[side] && last(gone[side].root);
      const placed = into(gone, { pane, side });
      const back = host ? onTree(placed, host.id, (n) => backTo(n, host.id, host.active)) : placed;
      return { ...back, near: pane.tabs[0].id };
    }
  }
}

/** What `a` closes in `w`, or null. */
export function closedIn(w: Windows, a: WindowAction): ClosedWin | null {
  if (a.type === 'closeTabs') return closedTabs(w, a.pane, a.tabs);
  if (a.type !== 'tree' || (a.action.type !== 'closeTab' && a.action.type !== 'closePane')) return null;
  const side = sideHolding(w, a.action.pane);
  if (!side) return null;
  const win = w[side]!;
  const closed = closedBy(win.root, reduce(win.root, a.action), a.action);
  return closed && { side, w: win.w, closed };
}

/** The tabs `ids` of pane `pane` as one close; a terminal, whose shell goes with it, is not kept. */
function closedTabs(w: Windows, pane: string, ids: string[]): ClosedWin | null {
  const side = sideHolding(w, pane);
  const p = allPanes(w).find((x) => x.id === pane);
  const tabs = (p?.tabs ?? [])
    .map((tab, index) => ({ tab, index }))
    .filter(({ tab }) => ids.includes(tab.id) && tab.opens && !tab.opens.startsWith('shell:'));
  return side && tabs.length ? { side, w: w[side]!.w, closed: { pane, tabs } } : null;
}

/** `w` with a close opened again: what is open already comes up where it is; the rest goes back where it stood in its window, or into a
 *  window of its own at its side when that window is gone. */
function reopenIn(w: Windows, c: ClosedWin): Windows {
  const open = c.closed.tabs.filter(({ tab }) => holdsOpen(w, tab.opens!));
  const near = nearOpens(w);
  const up = open.reduce((v, { tab }) => change(v, { type: 'show', opens: tab.opens!, title: tab.title }), w);
  // Asked back, the nearby tab showing it is kept from now on.
  const shown = near && open.some(({ tab }) => tab.opens === near) ? { ...up, near: null } : up;
  const tabs = c.closed.tabs.filter((t) => !open.includes(t));
  if (!tabs.length) return shown;
  const there = shown[c.side];
  if (there) return { ...shown, [c.side]: { ...there, root: reopen(there.root, { ...c.closed, tabs }, last(there.root).id) } };
  const pane: Pane = { kind: 'pane', id: newId(), tabs: tabs.map((t) => t.tab), active: tabs[0].tab.id };
  return into(shown, { pane, side: c.side, wide: c.w });
}

/** Tabs moved from a pane of one window to a pane of the other. */
function across({ w, from, tabs, shown, to }: { w: Windows; from: string; tabs: string[]; shown: string; to: Target }): Windows {
  // A target that is gone takes nothing, so nothing is lost on the way.
  if (!sideHolding(w, to.pane)) return w;
  const got = take(w, { from, tabs, shown });
  if (!got) return w;
  const [rest, pane] = got;
  return onTree(rest, to.pane, (n) => placeTabs({ root: n, group: pane.tabs, active: pane.active, to }));
}

/** The windows on a phone's width: the left window's tabs join the right one's first tab bar (the right window is then a sheet under
 *  the picture), so nothing covers the picture and the sheet is never split into slivers. */
export function sheetOf(all: Windows): Windows {
  const w = kept(all);
  const left = w.left ? panes(w.left.root) : [];
  const right = left.reduce<Win | null>((r, p) => {
    if (!r) return { root: p, w: WIN_W };
    const first = panes(r.root)[0].id;
    return { ...r, root: placeTabs({ root: r.root, group: p.tabs, active: p.active, to: { pane: first } }) };
  }, w.right);
  return !w.left && !w.max ? w : { ...w, left: null, right, max: null };
}

/** Each window's width as drawn in a town `width` px wide: no more than WIN_MOST of it, and both made narrower together when they would
 *  meet. */
export function widthsIn(width: number, w: Windows): Record<Side, number> {
  const most = Math.max(WIN_MIN, width * WIN_MOST);
  const [l, r] = SIDES.map((s) => (w[s] ? Math.min(most, w[s].w) : 0));
  const room = width - (l && r ? 3 : 2) * GAP;
  const k = l + r > room && room > 0 ? room / (l + r) : 1;
  return { left: l * k, right: r * k };
}

/** The keys of the agents whose chat a tab bar shows now. */
export function chatsShown(w: Windows): Set<string> {
  const keys = allPanes(w)
    .map((p) => p.tabs.find((t) => t.id === p.active)?.opens ?? '')
    .filter((o) => o.startsWith('chat:'))
    .map((o) => o.slice(5));
  return new Set(keys);
}

/** The pane that holds the keys: `focus` while it is there, else the big window's first, else the first window's that is not the
 *  nearby tab alone, which takes the keys only when clicked. */
export function focusIn(w: Windows, focus: string): string {
  if (allPanes(w).some((p) => p.id === focus)) return focus;
  const order = w.max ? [w.max, other(w.max)] : SIDES;
  const own = (s: Side) => panes(w[s]!.root).some((p) => p.tabs.some((t) => t.id !== w.near));
  const side = order.find((s) => w[s] && own(s));
  return side ? panes(w[side]!.root)[0].id : '';
}

/** The side whose window holds node `id`, if one does. */
export const sideOf = (w: Windows, id: string): Side | undefined => sideHolding(w, id);

/** Whether a tab bar holds `opens`, on top or behind another tab. */
export const holdsOpen = (w: Windows, opens: string) => allPanes(w).some((p) => p.tabs.some((t) => sameTab(t.opens, opens)));

/** The pane showing `opens`, if any. */
export const paneShowing = (w: Windows, opens: string) =>
  allPanes(w).find((p) => p.tabs.some((t) => t.id === p.active && sameTab(t.opens, opens)));
