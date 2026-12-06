import { useEffect, useRef, useState } from 'react';
import { read, write } from '#src/persist/kv.ts';
import { heldValue, keepHeld, sweepTabState, tabIds } from '#src/persist/tabState.ts';
import { landed, pushed, restoreViews, type Nav } from '#src/persist/viewSteps.ts';
import { carry, chatOf, ownedBy, pages } from '#src/layout/kinds.tsx';
import { spaceOf, splitSpace } from '#src/connection/clusters.tsx';
import { isWebTab } from '#src/layout/webTabsHere.tsx';
import {
  CLOSED_KEPT,
  closedBy,
  findPane,
  dropTabs,
  initial,
  neighbourOf,
  panes,
  pickInto,
  reduce,
  reopen,
  type Action,
  type Closed,
  type Node,
  type Pane,
} from '#src/layout/tree.ts';

/** The one layout on screen, as in a browser window: a sidebar pick goes to the focused pane's shown tab, the panes stay.
 *  Kept per browser (persist/kv.ts), so a reload keeps it. `focus`: the pane last clicked or typed in. */
const KEY = 'screen';
/** `shut`: tabs closed lately, which a Back step leaves out. */
type Saved = { layout: Node; focus?: string; closed?: Closed[]; shut?: string[] };
const SHUT_KEPT = 200;
const tabsOf = (n: Node) => panes(n).flatMap((p) => p.tabs.map((t) => t.id));

/** Before T9453 each agent and page had a layout of its own (`layouts`, picked by `agent`). The one on screen then is kept, its
 *  tabs naming their agent (its Chat is `chat:<agent>`), and the others are let go. Read only when there is no `screen` yet, so the
 *  old key stays as it was. */
type Old = { agent: string | null; layouts: Record<string, Node> };
const named = (n: Node, agent: string | null): Node =>
  n.kind === 'split'
    ? { ...n, a: named(n.a, agent), b: named(n.b, agent) }
    : {
        ...n,
        tabs: n.tabs.map(({ closable: _pin, ...t }) => {
          if (!t.opens || !agent) return t;
          const { cluster, agent: name } = splitSpace(agent);
          if (t.opens === 'chat') return { ...t, opens: spaceOf(cluster, chatOf(name)) };
          return { ...t, opens: carry(t.opens, agent) };
        }),
      };
function fromOld(): Saved {
  const old = read<Old | null>('layouts', null);
  const key = old?.agent ?? '';
  const n = old?.layouts[key];
  if (!n) return { layout: initial() };
  return { layout: named(n, key.startsWith('page/') ? null : key) };
}
const load = (): Saved => read<Saved | null>(KEY, null) ?? fromOld();

/** The focused pane, else the first. */
const focused = (s: Saved): Pane => (s.focus && findPane(s.layout, s.focus)) || panes(s.layout)[0];

/** The agent a tab shows (its chat, its terminal, its changes), with its cluster, or null. */
export function agentOf(opens: string | undefined): string | null {
  const { cluster, agent: inner } = splitSpace(opens ?? '');
  const name = inner.startsWith('chat:') ? inner.slice(5) : (ownedBy(inner)?.agent ?? null);
  return name ? spaceOf(cluster, name) : null;
}
/** `opens` naming agent `space` (its key with its cluster) when it is one of an agent's kinds that names none yet, so the tab keeps
 *  drawing that agent of that cluster whichever tab has the focus. An `opens` of another cluster than the agent's is left as it is. */
export function carryIn(opens: string, space: string | null): string {
  if (!space) return opens;
  const { cluster, agent } = splitSpace(space);
  const asked = splitSpace(opens);
  if (asked.cluster && asked.cluster !== cluster) return opens;
  const named = carry(asked.agent, agent);
  return named === asked.agent ? opens : spaceOf(cluster, named);
}
const PAGES = new Set(pages.map((p) => p.kind));
/** A tab a click never replaces, for what runs in it: a Web page, a terminal, an agent's screen. */
export const isLiveTab = (opens?: string) => {
  if (isWebTab(opens)) return true;
  const inner = splitSpace(opens ?? '').agent;
  const kind = ownedBy(inner)?.kind ?? inner;
  return kind === 'shell' || kind === 'newshell' || kind === 'screen' || kind.startsWith('shell:');
};
const pickKind = (opens?: string) => (isLiveTab(opens) ? 'kept' : splitSpace(opens ?? '').agent.startsWith('chat:') ? 'chat' : 'other');

/** Layout changes that move the person somewhere: each is a step that Back and Forward walk. Closing, splitting, moving and resizing are not. */
export const MOVES = new Set<Action['type']>(['select', 'open', 'show', 'choose', 'navigate']);

