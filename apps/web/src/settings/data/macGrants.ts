// This Mac's grants the app asks for, as macOS says them: Screen Recording (the Mac app's shell reads it) and Notifications (the page's
// own permission). One read shared by every screen, read again when the window comes back to the front. Nothing off the Mac app.
import { useEffect, useRef, useState } from 'react';
import { toast } from '#src/ui/toast.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { useOnboarding } from '#src/onboarding/data/progress.ts';
import { createStore } from '#src/persist/store.ts';
import { shell } from '#src/shell.ts';

export type Grant = 'notifications' | 'screen';
/** The order Allow all walks them: the in-app ask first, then the one that opens System Settings. */
export const GRANTS: readonly Grant[] = ['notifications', 'screen'];

/** Screen Recording: undefined until read, or where the shell reads none (not the Mac app, not a Mac). */
const screen = createStore<boolean | undefined>(undefined);

export async function readScreen(): Promise<void> {
  try {
    const r = await shell()?.macAccess?.();
    if (r?.ok) screen.set(r.access.screen);
  } catch {
    // An unread grant keeps the last answer; the next focus reads again.
  }
}

let watching = false;
function watch() {
  if (watching) return;
  watching = true;
  void readScreen();
  window.addEventListener('focus', () => void readScreen());
}

/** Each grant on or off, and the ones off in Allow all's order; `shown` is false where the app has no grants to ask (not the Mac app). */
export function useMacGrants() {
  useEffect(watch, []);
  const screenOn = screen.useValue();
  const { notify, askNotify } = useOnboarding();
  const on: Record<Grant, boolean> = { screen: screenOn === true, notifications: notify === 'granted' };
  const shown = screenOn !== undefined;
  return {
    shown,
    on,
    missing: shown ? GRANTS.filter((g) => !on[g]) : [],
    /** Whether the page can still ask for it in the app (not asked yet), with no System Settings. */
    asksInApp: (g: Grant) => g === 'notifications' && notify === 'default',
    askNotify,
  };
}

/** The shell's refusal, when its answer is one. */
export const refusal = (r: unknown) =>
  (r as { ok?: boolean; message?: string } | undefined)?.ok === false ? (r as { message: string }).message : null;

/** Opens the grant's System Settings pane (for Screen Recording, after macOS forgets and lists the app anew). */
export const openPane = (g: Grant) => shell()?.fixMacAccess?.({ access: g }) ?? Promise.resolve(undefined);

/** Whether a grant is on now, read outside render (a step of Allow all whose grant came on meanwhile is skipped). */
export const isOnNow = (g: Grant) =>
  g === 'screen' ? screen.get() === true : typeof Notification !== 'undefined' && Notification.permission === 'granted';

/** Resolves when the window is in front again, as after System Settings. */
export const nextFocus = () => new Promise<void>((done) => window.addEventListener('focus', () => done(), { once: true }));

/** Each grant's words, the same in Settings and the first run. */
export const GRANT_WORDS: Record<Grant, { word: string; for: string }> = {
  // eslint-disable-next-line handline/copy -- the owner-approved words
  notifications: { word: 'Notifications', for: 'You hear when an agent needs you' },
  screen: { word: 'Screen Recording', for: 'Agents can see app windows' },
};

type Grants = ReturnType<typeof useMacGrants>;

/** Asks for one grant: in the app where it still can, else its System Settings pane, then (`wait`) for the window to come back. */
export async function askGrant(g: Grant, grants: Grants, { wait }: { wait: boolean }) {
  if (grants.asksInApp(g)) return grants.askNotify();
  const answer = await openPane(g);
  const refused = refusal(answer);
  if (!answer) return; // no shell to open it: nothing to wait for
  if (refused) {
    toast(`Not opened: ${refused}`, { tone: 'warning' });
    return;
  }
  if (wait) {
    await nextFocus();
    await readScreen();
  }
}

/** Allow all's walk over the grants off: the one whose ask is open now and where it is in the walk; `stop` leaves it where it is. */
export function useGrantWalk(grants: Grants) {
  const [walk, setWalk] = useState<{ at: Grant; n: number; of: number } | null>(null);
  const stopped = useRef(false);
  const allowAll = async () => {
    const list = grants.missing;
    stopped.current = false;
    try {
      for (const [i, g] of list.entries()) {
        if (stopped.current) break;
        if (isOnNow(g)) continue;
        setWalk({ at: g, n: i + 1, of: list.length });
        await askGrant(g, grants, { wait: true });
      }
    } catch (e) {
      toastFailed('Not opened', e);
    } finally {
      setWalk(null);
    }
  };
  return {
    walk,
    /** Whether the grant's System Settings pane is open by the walk now. */
    pending: (g: Grant) => walk?.at === g && !grants.asksInApp(g),
    allowAll,
    stop: () => {
      stopped.current = true;
      setWalk(null);
    },
  };
}
