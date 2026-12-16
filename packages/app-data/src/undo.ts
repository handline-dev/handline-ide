// A press that can be taken back: the app offers Undo, and the press goes when the time is over, or at once when the app is about to go.
import { port } from '#src/port.ts';

/** The undo time: long enough to see the offer and press Undo, short enough that the press still feels sent. */
export const UNDO_MS = 5000;

/** Holds a press for the undo time: true when it is to be sent, false when Undo took it back. */
export function undoable(label: string): Promise<boolean> {
  return new Promise((resolve) => {
    const end = (sent: boolean) => {
      clearTimeout(timer);
      stay();
      resolve(sent);
    };
    const send = () => {
      close();
      end(true);
    };
    const timer = setTimeout(send, UNDO_MS);
    const close = port().offerUndo({ label, ms: UNDO_MS, undo: () => end(false) });
    const stay = port().onLeave(send);
  });
}
