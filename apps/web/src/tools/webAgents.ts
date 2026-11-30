// What the daemon says about agents in the app's web tabs (T10152's notices): who drives each tab, where it looks, whether the
// person's press paused it, and the tabs it asked to open or close. The decisions are pure functions; the store holds one state.
import type { ShellWebTabNotice } from '@handline/app-core';
import { listeners } from '#src/persist/store.ts';

export type Look = { act: string; box: { x: number; y: number; width: number; height: number } | null; at: number };
export type Driven = { agent: string | null; look: Look | null; held: boolean };
export type Opening = { open: string; agent: string; url: string };
export type WebAgents = { tabs: Record<string, Driven>; opening: Opening[]; closing: string[] };

export const EMPTY: WebAgents = { tabs: {}, opening: [], closing: [] };
const NONE: Driven = { agent: null, look: null, held: false };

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
      return { ...s, opening: [...s.opening.filter((o) => o.open !== n.open), { open: n.open, agent: n.agent, url: n.url }] };
    case 'webtab_close':
      return { ...tab(n.tab, () => NONE), closing: [...s.closing.filter((t) => t !== n.tab), n.tab] };
    case 'webtab_user':
      // A new user ends the pause: the person's Continue or the daemon gave the tab on.
      return tab(n.tab, (d) => (d.agent === (n.agent ?? null) ? d : { agent: n.agent ?? null, look: null, held: false }));
    case 'webtab_look':
      return tab(n.tab, (d) => (d.agent ? { ...d, look: { act: n.act, box: n.box ?? null, at: now } } : d));
    case 'webtab_held':
      return tab(n.tab, (d) => ({ ...d, look: null, held: true }));
  }
  return s;
}

/** The open a new tab at `url` answers: the oldest asked for that address. */
export const openFor = (s: WebAgents, url: string) => s.opening.find((o) => o.url === url) ?? null;

/** How a laid page hides: one an agent uses stays painting at opacity 0 (hidden, its input and captures hang); others hide. */
export function hiding(shown: boolean, driven: boolean): { visibility: 'visible' | 'hidden'; opacity: string } {
  if (shown) return { visibility: 'visible', opacity: '1' };
  return driven ? { visibility: 'visible', opacity: '0' } : { visibility: 'hidden', opacity: '1' };
}

/** A look shows this long after the agent's last call, as AgentView.screens' in_use does. */
export const LOOK_MS = 20_000;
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
  /** The open for `url` is taken by a tab; null when none waits. */
  claim(url: string): Opening | null {
    const o = openFor(state, url);
    if (o) {
      state = { ...state, opening: state.opening.filter((x) => x !== o) };
      emit();
    }
    return o;
  },
  /** The person's Continue was taken. */
  resumed(tab: string) {
    const d = state.tabs[tab];
    if (!d) return;
    state = { ...state, tabs: { ...state.tabs, [tab]: { ...d, held: false } } };
    emit();
  },
  closed(tab: string) {
    state = { ...state, closing: state.closing.filter((t) => t !== tab) };
    emit();
  },
};
