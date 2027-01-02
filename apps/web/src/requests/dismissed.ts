// The alerts the app itself draws (no copy, a failed install) that the person dismissed, kept on this Mac. No copy stays away until a
// copy has existed again; a failed install until that tool is no longer failed. Either then shows anew.
import { read, write } from '#src/persist/kv.ts';
import { createStore } from '#src/persist/store.ts';

type Dismissed = { noCopy: boolean; installs: string[] };

const KEPT = 'alerts.dismissed';
const store = createStore<Dismissed>(read(KEPT, { noCopy: false, installs: [] }));

export const useDismissed = store.useValue;

export function setDismissed(change: Partial<Dismissed>) {
  const next = { ...store.get(), ...change };
  write(KEPT, next);
  store.set(next);
}

export const dismissNoCopy = () => setDismissed({ noCopy: true });

export const dismissInstall = (tool: string) => setDismissed({ installs: [...store.get().installs, tool] });
