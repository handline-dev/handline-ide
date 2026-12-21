// The town's windows as data: at most two, floating over the town in a place at its left and one at its right, one maybe filling all the
// room there is while the other is folded to a strip. Each is a layout tree of the app's own (layout/tree.ts); this file only moves tabs between the two and drops one with nothing
// open left. Pure, for the tests.
import {
  closedBy,
  dropTabs,
  holds,
  keptOf,
  minOf,
  newId,
  paneOn,
  panes,
  placeTabs,
  reduce,
  reopen,
  type Action,
  type Closed,
  type Node,
  type Pane,
  type Size,
  type Tab,
  type Target,
} from '#src/layout/tree.ts';
import { isTab, type Asked } from '#src/layout/webFrom.ts';
import { columnsOf, dividedAs, leftOf, sized, widthOf, without } from '#src/town/columns.ts';

export type Side = 'left' | 'right';
export const SIDES: Side[] = ['left', 'right'];
/** A window: its tab bars, and its width in px; `grown`: the panes it widened for, whose width it gives back as they close; `hidden`:
 *  slid out past its side of the town, EDGE px of it in view. */
export type Win = { root: Node; w: number; grown?: string[]; hidden?: boolean };
/** `fill`: the window drawn over all the room there is, its `w` kept for after. `folded`: the window drawn as a strip. */
export type Windows = { left: Win | null; right: Win | null; fill: Side | null; folded: Side | null };

/** A window's width when it opens, and the least it is dragged to. */
export const WIN_W = 480;
export const WIN_MIN = 280;
/** The most of the town's width one window is dragged to. */
export const WIN_MOST = 2 / 3;
/** The width of a folded window's strip, in px. */
export const STRIP = 48;
/** The space a window keeps from the town's edges and from the other window, in px. */
export const GAP = 16;
/** How much of a hidden window stays in view, in px. */
export const EDGE = 40;

/** What goes somewhere: tabs taken from a pane, or a thing to open (a link dragged in, a person clicked; `id`: the tab it is already). */
export type Moving = { from: string; tabs: string[]; shown: string } | (Asked & { title: string; id?: string });

export type WindowAction =
  /** A tab bar's own change, made in the window that holds the pane it names; a move into the other window goes across. `grow`: the
   *  window it lands in widens for the new column (columnIn). */
  | { type: 'tree'; action: Action; grow?: Grow | null }
  /** Brings up the tab that opens this wherever it is, else opens it in `pane` while a window holds it, else in a new window in the
   *  place at `side` while it is free, else in the other place. `id`: the tab as the IDE has it, which it is here too (tree.ts). */
  | ({ type: 'show'; title: string; pane?: string; side?: Side; id?: string } & Asked)
  /** Into the place at `side`: a window of its own there, or tabs joining the one there. */
  | { type: 'place'; what: Moving; side: Side }
  | { type: 'width'; side: Side; w: number }
  /** Gives the window at `side` all the room, the other folded unless it is hidden; none: both are back at their widths. */
  | { type: 'fill'; side: Side | null }
  /** A tab bar or tab let go at the town's top: the window at `side` gets all the room and the other slides out past its side; `tab`: the
   *  tab of its pane `pane` it shows then, put there first as `made` when the pane has it not yet (the Nearby preview). */
  | { type: 'top'; side: Side; tab?: { pane: string; tab: string; made?: { opens: string; title: string } } }
  /** Slides the window at `side` out past that side, or back in at its width. */
  | { type: 'hide'; side: Side }
  | { type: 'unhide'; side: Side }
  /** The two windows trade places, each keeping its width. */
  | { type: 'swap' }
  /** Closes these tabs of a pane at once (a window's Close), so they open again together. */
  | { type: 'closeTabs'; pane: string; tabs: string[] }
  /** Opens a close again (closedIn): in its window while it is there, else in a window of its own at its side. */
  | { type: 'reopen'; closed: ClosedWin };

/** A column a window widens for: `add` px wide, the window `drawn` px wide before, with no pane drawn narrower than `min`; `leaving`: a pane of it that
 *  goes as all its tabs move to the new column. */
export type Grow = { drawn: number; add: number; min: Size; leaving?: string };

/** Tabs a close took, from the window at `side`, `w` px wide then. */
export type ClosedWin = { side: Side; w: number; closed: Closed };

export const NONE: Windows = { left: null, right: null, fill: null, folded: null };

