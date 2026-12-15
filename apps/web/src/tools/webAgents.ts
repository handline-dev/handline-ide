// What the daemon says about agents in the app's web tabs (T10152's notices): who drives each tab, where it looks, whether the
// person's press paused it, and the tabs it asked to open or close. The decisions are pure functions; the store holds one state.
import type { ShellWebTabNotice } from '@handline/app-core/shared';
import { listeners } from '#src/persist/store.ts';

export type Look = { act: string; box: { x: number; y: number; width: number; height: number } | null; at: number };
/** Where the page of an agent's ask loads its localhost: the master that asked, in this Mac's own cluster (''), not this Mac. */
export const askedOn = (o: { node: string }): { cluster: string; node: string } | null => (o.node ? { cluster: '', node: o.node } : null);
/** `touched`: when the person last pressed or typed on the page. */
export type Driven = { agent: string | null; look: Look | null; held: boolean; touched: number | null };
/** `node`: the master that asked, where the agent's localhost is ('' when not known). */
export type Opening = { open: string; agent: string; url: string; node: string };
/** A tab opened for an agent's ask whose chat has not shown since: its page is laid, hidden, and the tab is in no layout yet. */
export type Kept = { tab: string; agent: string; url: string };
/** A tab the person closed while an agent held it: its page goes on, hidden, until the status bar's Background or its chat's browser
 * item brings it back. */
export type Away = { tab: string; agent: string };
/** `owners`: the agent each tab was opened for, while its page lives. */
export type WebAgents = {
  tabs: Record<string, Driven>;
  opening: Opening[];
  closing: string[];
  kept: Kept[];
  away: Away[];
  owners: Record<string, string>;
};

export const EMPTY: WebAgents = { tabs: {}, opening: [], closing: [], kept: [], away: [], owners: {} };
const NONE: Driven = { agent: null, look: null, held: false, touched: null };

/** The state after one notice; `now` stamps a look. */
export function onNotice(s: WebAgents, n: ShellWebTabNotice, now: number): WebAgents {
  const tab = (t: string, f: (d: Driven) => Driven) => {
    const next = f(s.tabs[t] ?? NONE);
    const tabs = { ...s.tabs };
    if (next.agent || next.held) tabs[t] = next;
    else delete tabs[t];
    return { ...s, tabs };
  };
  switch (n.kind) {
    case 'webtab_open':
      return { ...s, opening: [...s.opening.filter((o) => o.open !== n.open), { open: n.open, agent: n.agent, url: n.url, node: n.node }] };
    case 'webtab_close':
      return { ...tab(n.tab, () => NONE), closing: [...s.closing.filter((t) => t !== n.tab), n.tab] };
    case 'webtab_user': {
      // A new user ends the pause: the daemon gave the tab on.
      const next = tab(n.tab, (d) => (d.agent === (n.agent ?? null) ? d : { ...NONE, agent: n.agent ?? null }));
      if (n.agent) return next;
      // No user: the agent let go of it (its session ended). It is no one's now: a tab the person has laid stays, one only kept for
      // its chat closes, and a background one ends (awayEnded).
      const owners = { ...next.owners };
      delete owners[n.tab];
      const kept = next.kept.some((k) => k.tab === n.tab);
      return { ...next, owners, closing: kept ? [...next.closing.filter((t) => t !== n.tab), n.tab] : next.closing };
    }
    case 'webtab_look':
      return tab(n.tab, (d) => (d.agent ? { ...d, look: { act: n.act, box: n.box ?? null, at: now } } : d));
    case 'webtab_held':
      return tab(n.tab, (d) => ({ ...d, look: null, held: true }));
    case 'webtab_resumed':
      return tab(n.tab, (d) => ({ ...d, held: false }));
    case 'webtab_person':
      return tab(n.tab, (d) => (d.agent ? { ...d, touched: now } : d));
  }
  return s;
}

/** Ask `open` answered by tab `tab`, kept until its agent's chat shows. */
export const keep = (s: WebAgents, open: string, tab: string): WebAgents => {
  const o = s.opening.find((x) => x.open === open);
  if (!o) return s;
  const kept = [...s.kept, { tab, agent: o.agent, url: o.url }];
  return { ...s, opening: s.opening.filter((x) => x !== o), kept, owners: { ...s.owners, [tab]: o.agent } };
};

/** The tabs whose pages are gone are no one's. */
export const forget = (s: WebAgents, tabs: readonly string[]): WebAgents => {
  if (!tabs.some((t) => t in s.owners)) return s;
  const owners = { ...s.owners };
  for (const t of tabs) delete owners[t];
  return { ...s, owners };
};

