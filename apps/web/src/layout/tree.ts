/** The workspace layout as data: a binary tree whose leaves are panes of tabs. Every change is a pure
 * function here, so the view only dispatches and renders, and the rules are tested without a DOM. */

import { uuid } from '#src/ui/uuid.ts';
import { placeOf } from '#src/layout/address.ts';
import { askedOf, isTab, type Asked, type From } from '#src/layout/webFrom.ts';

export type Tab = From & {
  id: string;
  title: string;
  /** What the tab shows; none means a new tab, which offers the choices. */
  opens?: string;
  /** false pins the tab: it cannot be closed or dragged. */
  closable?: boolean;
  /** The pages it showed before (a navigate), oldest first, and those a Back left, nearest first: each without its own. */
  past?: Tab[];
  ahead?: Tab[];
  /** Shown for now, until something else takes its place: drawn in italics with a pin that keeps it (`keep`). */
  preview?: boolean;
};
/** `back`: the tab `active` was opened from; closing `active` before another tab is shown returns there, else to its neighbour. */
export type Pane = { kind: 'pane'; id: string; tabs: Tab[]; active: string; back?: string };
export type Split = { kind: 'split'; id: string; axis: 'x' | 'y'; ratio: number; a: Node; b: Node };
export type Node = Pane | Split;

/** A side of a pane: a new pane goes there. */
export type Edge = 'left' | 'right' | 'up' | 'down';
/** Where a moved tab lands: among a pane's tabs at `index` (end when omitted), or at a pane's edge. */
export type Target = { pane: string; index?: number; edge?: never } | { pane: string; edge: Edge; index?: never };

export type Action =
  | { type: 'select'; pane: string; tab: string }
  | { type: 'clearRunning'; pane: string; tab: string }
  /** `id`: the tab's id when it is made already (a Web tab an agent asked for, its page laid before). `past`: the pages behind it. */
  | ({ type: 'open'; title: string; to: Target; id?: string; past?: Tab[] } & Asked)
  /** Brings up the tab that opens this, wherever it is; else opens it in the first pane. `id`: the tab as the other layout (the IDE,
   *  the town) has it, the one page both show: it comes up first, on what that layout has it on now, and a new one takes its id. */
  | ({ type: 'show'; title: string; id?: string } & Asked)
  /** The tab goes to `opens` and stays the same tab, its kept state with it (a row chosen in its list): a page Back returns from,
   *  unless `replace`: what it leaves is gone (a shell that ended). */
  | { type: 'choose'; pane: string; tab: string; opens: string; title: string; replace?: boolean }
  /** The pane's shown tab goes to `opens` instead, as a browser tab follows a link: a new tab in its place (its kept state stays behind). */
  | ({ type: 'navigate'; pane: string; title: string } & Asked)
  | { type: 'closeTab'; pane: string; tab: string }
  /** The tab goes `by` one page through what it showed, as a browser tab's Back and Forward; none to go to leaves it as it is. */
  | { type: 'step'; pane: string; tab: string; by: -1 | 1 }
  /** A preview tab becomes one that stays. */
  | { type: 'keep'; pane: string; tab: string }
  /** Tabs of what is gone (a deleted agent or workspace): they leave as dropTabs drops them, with no reopen step. */
  | { type: 'drop'; tabs: string[] }
  | { type: 'split'; pane: string; edge: Edge | 'four' }
  | { type: 'closePane'; pane: string }
  /** `tabs`: the tabs moved together, landing in their bar order; `tab` is the one shown after. */
  | { type: 'move'; from: string; tab: string; tabs?: string[]; to: Target }
  | { type: 'resize'; split: string; ratio: number };

