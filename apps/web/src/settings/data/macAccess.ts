// Screen Recording and Accessibility as the Mac app's shell reads them (as the helper holds them): one read shared by every screen, read
// again when the window comes back to the front. Nothing off the Mac app.
import { useEffect } from 'react';
import { createStore } from '#src/persist/store.ts';
import { shell } from '#src/shell.ts';

/** What the shell reads: undefined until read, or where it reads none (not the Mac app, not a Mac). A key missing is a grant it cannot read. */
const access = createStore<{ screen?: boolean; accessibility?: boolean } | undefined>(undefined);

/** Whether the first read has answered (even with nothing to ask). */
const settled = createStore(false);

export async function readScreen(): Promise<void> {
  try {
    const r = await shell()?.macAccess?.();
    if (r?.ok) access.set(r.access.screen === undefined ? undefined : r.access);
  } catch {
    // An unread grant keeps the last answer; the next focus reads again.
  } finally {
    settled.set(true);
  }
}

let watching = false;
function watch() {
  if (watching) return;
  watching = true;
  void readScreen();
  window.addEventListener('focus', () => void readScreen());
}

/** The last read, for code outside render. */
export const screenGrants = () => access.get();

export function useScreenGrants() {
  useEffect(watch, []);
  const read = access.useValue();
  const firstReadDone = settled.useValue();
  return { read, reading: !firstReadDone && !!shell()?.macAccess };
}
