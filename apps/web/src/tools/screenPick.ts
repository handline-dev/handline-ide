// The screen an agent's Screen tab shows, picked there or by the chat's button that opened it.
import type { ScreenSource } from '@handline/client';
import { useSyncExternalStore } from 'react';

let picks: Record<string, ScreenSource> = {};
const subs = new Set<() => void>();

export const pickScreen = (agent: string, source: ScreenSource) => {
  picks = { ...picks, [agent]: source };
  subs.forEach((f) => f());
};

const subscribe = (f: () => void) => {
  subs.add(f);
  return () => void subs.delete(f);
};

export const usePickedScreen = (agent: string) => useSyncExternalStore(subscribe, () => picks[agent] ?? null);