const wins = (w: Windows): Win[] => SIDES.flatMap((s) => w[s] ?? []);
const allPanes = (w: Windows): Pane[] => wins(w).flatMap((x) => panes(x.root));
/** Whether the window at `side` is on screen: there, neither folded nor hidden. */
const inSight = (w: Windows, s: Side) => !!w[s] && w.folded !== s && !w[s].hidden;
/** The panes on screen. */
const drawnPanes = (w: Windows): Pane[] => SIDES.flatMap((s) => (inSight(w, s) ? panes(w[s]!.root) : []));
const opened = (n: Node) => panes(n).some((p) => p.tabs.some((t) => t.opens));
const sideHolding = (w: Windows, id: string) => SIDES.find((s) => w[s] && holds(w[s].root, id));

/** `w` with the window that holds node `id` given f(its tree). */
function onTree(w: Windows, id: string, f: (n: Node) => Node): Windows {
  const side = sideHolding(w, id);
  return side ? { ...w, [side]: { ...w[side]!, root: f(w[side]!.root) } } : w;
}

/** Both windows drawn at their own widths. */
export const unfilled = (w: Windows): Windows => (w.fill || w.folded ? { ...w, fill: null, folded: null } : w);

/** `w` with the window at `side` on screen: neither hidden, folded nor beside one that fills the room. */
function inView(w: Windows, side: Side): Windows {
  const v = w.folded === side || w.fill === other(side) ? unfilled(w) : w;
  const win = v[side];
  return win?.hidden ? { ...v, [side]: { ...win, hidden: false } } : v;
}

/** A window with nothing open left goes; a `fill` that names nothing goes too, and a lone window is never folded. */
function prune(w: Windows): Windows {
  const keep = (x: Win | null) => (x && opened(x.root) ? x : null);
  const next: Windows = { ...w, left: keep(w.left), right: keep(w.right) };
  if (next.fill && !next[next.fill]) next.fill = null;
  if (next.folded && !(next.left && next.right)) next.folded = null;
  const same = SIDES.every((s) => next[s] === w[s]) && next.fill === w.fill && next.folded === w.folded;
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
    const at = allPanes(w).find((p) => p.tabs.some((t) => isTab(t, what)));
    if (!at) return [w, paneOn(what, what.title, what.id)];
    const t = at.tabs.find((x) => isTab(x, what))!;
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
  const v = inView(w, side);
  const there = v[side];
  if (!there) return { ...v, [side]: { root: pane, w: wide } };
  const root = placeTabs({ root: there.root, group: pane.tabs, active: pane.active, to: { pane: last(there.root).id } });
  return { ...v, [side]: { ...there, root } };
}

/** The free place, `side` first; none when both are taken. */
export const freeOf = (w: Windows, side: Side): Side | undefined => [side, other(side)].find((s) => !w[s]);
export const other = (s: Side): Side => (s === 'left' ? 'right' : 'left');

export function reduceWindows(w: Windows, a: WindowAction): Windows {
  const next = change(w, a);
  return prune(giveBack(w, next));
}

const paneIds = (n: Node) => new Set(panes(n).map((p) => p.id));

/** A window without a pane it widened for is as much narrower, its other columns as wide as they were; a column that only moved within the
 *  window keeps its width there. */
function giveBack(was: Windows, w: Windows): Windows {
  return SIDES.reduce((v, side) => {
    const [before, now] = [was[side], v[side]];
    if (!before || !now?.grown || before === now) return v;
    const there = paneIds(now.root);
    const grown = now.grown.filter((id) => there.has(id));
    if (grown.length === now.grown.length) return v;
    const had = paneIds(before.root);
    const moved = [...there].filter((id) => !had.has(id));
    if (moved.length) return { ...v, [side]: { ...now, grown: [...grown, ...moved] } };
    const gone = now.grown.filter((id) => !there.has(id));
    const fitted = gone.reduce(
      ({ root, w, heirs }, id) => {
        const rest = without({ root, id, width: w });
        return { ...rest, heirs: rest.heir ? [...heirs, rest.heir] : heirs };
      },
      { root: before.root, w: before.w, heirs: [] as string[] },
    );
    const keep = [...new Set([...grown, ...fitted.heirs])];
    return { ...v, [side]: { root: dividedAs(now.root, fitted.root), w: Math.max(WIN_MIN, fitted.w), grown: keep } };
  }, w);
}

