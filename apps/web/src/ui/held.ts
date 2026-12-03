// A press that can be taken back: the screen shows it at once, a toast offers Undo, and it is sent when the toast's time is over.
// What is held lives outside the screens, so leaving one neither sends nor drops it; a page that closes or reloads sends it at once.
import { createStore } from '#src/persist/store.ts';
import { read, write } from '#src/persist/kv.ts';
import { toast } from '#src/ui/toast.tsx';

export type Press = {
  /** What is pressed (one verdict of one task): a second press of it while the first is held does nothing. */
  key: string;
  /** What the screen shows while it is held. */
  value: string;
  /** What the toast says. */
  label: string;
  /** Sends it; settles once the screen can be drawn from the daemon's answer. Must not wait before it calls the daemon. */
  send: () => Promise<unknown>;
  /** Why it must not go now, or null, from what is already here: all a closing page can ask. */
  stale: () => string | null;
  /** Reads what `stale` looks at again, before a send whose time came. */
  refresh: () => Promise<unknown>;
  failed: (e: unknown) => void;
};
export type Held = { value: string; at: string };
type Entry = Held & { press: Press; timer?: ReturnType<typeof setTimeout>; close?: () => void; state: 'held' | 'checking' | 'sent' };

const SECONDS = 'undo-seconds';
function seconds(v: unknown) {
  return typeof v === 'number' && Number.isFinite(v) ? Math.min(30, Math.max(0, v)) : 5;
}
const savedSeconds = read<unknown>(SECONDS, 5);
export const undoSeconds = createStore(seconds(savedSeconds));
export function setUndoSeconds(n: number) {
  write(SECONDS, n);
  undoSeconds.set(n);
}

const held = createStore<ReadonlyMap<string, Entry>>(new Map());
const put = (key: string, e?: Entry) => {
  const next = new Map(held.get());
  if (e) next.set(key, e);
  else next.delete(key);
  held.set(next);
};

/** What is held under `key`, or undefined. */
export const useHeld = (key: string): Held | undefined => held.useValue().get(key);
/** Everything held now, by key. */
export const useAllHeld = (): ReadonlyMap<string, Held> => held.useValue();
/** The key a verdict on a task is held under. */
export const verdictKey = (daemon: string, task: number) => `verdict:${daemon}:${task}`;

export function hold(press: Press) {
  if (held.get().has(press.key)) return;
  const entry: Entry = { value: press.value, at: new Date().toISOString(), press, state: 'held' };
  put(press.key, entry);
  const ms = undoSeconds.get() * 1000;
  if (!ms) return void go(entry, { refresh: false });
  entry.timer = setTimeout(() => void go(entry, { refresh: true }), ms);
  entry.close = toast(press.label, { ms, action: { label: 'Undo', run: () => undo(entry) } });
}

function undo(e: Entry) {
  if (e.state !== 'held') return;
  clearTimeout(e.timer);
  put(e.press.key);
}

async function go(e: Entry, { refresh }: { refresh: boolean }) {
  // A closing page (no refresh) overtakes a check on its way: the check's answer would come too late.
  if (e.state === 'sent' || (refresh && e.state === 'checking')) return;
  e.state = refresh ? 'checking' : 'sent';
  clearTimeout(e.timer);
  e.close?.();
  try {
    if (refresh) {
      await e.press.refresh().catch((err: unknown) => {
        if (e.state === 'checking') throw err;
      });
      if (e.state !== 'checking') return;
      e.state = 'sent';
    }
    const why = e.press.stale();
    if (why) toast(why, { tone: 'warning', ms: 8000 });
    else await e.press.send();
  } catch (err) {
    e.press.failed(err);
  } finally {
    if (held.get().get(e.press.key) === e) put(e.press.key);
  }
}

/** Sends everything held now, waiting for nothing. */
export const sendHeld = () => held.get().forEach((e) => void go(e, { refresh: false }));
// A window that closes is gone before what pagehide sends has left it; beforeunload comes early enough. Pagehide is for a page that skips it.
for (const type of ['beforeunload', 'pagehide']) globalThis.window?.addEventListener(type, sendHeld);