/** The most pages a tab keeps to go back to. */
const MAX_PAST = 50;
/** A tab as a page of another's history: without the history it had. */
const page = ({ past: _p, ahead: _a, ...t }: Tab): Tab => t;
/** The pages behind the one `t` goes to next: its own, then `t`; an Empty tab is no page. */
const pastFrom = (t: Tab | undefined) => (t?.opens ? [...(t.past ?? []), page(t)].slice(-MAX_PAST) : t?.past);
/** The same tab gone to `opens`, where it was behind it. */
const turned = (t: Tab, { opens, title, from, running }: Asked & { title: string }): Tab => {
  const past = pastFrom(t);
  return { ...page(t), opens, title, running, ...(from === undefined ? {} : { from }), ...(past?.length ? { past } : {}) };
};
/** Whether the tab has a page to go `by` one to. */
export const canStep = (t: Tab | undefined, by: -1 | 1) => !!(by < 0 ? t?.past?.length : t?.ahead?.length);
/** The tab gone `by` one page: the page it lands on, carrying the rest of the history; null with none there. */
function stepped(t: Tab, by: -1 | 1): Tab | null {
  if (!canStep(t, by)) return null;
  const past = t.past ?? [];
  const ahead = t.ahead ?? [];
  const to = by < 0 ? past[past.length - 1] : ahead[0];
  const left = by < 0 ? { past: past.slice(0, -1), ahead: [page(t), ...ahead] } : { past: [...past, page(t)], ahead: ahead.slice(1) };
  return { ...to, ...(left.past.length ? { past: left.past } : {}), ...(left.ahead.length ? { ahead: left.ahead } : {}) };
}

/** What Back (-1) or Forward does in a pane: a step through the shown tab's pages; at the first page of a tab opened from another that
 *  is still there, closing it, which shows the opener again. Null when it does nothing. */
export function walkOf(p: Pane, by: -1 | 1): Action | null {
  const tab = p.tabs.find((t) => t.id === p.active);
  if (!tab) return null;
  if (canStep(tab, by)) return { type: 'step', pane: p.id, tab: tab.id, by };
  const opener = by < 0 && p.back !== undefined && p.back !== tab.id && p.tabs.some((t) => t.id === p.back);
  return opener && tab.closable !== false ? { type: 'closeTab', pane: p.id, tab: tab.id } : null;
}

/** Unique across reloads too: layouts are saved. */
export const newId = uuid;

export const pane = (tabs: Tab[], active = tabs[0].id): Pane => ({ kind: 'pane', id: newId(), tabs, active });
/** A new tab on what is asked. */
const newTab = ({ opens, from, running }: Asked, title: string, id = newId()): Tab => ({
  id,
  title,
  opens,
  ...(running ? { running } : {}),
  ...(from === undefined ? {} : { from }),
});
export const emptyTab = (): Tab => ({ id: newId(), title: 'New tab' });
export const emptyPane = () => pane([emptyTab()]);
/** A layout's first pane: on `opens` when given, else an Empty tab. */
export const initial = (opens?: string, title = ''): Node => (opens ? paneOn({ opens }, title) : emptyPane());
/** A tab opened straight on a request has its list behind it, so Back goes there. */
function overList(t: Tab): Tab {
  const list = placeOf(t.opens ?? '');
  return list === t.opens || !/(^|\/)requests$/.test(list) ? t : { ...t, past: [{ id: t.id, title: t.title, opens: list }] };
}
/** A pane of one new tab on what is asked. */
export const paneOn = (asked: Asked, title: string, id?: string): Pane => pane([overList(newTab(asked, title, id))]);

const split = (axis: 'x' | 'y', a: Node, b: Node): Split => ({ kind: 'split', id: newId(), axis, ratio: 0.5, a, b });
const unit = (r: number) => Math.min(1, Math.max(0, r));

/** A divider moved by a key: one step of the whole toward `dir`; the split drawing it keeps each side's minimum (shownRatio). */
export const stepRatio = (r: number, dir: -1 | 1) => unit(r + dir * 0.05);

/** A size in px: a pane's, or the least a part of the layout takes. */
export type Size = { w: number; h: number };

