import { closeSettings } from '#src/settings/open.ts';
import { MAC } from '#src/ui/keys.ts';
import { leaving } from '#src/ui/leave.ts';
import type { RecordedServer } from '#src/layout/webFrom.ts';
// Where the app opens a tab: here, beside (a split to the right, or the pane next to it when there is a split already) or below (a
// split down). What an element does to ask for one is openable.tsx.
import { createContext, useContext, useEffect, useRef, type KeyboardEvent, type MouseEvent, type ReactNode } from 'react';

export type How = 'here' | 'tab' | 'side' | 'below';
/** `id`: a tab made already (a Web tab an agent asked for, a tab carried from the town), opened under its own id. `from`: the agent a page is opened from, when that is not the one shown where
 * it was asked; null for no agent. */
export type Made = { id?: string; from?: string | null; running?: RecordedServer };
export type Open = (opens: string, how?: How, made?: Made) => void;

/** How a click or key asks to open; 'here' is what a plain click does where it is: the shown tab goes there, as a browser's does. */
export type Gesture = How;

/** The app's one scheme: Cmd (Ctrl off the Mac) or a middle click opens a new tab, Option (Alt) beside; else here. Below is only
 * in the menu. */
export const howOf = (e: MouseEvent | KeyboardEvent): Gesture =>
  e.metaKey || e.ctrlKey || ('button' in e && e.button === 1) ? 'tab' : e.altKey ? 'side' : 'here';

/** The shortcut a menu shows beside a way to open. */
export const SHORTCUT: Partial<Record<Gesture, string>> = { tab: MAC ? '⌘ click' : 'Ctrl click', side: MAC ? '⌥ click' : 'Alt click' };

/** The pane a view sits in opens tabs next to itself; set by the workspace around each pane. */
export const PaneOpen = createContext<Open | null>(null);
/** The agent the pane a view sits in shows, its key with its cluster: what is dragged out of it is opened from that agent. */
export const PaneAgent = createContext<string | null | undefined>(undefined);
/** The agent whose worktree the files a view names are in, where that is not the pane's own agent (a task's). */
export const FilesOf = createContext<string | null>(null);
/** Whether the pane a view is drawn in has the keys; true outside a pane. */
export const PaneFocused = createContext(true);
/** Closes the tab on screen in this pane, as its × does. */
export const TabClose = createContext<(() => void) | undefined>(undefined);
/** What every pane of the workspace shows now (its active tab's `opens`); empty outside a workspace. */
export const ShownTabs = createContext<ReadonlySet<string>>(new Set());
/** Leaves the tab on screen: back to what it took the place of, else closed. Given only to a diff's own tab. */
export const LeaveTab = createContext<(() => void) | null>(null);
/** Moves the tab a view is drawn in to `opens` in place (same tab, a Back step, or none with `replace`); null outside a pane. */
export const TabRoute = createContext<((opens: string, how?: { replace?: boolean }) => void) | null>(null);

// For callers outside any pane (the sidebar): the workspace on screen, set while it is mounted; a layer over it (the town) takes
// them while it is up.
let shown: Open = () => {};
export const setShownWorkspace = (open: Open) => {
  shown = open;
};
/** Wraps every way in from outside a pane: Settings covers the app, so it closes first, or what opens lands behind it. */
const onScreen =
  <A extends unknown[]>(to: (...a: A) => void) =>
  (...a: A) => {
    leaving();
    closeSettings();
    to(...a);
  };
/** Opens in the workspace on screen, whatever layer is over it. */
export const openOnScreen: Open = onScreen((opens, how, made) => shown(opens, how, made));
let over: Open[] = [];
/** While mounted and `on`, what opens from outside a pane opens through `open` (the latest given), not in the workspace under it. */
export function useOpensOver(open: Open, on = true) {
  const latest = useRef(open);
  useEffect(() => {
    latest.current = open;
  });
  useEffect(() => {
    if (!on) return;
    const mine: Open = (opens, how, made) => latest.current(opens, how, made);
    over = [...over, mine];
    return () => {
      over = over.filter((o) => o !== mine);
    };
  }, [on]);
}

/** Brings up an app page (Usage, Settings…) in place of what is on screen, as the sidebar's page items do; set once by the app. */
let toPage: (kind: string, label: string) => void = () => {};
export const setPageGo = (go: (kind: string, label: string) => void) => {
  toPage = go;
};
export const goPage = onScreen((kind: string, label: string) => (goesOver.at(-1)?.page ?? toPage)(kind, label));

/** Brings up an agent's workspace, as its sidebar row does; set once by the app. */
let toAgent: (key: string) => void = () => {};
export const setAgentGo = (go: (key: string) => void) => {
  toAgent = go;
};
export const goAgent = onScreen((key: string) => (goesOver.at(-1)?.agent ?? toAgent)(key));

/** Brings up where all the agents are (the sidebar); set once by the app. */
let toAgents: () => void = () => {};
export const setAgentsGo = (go: () => void) => {
  toAgents = go;
};
export const goAgents = onScreen(() => (goesOver.at(-1)?.agents ?? toAgents)());

type Goes = { agent: (key: string) => void; page: (kind: string, label: string) => void; agents: () => void };
let goesOver: Goes[] = [];
/** While mounted, goAgent, goPage and goAgents go through `goes` (the latest given), not to the workspace under it. */
export function useGoesOver(goes: Goes) {
  const latest = useRef(goes);
  useEffect(() => {
    latest.current = goes;
  });
  useEffect(() => {
    const mine: Goes = {
      agent: (key) => latest.current.agent(key),
      page: (kind, label) => latest.current.page(kind, label),
      agents: () => latest.current.agents(),
    };
    goesOver = [...goesOver, mine];
    return () => {
      goesOver = goesOver.filter((g) => g !== mine);
    };
  }, []);
}

const InDetail = createContext(false);

/** The detail beside a list (a split view): a plain open there takes a new tab, so the list stays; a code or diff page opens in the shown tab, where Back returns. */
export const DetailOpens = ({ children }: { children: ReactNode }) => <InDetail.Provider value>{children}</InDetail.Provider>;

/** Where an open asked `how` goes from inside a split view's detail or outside it. */
export const howIn = (how: How = 'here', { detail, opens = '' }: { detail: boolean; opens?: string }): How =>
  detail && how === 'here' && !opens.startsWith('code:') && !opens.startsWith('diff') ? 'tab' : how;

/** Opens a tab: from the caller's own pane when it sits in one, else in the workspace on screen. */
export function useOpenTab(): Open {
  const pane = useContext(PaneOpen);
  const detail = useContext(InDetail);
  const open: Open = pane ?? onScreen((opens, how, made) => (over[over.length - 1] ?? shown)(opens, how, made));
  return (opens, how, made) => {
    leaving();
    open(opens, howIn(how, { detail, opens }), made);
  };
}
