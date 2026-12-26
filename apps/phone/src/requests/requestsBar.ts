// What the controls in the navigation bar of Requests show and do: the screen sets it, the bar reads it. The bar's options stay as they are,
// so pressing a control never makes the stack draw its screens again.
import { useSyncExternalStore } from 'react';

export interface RequestsBar {
  selecting: boolean;
  toggleSelect: () => void;
  workspaces: readonly { key: string; name: string }[];
  workspace: string | null;
  pickWorkspace: (key: string | null) => void;
}

const idle: RequestsBar = { selecting: false, toggleSelect: () => {}, workspaces: [], workspace: null, pickWorkspace: () => {} };
let now = idle;
const listeners = new Set<() => void>();

export function setRequestsBar(next: RequestsBar) {
  now = next;
  listeners.forEach((l) => l());
}

export const useRequestsBar = (): RequestsBar =>
  useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => void listeners.delete(l);
    },
    () => now,
  );