/** The least room `node` takes when each pane takes `min`: side by side the widths add up, stacked the heights, with the 1px divider. */
export function minOf(node: Node, min: Size): Size {
  if (node.kind === 'pane') return min;
  const a = minOf(node.a, min);
  const b = minOf(node.b, min);
  return node.axis === 'x' ? { w: a.w + b.w + 1, h: Math.max(a.h, b.h) } : { w: Math.max(a.w, b.w), h: a.h + b.h + 1 };
}

/** The ratio `split` is drawn at in `size` px along its axis (less its divider): its own, moved only as far as keeps each side its minimum. With no room
 *  for both, the sides share it in proportion to their minimums. */
export function shownRatio(split: Split, size: number, min: Size): number {
  const along = (n: Node) => (split.axis === 'x' ? minOf(n, min).w : minOf(n, min).h);
  const a = along(split.a);
  const b = along(split.b);
  if (size <= 0) return split.ratio;
  if (a + b >= size) return a / (a + b);
  return Math.min(1 - b / size, Math.max(a / size, split.ratio));
}

/** `to`, or a tab in its pane when the new pane it asks for has no room there. */
export const withRoom = (to: Target, fits: (pane: string, edge: Edge) => boolean): Target =>
  to.edge && !fits(to.pane, to.edge) ? { pane: to.pane } : to;

/** Whether a pane of `size` has room to split at `edge` into two panes of at least `min`; 'four' needs room both ways. */
export function canSplit(size: Size, edge: Edge | 'four', min: Size): boolean {
  const wide = size.w >= 2 * min.w + 1;
  const tall = size.h >= 2 * min.h + 1;
  if (edge === 'four') return wide && tall;
  return edge === 'left' || edge === 'right' ? wide : tall;
}

/** Whether node `id` (a pane or a split) is in `root`. */
export const holds = (root: Node, id: string): boolean =>
  root.id === id || (root.kind === 'split' && (holds(root.a, id) || holds(root.b, id)));

export function panes(node: Node): Pane[] {
  return node.kind === 'pane' ? [node] : [...panes(node.a), ...panes(node.b)];
}
export const findPane = (root: Node, id: string) => panes(root).find((p) => p.id === id);

/** Where a sidebar pick of `opens` goes from pane `from`: its shown tab follows the link, unless that tab is `kept` (a live one),
 *  which a pick never replaces: then the nearest pane showing a chat follows it, else a new tab opens in `from`. */
export function pickInto({
  root,
  from,
  opens,
  title,
  kind,
}: {
  root: Node;
  from: string;
  opens: string;
  title: string;
  kind: (opens?: string) => 'kept' | 'chat' | 'other';
}): { pane: string; action: Action } {
  const all = panes(root);
  const i = Math.max(
    0,
    all.findIndex((p) => p.id === from),
  );
  const shown = (p: Pane) => p.tabs.find((t) => t.id === p.active)?.opens;
  const at = all[i];
  if (kind(shown(at)) !== 'kept') return { pane: at.id, action: { type: 'navigate', pane: at.id, opens, title } };
  const chat = all
    .map((p, j) => ({ p, d: Math.abs(j - i) }))
    .filter(({ p }) => kind(shown(p)) === 'chat')
    .sort((a, b) => a.d - b.d)[0]?.p;
  if (chat) return { pane: chat.id, action: { type: 'navigate', pane: chat.id, opens, title } };
  return { pane: at.id, action: { type: 'open', opens, title, to: { pane: at.id } } };
}
/** Whether a tab already shows what is asked (a workspace holds one tab per thing it opens). */
export const isOpen = (root: Node, asked: Asked) => panes(root).some((p) => p.tabs.some((t) => isTab(t, asked)));

/** `root` with node `id` replaced by f(node); null removes it and its sibling takes the parent split's place. */
function edit(root: Node, id: string, f: (n: Node) => Node | null): Node | null {
  if (root.id === id) return f(root);
  if (root.kind === 'pane') return root;
  const a = edit(root.a, id, f);
  const b = edit(root.b, id, f);
  if (!a) return b;
  if (!b) return a;
  return a === root.a && b === root.b ? root : { ...root, a, b };
}

