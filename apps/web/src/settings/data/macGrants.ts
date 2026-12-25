// This Mac's grants the app asks for, as macOS says them: Screen Recording and Accessibility (the Mac app's shell reads them, as the
// helper holds them) and Notifications (the page's own permission). One read shared by every screen, read again when the window comes back to the front. Nothing off the Mac app.
import { useEffect, useRef, useState } from 'react';
import { toast } from '#src/ui/toast.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { useOnboarding } from '#src/onboarding/data/progress.ts';
import { createStore } from '#src/persist/store.ts';
import { shell } from '#src/shell.ts';

export type Grant = 'notifications' | 'screen' | 'accessibility';
/** The order Allow all walks them: the in-app ask first, then the ones that open the helper's window. */
export const GRANTS: readonly Grant[] = ['notifications', 'screen', 'accessibility'];
/** The order Settings lists them. */
export const GRANTS_LISTED: readonly Grant[] = ['screen', 'accessibility', 'notifications'];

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

/** Each grant on or off, and the ones off in Allow all's order; `shown` is false where the app has no grants to ask (not the Mac app). */
export function useMacGrants() {
  useEffect(watch, []);
  const read = access.useValue();
  const { notify, askNotify } = useOnboarding();
  const on: Record<Grant, boolean> = {
    screen: read?.screen === true,
    accessibility: read?.accessibility === true,
    notifications: notify === 'granted',
  };
  const shown = read !== undefined;
  const firstReadDone = settled.useValue();
  /** The Mac app has grants but the first read is still out: the menu holds the row's place so nothing below it moves. */
  const reading = !firstReadDone && !!shell()?.macAccess;
  /** The grants this build can ask: Accessibility only where the helper reports it. */
  const asked = GRANTS.filter((g) => g !== 'accessibility' || read?.accessibility !== undefined);
  return {
    shown,
    reading,
    on,
    asked,
    missing: shown ? asked.filter((g) => !on[g]) : [],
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
  g === 'screen' || g === 'accessibility'
    ? access.get()?.[g] === true
    : typeof Notification !== 'undefined' && Notification.permission === 'granted';

/** Opens the helper's window on one grant, from a card (a refusal is a toast). */
export async function openGrantWindow(g: Grant) {
  try {
    const refused = refusal(await openPane(g));
    if (refused) toast(`Not opened: ${refused}`, { tone: 'warning' });
  } catch (e) {
    toastFailed('Not opened', e);
  }
}

/** Resolves when the window is in front again, as after System Settings. */
export const nextFocus = () => new Promise<void>((done) => window.addEventListener('focus', () => done(), { once: true }));

/** Each grant's words, the same in Settings and the first run. */
export const GRANT_WORDS: Record<Grant, { word: string; for: string }> = {
  // eslint-disable-next-line handline/copy -- the owner-approved words
  notifications: { word: 'Notifications', for: 'You hear when an agent needs you' },
  screen: { word: 'Screen Recording', for: 'Agents can see app windows' },
  // eslint-disable-next-line handline/copy -- the owner-approved words
  accessibility: { word: 'Accessibility', for: 'Agents can click and type in apps you allow' },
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
