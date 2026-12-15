// A press that can be taken back: a toast offers Undo, and the press goes when the toast's time is over, or at once when the page closes.
import { toast } from '#src/ui/toast.tsx';
import { Undo2 } from 'lucide-react';
import { createElement } from 'react';

/** The undo time: long enough to see the toast and press Undo, short enough that the press still feels sent. */
export const UNDO_MS = 5000;

/** Ends the wait of each press held now, to be sent. */
const held = new Set<() => void>();

/** Holds a press for the undo time: true when it is to be sent, false when Undo took it back. */
export function undoable(label: string): Promise<boolean> {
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
    const timer = setTimeout(send, UNDO_MS);
    const close = toast(label, { ms: UNDO_MS, action: { label: 'Undo', icon: createElement(Undo2), run: () => end(false) } });
    held.add(send);
  });
}

/** Sends everything held now, waiting for nothing. */
export const sendHeld = () => held.forEach((send) => send());
// A window that closes is gone before what pagehide sends has left it; beforeunload comes early enough. Pagehide is for a page that skips it.
for (const type of ['beforeunload', 'pagehide']) globalThis.window?.addEventListener(type, sendHeld);