/** A window's columns before the new one of `grow`: without the pane that goes with what is carried. */
function baseOf(root: Node, { drawn, min, leaving }: Pick<Grow, 'drawn' | 'min' | 'leaving'>) {
  const base = leaving ? without({ root, id: leaving, width: drawn, min }) : { root, w: drawn, heir: null };
  return { ...base, widths: columnsOf(base.root, base.w, min) };
}

/** `w` after `change` put a new column beside a pane of the window at `side`: that window wider by it, the other columns as they were. */
function grownBy({ w, side, grow }: { w: Windows; side: Side; grow: Grow }, next: Windows): Windows {
  const [before, now] = [w[side], next[side]];
  if (!before || !now) return next;
  const had = paneIds(before.root);
  const there = paneIds(now.root);
  const added = [...there].find((id) => !had.has(id));
  if (!added) return next;
  const { widths, heir } = baseOf(before.root, grow);
  widths.set(added, grow.add);
  const wide = widthOf(now.root, widths);
  const was = before.grown ?? [];
  // A column that only moved is one the window widened for when it was one before.
  const moved = !!grow.leaving && was.includes(grow.leaving);
  const widened = wide > grow.drawn + 1 || (moved && !heir);
  const grown = new Set([...was.filter((id) => there.has(id)), ...(moved && heir ? [heir] : []), ...(widened ? [added] : [])]);
  return { ...next, [side]: { root: sized(now.root, widths), w: wide, grown: [...grown] } };
}

/** The window `win` as it would be with the new column of `grow` at `edge` of `pane`: its width, and the column's left edge in it. */
export function grownAs(win: Win, { pane, edge, grow }: { pane: string; edge: 'left' | 'right'; grow: Grow }) {
  const { root, widths } = baseOf(win.root, grow);
  const next = reduce(root, { type: 'open', opens: 'new', title: '', to: { pane, edge } });
  const added = [...paneIds(next)].find((id) => !widths.has(id)) ?? '';
  widths.set(added, grow.add);
  return { w: widthOf(next, widths), left: leftOf(next, added, widths) };
}

/** `w` with `tab` on top in its pane, as let go at the town's top. */
function showingTab(w: Windows, { pane, tab, made }: { pane: string; tab: string; made?: { opens: string; title: string } }): Windows {
  if (made) return change(w, { type: 'tree', action: { type: 'open', ...made, id: tab, to: { pane } } });
  return onTree(w, pane, (n) => reduce(n, { type: 'select', pane, tab }));
}

