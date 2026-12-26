// Which agents have their Agent screen tab open now, so the chat's small live view of a Mac app folds while the large one is beside it.
import { useSyncExternalStore } from 'react';

const open = new Map<string, number>();
const listeners = new Set<() => void>();
let version = 0;

/** Called while an agent's Agent screen tab is mounted; the returned function ends it. */
export function markScreenOpen(agent: string): () => void {
  open.set(agent, (open.get(agent) ?? 0) + 1);
  version++;
  listeners.forEach((l) => l());
  return () => {
    const n = (open.get(agent) ?? 1) - 1;
    if (n > 0) open.set(agent, n);
    else open.delete(agent);
    version++;
    listeners.forEach((l) => l());
  };
}

const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => void listeners.delete(l);
};

/** Whether the agent's Agent screen tab is open. */
export function useScreenOpen(agent: string): boolean {
  useSyncExternalStore(subscribe, () => version);
  return open.has(agent);
}