/** Whether `agent` has a Web tab here, kept or laid: its browser is that tab, not a picture in the Agent screen. */
export const hasWebTab = (s: WebAgents, agent: string) =>
  Object.values(s.owners).includes(agent) || Object.values(s.tabs).some((d) => d.agent === agent);

/** A kept tab leaves the kept list: its chat took it into the layout, or its agent let go of it before. */
export const unkeep = (s: WebAgents, tab: string): WebAgents => ({ ...s, kept: s.kept.filter((k) => k.tab !== tab) });

/** The agent holding a tab: the one driving it, else, before any drives it, the one it was opened for. */
const holder = (s: WebAgents, tab: string): string | null | undefined => (tab in s.tabs ? s.tabs[tab].agent : s.owners[tab]);

/** What a sweep keeps of the pages (`pages`) once the layouts hold `laid`: a kept or background tab laid again is neither any more; a
 * page gone from every layout goes to the background while an agent holds it (`sent`), else it is dropped. */
export function sweep(
  s: WebAgents,
  { laid, pages }: { laid: ReadonlySet<string>; pages: readonly string[] },
): { state: WebAgents; keep: Set<string>; sent: Away[] } {
  const kept = s.kept.filter((k) => !laid.has(k.tab));
  const away = s.away.filter((k) => !laid.has(k.tab));
  const keep = new Set([...laid, ...kept.map((k) => k.tab), ...away.map((k) => k.tab)]);
  const sent: Away[] = [];
  for (const tab of pages) {
    const agent = holder(s, tab);
    if (keep.has(tab) || !agent) continue;
    sent.push({ tab, agent });
    keep.add(tab);
  }
  const same = kept.length === s.kept.length && away.length === s.away.length && !sent.length;
  return { state: same ? s : { ...s, kept, away: [...away, ...sent] }, keep, sent };
}

/** The background tabs whose agent let go of them, or was retired: their pages end. */
export const awayEnded = (s: WebAgents) =>
  s.away.filter((k) => holder(s, k.tab) !== k.agent || s.closing.includes(k.tab)).map((k) => k.tab);

/** The kept tabs the daemon closed: they are in no layout, so the root drops their pages. */
export const keptClosing = (s: WebAgents) => s.kept.filter((k) => s.closing.includes(k.tab)).map((k) => k.tab);

/** How a laid page hides: one an agent uses stays painting, below what a screen can show (hidden, its input and captures hang; at
 * opacity 0 it is not drawn and each capture waits about 3 s); others hide. */
export function hiding({ shown, driven }: { shown: boolean; driven: boolean }): { visibility: 'visible' | 'hidden'; opacity: string } {
  if (shown) return { visibility: 'visible', opacity: '1' };
  return driven ? { visibility: 'visible', opacity: '0.001' } : { visibility: 'hidden', opacity: '1' };
}

/** A look's outline shows this long after the agent's last call, as AgentView.screens' in_use does. */
export const LOOK_MS = 20_000;
/** The agent's cursor dims after this long with no act. */
export const IDLE_MS = 10_000;
/** A page taking focus this soon after the agent acted on it took it from the agent's click, not the person. */
export const GUARD_MS = 1500;

/** Whether the focus the page just took goes back to where it was. */
export const guardFocus = (d: Driven | undefined, now: number) => !!d?.agent && !d.held && !!d.look && now - d.look.at < GUARD_MS;

let state = EMPTY;
const { emit, subscribe } = listeners();
export const webAgents = {
  get: () => state,
  subscribe,
  apply(n: ShellWebTabNotice) {
    state = onNotice(state, n, Date.now());
    emit();
  },
  keep(open: string, tab: string) {
    state = keep(state, open, tab);
    emit();
  },
  forget(tabs: readonly string[]) {
    const next = forget(state, tabs);
    if (next === state) return;
    state = next;
    emit();
  },
  unkeep(tab: string) {
    state = unkeep(state, tab);
    emit();
  },
  closed(tab: string) {
    state = unkeep({ ...state, closing: state.closing.filter((t) => t !== tab) }, tab);
    emit();
  },
  /** Takes a sweep's state. */
  set(next: WebAgents) {
    if (next === state) return;
    state = next;
    emit();
  },
  /** A background tab's page ends. */
  unaway(tab: string) {
    state = { ...state, away: state.away.filter((k) => k.tab !== tab), closing: state.closing.filter((t) => t !== tab) };
    emit();
  },
};