function change(w: Windows, a: WindowAction): Windows {
  switch (a.type) {
    case 'tree': {
      const act = a.action;
      const to = act.type === 'open' || act.type === 'move' ? sideHolding(w, act.to.pane) : undefined;
      if (a.grow && to) {
        const next = change(w, { type: 'tree', action: act });
        return grownBy({ w, side: to, grow: a.grow }, next);
      }
      // Nothing is open twice in the town: what a tab bar asks to show or open comes up wherever it is open already, a tab by its id first.
      const held = act.type === 'open' && (holdsOpen(w, act) || (!!act.id && allPanes(w).some((p) => p.tabs.some((t) => t.id === act.id))));
      if (act.type === 'show' || held) return change(w, { type: 'show', opens: act.opens, from: act.from, title: act.title, id: act.id });
      if (act.type === 'move') {
        const from = sideHolding(w, act.from);
        if (from && !holds(w[from]!.root, act.to.pane))
          return across({ w, from: act.from, tabs: act.tabs ?? [act.tab], shown: act.tab, to: act.to });
      }
      const id = named(act);
      if (!id) return w;
      // A tab picked in a window that is folded comes into view.
      const at = act.type === 'select' ? sideHolding(w, id) : undefined;
      return onTree(at ? inView(w, at) : w, id, (n) => reduce(n, act));
    }
    case 'show': {
      const asked = { opens: a.opens, from: a.from };
      const at = allPanes(w).find((p) => p.tabs.some((t) => t.id === a.id)) ?? allPanes(w).find((p) => p.tabs.some((t) => isTab(t, asked)));
      if (at)
        return onTree(inView(w, sideHolding(w, at.id)!), at.id, (n) => reduce(n, { type: 'show', ...asked, title: a.title, id: a.id }));
      if (a.pane && allPanes(w).some((p) => p.id === a.pane))
        return onTree(w, a.pane, (n) => reduce(n, { type: 'open', ...asked, title: a.title, to: { pane: a.pane! }, id: a.id }));
      // A new thing goes to the free place or the window in view; only with neither does a hidden window come out with it.
      const side = a.side ?? 'right';
      const to = freeOf(w, side) ?? [side, other(side)].find((s) => !w[s]?.hidden) ?? side;
      return into(w, { pane: paneOn(asked, a.title, a.id), side: to });
    }
    case 'place': {
      const from = 'tabs' in a.what ? sideHolding(w, a.what.from) : undefined;
      const got = take(w, a.what);
      if (!got) return w;
      const [rest, pane] = got;
      const left = prune(rest);
      // A whole window carried to the free place keeps its width.
      const whole = from && !left[from];
      const placed = into(left, { pane, side: a.side, wide: whole ? w[from]!.w : WIN_W });
      // A window that fills the room, carried whole to the free place, still does.
      return whole && w.fill === from && !left[a.side] ? { ...placed, fill: a.side } : placed;
    }
    case 'width': {
      const there = w[a.side];
      return there ? { ...w, [a.side]: { ...there, w: a.w }, fill: w.fill === a.side ? null : w.fill } : w;
    }
    case 'fill': {
      if (!a.side || !w[a.side]) return unfilled(w);
      const beside = w[other(a.side)];
      return { ...inView(w, a.side), fill: a.side, folded: beside && !beside.hidden ? other(a.side) : null };
    }
    case 'top': {
      if (!w[a.side]) return w;
      // A tab gone by the time it is let go does nothing, as a move of one does.
      const { tab } = a;
      if (tab && !tab.made && !allPanes(w).some((p) => p.id === tab.pane && p.tabs.some((t) => t.id === tab.tab))) return w;
      const beside = other(a.side);
      const hid = w[beside] ? change(w, { type: 'hide', side: beside }) : w;
      return change(a.tab ? showingTab(hid, a.tab) : hid, { type: 'fill', side: a.side });
    }
    case 'hide': {
      const win = w[a.side];
      return win ? { ...w, [a.side]: { ...win, hidden: true }, fill: w.fill === a.side ? null : w.fill, folded: null } : w;
    }
    case 'unhide':
      return inView(w, a.side);
    case 'swap':
      return {
        left: w.right,
        right: w.left,
        fill: w.fill && other(w.fill),
        folded: w.folded && other(w.folded),
      };
    case 'closeTabs':
      return onTree(w, a.pane, (n) => dropTabs(n, new Set(a.tabs)));
    case 'reopen':
      return reopenIn(w, a.closed);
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

/** The place whose window `a` closes: the last of its tabs closed. */
export function shutBy(w: Windows, a: WindowAction): Side | null {
  const tree = a.type === 'tree' ? a.action : null;
  const pane = a.type === 'closeTabs' ? a.pane : tree?.type === 'closeTab' || tree?.type === 'closePane' ? tree.pane : null;
  const side = pane ? sideHolding(w, pane) : undefined;
  return side && !reduceWindows(w, a)[side] ? side : null;
}

/** Left and right edges on screen, in px. */
export type Span = { left: number; right: number };

/** Whether a window `wide` px at `side` of a town spanning `town` keeps clear of each of `spans`; a span with no width is a point. */
export function clearAt({ town, side, wide, spans }: { town: Span; side: Side; wide: number; spans: Span[] }): boolean {
  const [left, right] = side === 'left' ? [town.left + GAP, town.left + GAP + wide] : [town.right - GAP - wide, town.right - GAP];
  return spans.every((span) => span.right <= left || span.left >= right);
}

/** The tabs `ids` of pane `pane` as one close; a terminal, whose shell goes with it, is not kept. */
function closedTabs(w: Windows, pane: string, ids: string[]): ClosedWin | null {
  const side = sideHolding(w, pane);
  const p = allPanes(w).find((x) => x.id === pane);
  const tabs = (p?.tabs ?? [])
    .map((tab, index) => ({ tab, index }))
    .filter(({ tab }) => ids.includes(tab.id) && tab.opens && !tab.opens.startsWith('shell:'))
    .map(keptOf);
  return side && tabs.length ? { side, w: w[side]!.w, closed: { pane, tabs } } : null;
}

/** `w` with a close opened again: what is open already comes up where it is; the rest goes back where it stood in its window, or into a
 *  window of its own at its side when that window is gone. */
function reopenIn(w: Windows, c: ClosedWin): Windows {
  const open = c.closed.tabs.filter(({ tab }) => holdsOpen(w, { opens: tab.opens!, from: tab.from }));
  const shown = open.reduce((v, { tab }) => change(v, { type: 'show', opens: tab.opens!, from: tab.from, title: tab.title }), w);
  const tabs = c.closed.tabs.filter((t) => !open.includes(t));
  if (!tabs.length) return shown;
  const v = inView(shown, c.side);
  const there = v[c.side];
  if (there) return { ...v, [c.side]: { ...there, root: reopen(there.root, { ...c.closed, tabs }, last(there.root).id) } };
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
export function sheetOf(w: Windows): Windows {
  const left = w.left ? panes(w.left.root) : [];
  // A phone hides no window.
  const shown = w.right?.hidden ? { ...w.right, hidden: false } : w.right;
  const right = left.reduce<Win | null>((r, p) => {
    if (!r) return { root: p, w: WIN_W };
    const first = panes(r.root)[0].id;
    return { ...r, root: placeTabs({ root: r.root, group: p.tabs, active: p.active, to: { pane: first } }) };
  }, shown);
  return !w.left && !w.fill && shown === w.right ? w : { left: null, right, fill: null, folded: null };
}

/** The least the window is drawn at: each of its columns at `min`. */
export const leastOf = ({ root }: Win, min: Size) => Math.max(WIN_MIN, minOf(root, min).w);

/** Each window's width as drawn in a town `width` px wide: its own (no less than leastOf), a folded one the strip, one that fills the rest; both made narrower
 *  together when they would meet. */
export function widthsIn(width: number, w: Windows, min: Size): Record<Side, number> {
  const own = (win: Win | null) => (win ? Math.max(win.w, leastOf(win, min)) : 0);
  // A hidden window keeps its width out of sight, taking EDGE px of the room where the other would keep a gap.
  const hid = SIDES.filter((s) => w[s]?.hidden);
  const out = Object.fromEntries(hid.map((s) => [s, Math.min(own(w[s]), width - 2 * GAP)]));
  const room = width - (w.left && w.right ? 3 : 2) * GAP - hid.length * (EDGE - GAP);
  if (w.fill || w.folded) {
    const open = w.fill ?? other(w.folded!);
    const rest = Math.max(0, room - (w.folded ? STRIP : 0));
    const wide = w.fill ? rest : Math.min(rest, own(w[open]));
    return { left: 0, right: 0, ...out, ...(w.folded && { [w.folded]: STRIP }), [open]: wide };
  }
  const [l, r] = SIDES.map((s) => (w[s]?.hidden ? 0 : own(w[s])));
  const k = l + r > room && room > 0 ? room / (l + r) : 1;
  return { left: l * k, right: r * k, ...out };
}

/** What a window `drawn` px wide takes of the other's room besides the gap between them: a hidden one its EDGE, less that gap. */
const takenBy = (win: Win, drawn: number) => (win.hidden ? EDGE - GAP : drawn);

/** Whether the window at `side` makes room for the other's edge: both on screen at their own widths. */
const yields = (w: Windows, side: Side) => inSight(w, side) && inSight(w, other(side)) && !w.fill;

/** The most the edge of the window at `side` is dragged to, and a new window there is wide: WIN_MOST of the town, or as wide as it is drawn
 *  already, and never onto the other window; with the other beside it on screen, up to the least that one is drawn at. */
export function mostIn({ width, w, side, min }: { width: number; w: Windows; side: Side; min: Size }): number {
  const wides = widthsIn(width, w, min);
  const there = w[other(side)];
  // Never below its width as drawn, which a town narrower than the two may have made less than that.
  if (there && yields(w, other(side))) return Math.max(width - 3 * GAP - leastOf(there, min), wides[side]);
  const room = width - (there ? 3 : 2) * GAP - (there ? takenBy(there, wides[other(side)]) : 0);
  return Math.min(Math.max(WIN_MIN, width * WIN_MOST, w[side] ? wides[side] : 0), room);
}

/** How wide the window beside the one at `side` is drawn while that one's edge has it `px` wide: as wide as it was, or narrower by as much
 *  as it is pushed, down to its least; null with none beside it on screen. */
export function pushedIn({ width, w, side, min, px }: { width: number; w: Windows; side: Side; min: Size; px: number }): number | null {
  const there = w[other(side)];
  if (!there || !yields(w, other(side))) return null;
  const drawn = widthsIn(width, w, min)[other(side)];
  return Math.max(leastOf(there, min), Math.min(drawn, width - 3 * GAP - px));
}

/** How wide a new column the window at `side` has room to widen for: a new window's width, less where there is less room, down to the least
 *  a pane is drawn at; null with less. `beside`: what something else (the nearby window) takes of the free place, in px; `leaving`: as in Grow. */
export function columnIn({
  width,
  w,
  side,
  min,
  beside = 0,
  leaving,
}: {
  width: number;
  w: Windows;
  side: Side;
  min: Size;
  beside?: number;
  leaving?: string;
}): Grow | null {
  const win = w[side];
  if (!win) return null;
  const wides = widthsIn(width, w, min);
  const across = w[other(side)];
  // A window whose only tab bar is the one carried goes as it lands here.
  const stays = across && across.root.id !== leaving;
  const taken = stays ? takenBy(across, wides[other(side)]) : beside;
  const drawn = wides[side];
  const inWindow = leaving && win.root.id !== leaving && holds(win.root, leaving) ? leaving : undefined;
  const base = baseOf(win.root, { drawn, min, leaving: inWindow }).w;
  const room = width - (taken ? 3 : 2) * GAP - taken - base - 1; // and the divider
  // A column that only moves stays as wide as it was.
  const own = drawn - base - 1;
  const add = Math.min(own > 0 ? own : Math.max(WIN_W, min.w), Math.floor(room));
  return add >= min.w ? { drawn, add, min, leaving: inWindow } : null;
}

/** Where the nearby window goes: floating `width` px wide in the free place, the right first; with no room for it there, a preview tab in
 *  a tab bar (`pane`) on screen: `kept`, the one it is in already, else the last of the window without `keyed`, the one with the keys, so
 *  the window being typed in is never taken, the right first. */
export function nearIn({ width, w, min, keyed, kept }: { width: number; w: Windows; min: Size; keyed?: Side; kept?: string | null }): {
  side: Side;
  width: number;
  pane?: string;
} {
  const own = w.fill ? unfilled(w) : w;
  const free = freeOf(w, 'right');
  const room = free ? mostIn({ width, w: own, side: free, min }) : 0;
  if (free && (!w[other(free)] || room >= Math.min(WIN_W, min.w))) return { side: free, width: Math.min(WIN_W, room) };
  const seen = (['right', 'left'] as const).filter((s) => inSight(w, s));
  const there = kept ? sideHolding(w, kept) : undefined;
  if (there && seen.includes(there)) return { side: there, width: 0, pane: kept! };
  const side = seen.find((s) => s !== keyed) ?? seen[0];
  // Every window slid out or folded, the town is clear for it.
  if (!side) return { side: 'right', width: Math.max(0, Math.min(WIN_W, width - 2 * GAP)) };
  return { side, width: 0, pane: last(w[side]!.root).id };
}

/** How wide the window at `side` is once `what` is let go on that place. */
export const placedWidth = ({ width, w, min, side, what }: { width: number; w: Windows; min: Size; side: Side; what: Moving }) =>
  widthsIn(width, reduceWindows(w, { type: 'place', what, side }), min)[side];

/** The keys of the agents whose chat a tab bar shows now. */
export function chatsShown(w: Windows): Set<string> {
  const keys = drawnPanes(w)
    .map((p) => p.tabs.find((t) => t.id === p.active)?.opens ?? '')
    .filter((o) => o.startsWith('chat:'))
    .map((o) => o.slice(5));
  return new Set(keys);
}

/** The pane that holds the keys: `focus` while it is on screen, else the first on screen. */
export function focusIn(w: Windows, focus: string): string {
  const all = drawnPanes(w);
  return (all.find((p) => p.id === focus) ?? all[0])?.id ?? '';
}

/** The side whose window holds node `id`, if one does. */
export const sideOf = (w: Windows, id: string): Side | undefined => sideHolding(w, id);

/** Whether `tabs` are all that pane `id` holds, so it goes as they move. */
export const takesAll = (w: Windows, id: string, tabs: string[]) =>
  !!allPanes(w)
    .find((p) => p.id === id)
    ?.tabs.every((t) => tabs.includes(t.id));

/** Whether a tab bar holds what is asked, on top or behind another tab. */
export const holdsOpen = (w: Windows, asked: Asked) => allPanes(w).some((p) => p.tabs.some((t) => isTab(t, asked)));

/** The pane on screen showing what is asked, if any. */
export const paneShowing = (w: Windows, asked: Asked) =>
  drawnPanes(w).find((p) => p.tabs.some((t) => t.id === p.active && isTab(t, asked)));