export function useScreenLayout() {
  const [saved, setSaved] = useState(load);
  // Navigation is the browser's history: a move pushes the layout as an entry; any other change rewrites the entry it is on, so
  // Back returns to where the person was with what was open then. Restoring an entry neither pushes nor rewrites.
  const step = useRef<'push' | 'replace' | 'restore'>('replace');
  const last = useRef<string | null>(null);
  const swept = useRef<string | null>(null);
  useEffect(() => {
    write(KEY, saved);
    // A tab the layout has no more takes what it kept with it (persist/tabState); the first run sweeps what earlier ones left.
    const tabs = tabIds([saved.layout]);
    if (tabs !== swept.current) sweepTabState(new Set(tabs.split(' ')));
    swept.current = tabs;
    // The closed list and the focus are not a place: Back and Forward leave them as they are now.
    const json = JSON.stringify(saved.layout);
    const how = step.current;
    step.current = 'replace';
    if (how === 'restore' || json === last.current) return void (last.current = json);
    last.current = json;
    // A move made while the town is open stays in the town (town/history.ts); a modal's mark stays on its own entry.
    const now = (history.state as { nav?: Nav } | null) ?? {};
    if (how === 'push') history.pushState(pushed({ layout: saved.layout }), '');
    else history.replaceState({ ...now, nav: { ...now.nav, layout: saved.layout } }, ''); // keeps an open modal's mark (ui/backCloses)
  }, [saved]);
  useEffect(() => {
    const back = (e: PopStateEvent) => {
      const state = e.state as { nav?: Nav; modal?: boolean } | null;
      const nav = state?.nav;
      // A modal's entry is ui/backCloses.ts's to pass over.
      if (!nav?.layout || state?.modal) return landed(nav?.seq, { changed: true });
      const views = restoreViews(nav, heldValue, keepHeld);
      // What a closed tab showed is not brought back: a step that only it made is passed over (viewSteps.landed).
      const layout = dropTabs(nav.layout as Node, new Set(saved.shut));
      const moved = JSON.stringify(layout) !== JSON.stringify(saved.layout);
      if (moved) {
        step.current = 'restore';
        setSaved((s) => ({ ...s, layout }));
      }
      landed(nav.seq, { changed: moved || views });
    };
    addEventListener('popstate', back);
    return () => removeEventListener('popstate', back);
  }, [saved]);

  const apply = (action: Action) => {
    if (MOVES.has(action.type)) step.current = 'push';
    setSaved((s) => {
      const after = reduce(s.layout, action);
      const gone = closedBy(s.layout, after, action);
      const closed = gone ? [...(s.closed ?? []), gone].slice(-CLOSED_KEPT) : s.closed;
      // A closed tab's state and terminal are gone: Back must not bring it back as an empty shell.
      const left = ['closeTab', 'closePane', 'drop'].includes(action.type)
        ? tabsOf(s.layout).filter((id) => !tabsOf(after).includes(id))
        : [];
      const focus = s.focus && !findPane(after, s.focus) ? (neighbourOf(s.layout, s.focus)?.id ?? s.focus) : s.focus;
      return { ...s, focus, closed, layout: after, shut: [...(s.shut ?? []), ...left].slice(-SHUT_KEPT) };
    });
  };
  /** What a pane already shows takes the focus there (its tab comes up); else the focused pane's shown tab goes to `opens`, as a
   *  browser tab follows a link. */
  const go = (opens: string, title: string) => {
    step.current = 'push';
    setSaved((s) => {
      const all = panes(s.layout);
      const at =
        all.find((p) => p.tabs.find((t) => t.id === p.active)?.opens === opens) ?? all.find((p) => p.tabs.some((t) => t.opens === opens));
      if (!at) {
        const pick = pickInto({ root: s.layout, from: focused(s).id, opens, title, kind: pickKind });
        return { ...s, focus: pick.pane, layout: reduce(s.layout, pick.action) };
      }
      const tab = at.tabs.find((t) => t.opens === opens)!;
      return { ...s, focus: at.id, layout: reduce(s.layout, { type: 'select', pane: at.id, tab: tab.id }) };
    });
  };

  const pane = focused(saved);
  const shown = pane.tabs.find((t) => t.id === pane.active)?.opens;
  const agent = agentOf(shown);
  return {
    /** What the focused tab shows (its `opens`), or undefined for an Empty tab. */
    shown,
    /** The agent the focused tab shows, or null. */
    agent,
    /** The page (Tasks, Requests, Usage) the focused tab is, or null. */
    page: shown && PAGES.has(shown) ? shown : null,
    /** What every pane's shown tab is (an agent's key or a page's kind): the sidebar marks each. */
    onScreen: panes(saved.layout)
      .map((p) => {
        const o = p.tabs.find((t) => t.id === p.active)?.opens;
        return agentOf(o) ?? (o && PAGES.has(o) ? o : null);
      })
      .filter((x): x is string => !!x),
    layout: saved.layout,
    focus: pane.id,
    setFocus: (id: string) => setSaved((s) => (s.focus === id ? s : { ...s, focus: id })),
    select: (key: string) => {
      const { cluster, agent: name } = splitSpace(key);
      const chat = chatOf(name);
      go(spaceOf(cluster, chat), 'Chat');
    },
    selectPage: (kind: string, title: string) => go(kind, title),
    dispatch: apply,
    /** Opens the last close again; `pane` takes the tabs whose own pane is gone. */
    reopenClosed: (into: string) =>
      setSaved((s) => {
        const list = s.closed ?? [];
        const c = list.at(-1);
        if (!c) return s;
        return { ...s, closed: list.slice(0, -1), layout: reopen(s.layout, c, into) };
      }),
  };
}
