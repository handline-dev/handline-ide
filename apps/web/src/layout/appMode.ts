// The app's mode: the IDE (sidebar and tabs) or the town over the whole window (town/mode.tsx). Kept per browser, so the app opens in the
// mode it was left in.
import { read, write } from '#src/persist/kv.ts';
import { createStore } from '#src/persist/store.ts';
import { carryOut } from '#src/layout/carry.ts';

export type AppMode = 'ide' | 'town';
const KEY = 'mode';
const mode = createStore<AppMode>(read<AppMode>(KEY, 'ide') === 'town' ? 'town' : 'ide');

export const useAppMode = mode.useValue;
export const appMode = mode.get;
export const inTown = () => mode.get() === 'town';
export const useInTown = () => useAppMode() === 'town';
export function setAppMode(m: AppMode) {
  if (m !== mode.get()) carryOut(mode.get());
  write(KEY, m);
  mode.set(m);
}
