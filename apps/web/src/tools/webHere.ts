// The web tabs this app holds: an agent's `web_tab` not among them is held by the app on another Mac.
import { listeners } from '#src/persist/store.ts';
import { useSyncExternalStore } from 'react';
import { toast } from '#src/ui/toast.tsx';

let here: ReadonlySet<string> = new Set();
const { emit, subscribe } = listeners();

/** A tab has a page here. One whose page goes stays: the agent's row may name it a moment longer, and it is on no other Mac. */
export function heldHere(tab: string) {
  if (here.has(tab)) return;
  here = new Set([...here, tab]);
  emit();
}
export const useWebTabsHere = () => useSyncExternalStore(subscribe, () => here);

/** The agent each new tab takes the page of (Open here), until its first word to the shell. */
const given = new Map<string, string>();
/** The tab, opened next, takes the agent's page: the agent goes on in it. */
export const giveHere = (tab: string, agent: string) => void given.set(tab, agent);
/** The agent the tab takes the page of, once. */
export const takeGiven = (tab: string) => {
  const agent = given.get(tab);
  given.delete(tab);
  return agent;
};

const failedTabs = new Set<string>();
const failedSubs = listeners();
/** The tabs whose Open here the daemon refused: what was busy on them stops, and why shows. */
export const hereFailed = {
  add(tab: string, message: string) {
    toast(message || 'Could not move the page here', { tone: 'warning' });
    failedTabs.add(tab);
    failedSubs.emit();
  },
  has: (tab: string) => failedTabs.has(tab),
  subscribe: failedSubs.subscribe,
};
