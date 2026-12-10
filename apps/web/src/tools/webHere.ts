// The web tabs this app holds: an agent's `web_tab` not among them is held by the app on another Mac.
import { listeners } from '#src/persist/store.ts';
import { useSyncExternalStore } from 'react';

let here: ReadonlySet<string> = new Set();
const { emit, subscribe } = listeners();

/** A tab has a page here. One whose page goes stays: the agent's row may name it a moment longer, and it is on no other Mac. */
export function heldHere(tab: string) {
  if (here.has(tab)) return;
  here = new Set([...here, tab]);
  emit();
}
export const useWebTabsHere = () => useSyncExternalStore(subscribe, () => here);