function attach(at: Pane, edge: Edge | 'four', added: Pane): Node {
  switch (edge) {
    case 'right':
      return split('x', at, added);
    case 'left':
      return split('x', added, at);
    case 'down':
      return split('y', at, added);
    case 'up':
      return split('y', added, at);
    case 'four':
      return split('x', split('y', at, added), split('y', emptyPane(), emptyPane()));
  }
}

/** Removes a tab; the one shown before it becomes active (else its neighbour), and a pane left with no tabs is removed. */
function withoutTab(p: Pane, tab: string): Pane | null {
  const i = p.tabs.findIndex((t) => t.id === tab);
  const rest = p.tabs.filter((t) => t.id !== tab);
  if (!rest.length) return null;
  if (p.active !== tab) return { ...p, tabs: rest };
  const back = rest.some((t) => t.id === p.back) ? p.back : undefined;
  return { ...p, tabs: rest, active: back ?? (rest[i] ?? rest[i - 1]).id };
}

/** A pane keeps `back` only while the tab opened from it stays shown and `back` is still there; `seen` is an older layout's field. */
function remember(before: Node, after: Node): Node {
  const was = new Map(panes(before).map((p) => [p.id, p]));
  const walk = (n: Node): Node => {
    if (n.kind === 'split') return { ...n, a: walk(n.a), b: walk(n.b) };
    const prev = was.get(n.id);
    const opened = prev?.active !== n.active && prev?.back !== n.back;
    const keep = n.back && (prev?.active === n.active || opened) && n.tabs.some((t) => t.id === n.back);
    if ((keep || !n.back) && !('seen' in n)) return n;
    const { back: _back, seen: _seen, ...rest } = n as Pane & { seen?: unknown };
    return keep ? { ...rest, back: n.back } : rest;
  };
  return after === before ? after : walk(after);
}

/** The pane that takes the focus when pane `id` goes: the nearest one on the side it shared with its sibling. */
export function neighbourOf(root: Node, id: string): Pane | undefined {
  if (root.kind === 'pane') return undefined;
  if (root.a.id === id) return panes(root.b)[0];
  if (root.b.id === id) return panes(root.a).at(-1);
  return holds(root.a, id) ? neighbourOf(root.a, id) : neighbourOf(root.b, id);
}

/** An Empty tab only waits for a choice: anything opened or moved into its pane replaces it. */
function insert({ p, tab, index = p.tabs.length, active }: { p: Pane; tab: Tab | Tab[]; index?: number; active?: string }): Pane {
  const tabs = Array.isArray(tab) ? tab : [tab];
  const before = p.tabs.slice(0, index).filter((t) => t.opens);
  const after = p.tabs.slice(index).filter((t) => t.opens);
  return { ...p, tabs: [...before, ...tabs, ...after], active: active ?? tabs[tabs.length - 1].id };
}

function onPane(root: Node, id: string, f: (p: Pane) => Node | null): Node {
  return edit(root, id, (n) => (n.kind === 'pane' ? f(n) : n)) ?? initial();
}

/** Where a tab opened from pane `from` goes: here, a tab in that pane; beside, a tab in the pane after it, or a new split to its
 * right when it is the last; below, a new split under it. */
export function whereTo(root: Node, from: string, how: 'here' | 'tab' | 'side' | 'below'): Target {
  if (how === 'here' || how === 'tab') return { pane: from };
  if (how === 'below') return { pane: from, edge: 'down' };
  const all = panes(root);
  const next = all[all.findIndex((p) => p.id === from) + 1];
  return next ? { pane: next.id } : { pane: from, edge: 'right' };
}

export function reduce(root: Node, action: Action): Node {
  return remember(root, change(root, action));
}

