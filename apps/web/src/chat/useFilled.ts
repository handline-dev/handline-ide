// Whether a chat opened for the first time has drawn enough rows to show.
import { type RefObject, useLayoutEffect, useSyncExternalStore } from 'react';

/** Chats drawn once already: a reread (a reconnect) never brings their skeleton back. A small store, so the hook re-reads it. */
const filledChats = new Set<string>();
const filledHeard = new Set<() => void>();
const hearFilled = (f: () => void) => {
  filledHeard.add(f);
  return () => void filledHeard.delete(f);
};
function markFilled(agent: string) {
  filledChats.add(agent);
  for (const f of filledHeard) f();
}

/** Whether the chat shows yet. On first open it waits, its rows drawn but hidden, while they are shorter than the view and older lines
 * remain, reading older pages meanwhile; it shows once, when the rows fill the view or the chat's start is reached. */
export function useFilled({
  agent,
  chat,
  stream,
  drawn,
}: {
  agent: string;
  chat: { hasOlder: boolean; loadingOlder: boolean; olderFailed: boolean; loadOlder: () => void };
  stream: RefObject<HTMLDivElement | null>;
  /** The rows are in the page, so their height can be judged: until then no older page is asked. */
  drawn: boolean;
}): boolean {
  const filled = useSyncExternalStore(hearFilled, () => filledChats.has(agent));
  // Each render of new rows measures again: the chat object is new whenever its lines are.
  useLayoutEffect(() => {
    const box = stream.current;
    if (filled || !box || !drawn) return;
    // Overflow, not the first row's top: at scrollTop 0 that row sits below the page's padding however long the chat is.
    const full = box.scrollHeight > box.clientHeight;
    // A failed older page shows what is there rather than asking again and again.
    if (!chat.hasOlder || full || chat.olderFailed) markFilled(agent);
    else if (!chat.loadingOlder) chat.loadOlder();
  }, [agent, filled, chat, stream, drawn]);
  return filled;
}
