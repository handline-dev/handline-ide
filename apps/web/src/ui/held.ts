// A press that can be taken back: a toast offers Undo, and the press goes when the toast's time is over, or at once when the page closes.
import { createStore } from '#src/persist/store.ts';
import { toast } from '#src/ui/toast.tsx';
import { Undo2 } from 'lucide-react';
import { createElement } from 'react';

/** The undo time, the cluster's setting undo_s (settings.list); 5 until it answers (useUndoSeconds keeps it current). */
export const undoSeconds = createStore(5);

/** Ends the wait of each press held now, to be sent. */
const held = new Set<() => void>();

/** Holds a press for the undo time: true when it is to be sent, false when Undo took it back. */
export function undoable(label: string): Promise<boolean> {
  const ms = undoSeconds.get() * 1000;
  if (!ms) return Promise.resolve(true);
  return new Promise((resolve) => {
    const end = (sent: boolean) => {
      clearTimeout(timer);
      held.delete(send);
      resolve(sent);
    };
    const send = () => {
      close();
      end(true);
    };
    const timer = setTimeout(send, ms);
    const close = toast(label, { ms, action: { label: 'Undo', icon: createElement(Undo2), run: () => end(false) } });
    held.add(send);
  });
}

/** Sends everything held now, waiting for nothing. */
export const sendHeld = () => held.forEach((send) => send());
// A window that closes is gone before what pagehide sends has left it; beforeunload comes early enough. Pagehide is for a page that skips it.
for (const type of ['beforeunload', 'pagehide']) globalThis.window?.addEventListener(type, sendHeld);
