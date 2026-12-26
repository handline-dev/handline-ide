// Who the next comment on a task hands it to, kept per task while its box is open; none keeps the holder.
import { useSyncExternalStore } from 'react';

const chosen = new Map<number, string>();
const listeners = new Set<() => void>();
const emit = () => listeners.forEach((l) => l());
const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => void listeners.delete(l);
};

export function setAssignTo(task: number, to: string | null) {
  if (to === null) chosen.delete(task);
  else chosen.set(task, to);
  emit();
}

export const useAssignTo = (task: number): string | null => useSyncExternalStore(subscribe, () => chosen.get(task) ?? null);