function change(root: Node, action: Action): Node {
  switch (action.type) {
    case 'select':
      return onPane(root, action.pane, (p) => ({ ...p, active: action.tab }));
    case 'clearRunning':
      return onPane(root, action.pane, (p) => ({
        ...p,
        tabs: p.tabs.map((t) => (t.id === action.tab ? { ...t, running: undefined } : t)),
      }));
    case 'open': {
      const tab = { ...newTab(action, action.title, action.id), ...(action.past ? { past: action.past } : {}) };
      const to = action.to;
      return onPane(root, to.pane, (p) =>
        to.edge ? attach(p, to.edge, pane([tab])) : { ...insert({ p, tab, index: to.index }), back: p.active },
      );
    }
    case 'show': {
      const same = action.id && panes(root).find((p) => p.tabs.some((t) => t.id === action.id));
      if (same) {
        const now = (t: Tab): Tab =>
          t.opens === action.opens ? { ...t, ...newTab(action, action.title, t.id), running: action.running } : turned(t, action);
        return onPane(root, same.id, (p) => ({ ...p, tabs: p.tabs.map((t) => (t.id === action.id ? now(t) : t)), active: action.id! }));
      }
      const at = panes(root).find((p) => p.tabs.some((t) => isTab(t, action)));
      if (at) return onPane(root, at.id, (p) => ({ ...p, active: p.tabs.find((t) => isTab(t, action))!.id }));
      return reduce(root, { ...action, type: 'open', to: { pane: panes(root)[0].id } });
    }
    case 'choose':
      return onPane(root, action.pane, (p) => ({
        ...p,
        tabs: p.tabs.map((t) => {
          if (t.id !== action.tab || t.opens === action.opens) return t;
          return action.replace ? { ...t, opens: action.opens, title: action.title } : turned(t, action);
        }),
      }));
    case 'navigate':
      return onPane(root, action.pane, (p) => {
        const was = p.tabs.find((t) => t.id === p.active);
        const past = pastFrom(was);
        const tab = { ...newTab(action, action.title), ...(past?.length ? { past } : {}) };
        return { ...p, tabs: p.tabs.map((t) => (t.id === p.active ? tab : t)), active: tab.id };
      });
    case 'step':
      return onPane(root, action.pane, (p) => {
        const t = p.tabs.find((x) => x.id === action.tab);
        const to = t && stepped(t, action.by);
        if (!to) return p;
        return { ...p, tabs: p.tabs.map((x) => (x.id === action.tab ? to : x)), active: p.active === action.tab ? to.id : p.active };
      });
    case 'keep':
      return onPane(root, action.pane, (p) => ({
        ...p,
        tabs: p.tabs.map((t) => (t.id === action.tab ? { ...t, preview: undefined } : t)),
      }));
    case 'drop':
      return dropTabs(root, new Set(action.tabs));
    case 'closeTab': {
      const p = findPane(root, action.pane);
      const t = p?.tabs.find((x) => x.id === action.tab);
      if (!p || !t || t.closable === false) return root;
      // The last pane keeps a tab bar: closing its last tab leaves an Empty tab.
      if (p.tabs.length === 1 && root.kind === 'pane') {
        const e = emptyTab();
        return { ...p, tabs: [e], active: e.id };
      }
      return onPane(root, p.id, (x) => withoutTab(x, t.id));
    }
    case 'split':
      return onPane(root, action.pane, (p) => attach(p, action.edge, emptyPane()));
    case 'closePane': {
      return root.kind === 'pane' ? root : onPane(root, action.pane, () => null);
    }
    case 'resize':
      return edit(root, action.split, (n) => (n.kind === 'split' ? { ...n, ratio: unit(action.ratio) } : n)) ?? root;
    case 'move':
      return move({ root, from: action.from, ids: action.tabs ?? [action.tab], shown: action.tab, to: action.to });
  }
}

function move({ root, from, ids, shown, to }: { root: Node; from: string; ids: string[]; shown: string; to: Target }): Node {
  const src = findPane(root, from);
  const group = src?.tabs.filter((t) => ids.includes(t.id)) ?? [];
  if (!src || !group.length || !findPane(root, to.pane)) return root;
  const active = group.some((t) => t.id === shown) ? shown : group[group.length - 1].id;
  const moving = new Set(group.map((t) => t.id));
  const edge = to.edge ?? null;
  // Splitting a pane off itself needs another tab to stay behind.
  if (edge && from === to.pane && src.tabs.length === group.length) return root;

  if (!edge && from === to.pane) {
    // Reorder within the bar; the index counts the tabs as they are, the dragged ones included.
    const at = to.index ?? src.tabs.length;
    const rest = src.tabs.filter((t) => !moving.has(t.id));
    const j = at - src.tabs.slice(0, at).filter((t) => moving.has(t.id)).length;
    return onPane(root, from, (p) => ({ ...p, tabs: [...rest.slice(0, j), ...group, ...rest.slice(j)], active }));
  }

  // Into the target first (its id survives), then out of the source, which may then disappear.
  const placed = placeTabs({ root, group, active, to });
  return group.reduce<Node>((n, t) => onPane(n, from, (p) => withoutTab(p, t.id)), placed);
}

/** `root` with `group` put at `to` (among a pane's tabs, or a new pane at its edge), `active` shown. */
export function placeTabs({ root, group, active, to }: { root: Node; group: Tab[]; active: string; to: Target }): Node {
  const edge = to.edge ?? null;
  return onPane(root, to.pane, (p) => (edge ? attach(p, edge, pane(group, active)) : insert({ p, tab: group, index: to.index, active })));
}

/** How many closes Cmd+Shift+T can bring back, per workspace. */
export const CLOSED_KEPT = 20;
/** One close: the tabs it took (one, or a whole pane's) and where they stood. */
export type Closed = { pane: string; tabs: { tab: Tab; index: number }[] };

/** A closed tab as it opens again: what it kept in storage goes with it. */
export const keptOf = <T extends { tab: Tab }>(c: T): T => ({ ...c, tab: { ...c.tab, ...askedOf({ ...c.tab, opens: c.tab.opens! }) } });

/** What `action` closed, taking `root` to `after`, or null. Empty tabs and terminals are not kept: a closed terminal's shell is gone. */
export function closedBy(root: Node, after: Node, action: Action): Closed | null {
  if (action.type !== 'closeTab' && action.type !== 'closePane') return null;
  const p = findPane(root, action.pane);
  if (!p || after === root) return null;
  const tabs = p.tabs
    .map((tab, index) => ({ tab, index }))
    .filter(({ tab }) => (action.type === 'closePane' || tab.id === action.tab) && tab.opens && !tab.opens.startsWith('shell:'))
    .map(keptOf);
  return tabs.length ? { pane: p.id, tabs } : null;
}

/** Opens a close again: each tab where it stood when its pane is still there, else in pane `fallback`; one already open is shown. */
export function reopen(root: Node, c: Closed, fallback: string): Node {
  const there = !!findPane(root, c.pane);
  return c.tabs.reduce((n, { tab, index }) => {
    const asked = { opens: tab.opens!, from: tab.from, running: tab.running };
    if (isOpen(n, asked)) return reduce(n, { type: 'show', ...asked, title: tab.title });
    const to = there ? { pane: c.pane, index } : { pane: findPane(n, fallback) ? fallback : panes(n)[0].id };
    const opened = reduce(n, { type: 'open', ...asked, title: tab.title, to });
    // It comes back with the pages it can go back and forward to.
    const history = { ...(tab.past ? { past: tab.past } : {}), ...(tab.ahead ? { ahead: tab.ahead } : {}) };
    const at = panes(opened).find((p) => p.tabs.some((t) => isTab(t, asked)));
    return at ? onPane(opened, at.id, (p) => ({ ...p, tabs: p.tabs.map((t) => (isTab(t, asked) ? { ...t, ...history } : t)) })) : opened;
  }, root);
}

/** `root` without the tabs `ids`: a pane left with none goes, and the screen keeps at least an Empty tab. */
export function dropTabs(root: Node, ids: ReadonlySet<string>): Node {
  return panes(root).reduce<Node>(
    (n, p) => p.tabs.filter((t) => ids.has(t.id)).reduce<Node>((m, t) => onPane(m, p.id, (x) => withoutTab(x, t.id)), n),
    root,
  );
}
