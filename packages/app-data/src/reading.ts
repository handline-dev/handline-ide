// The agent whose chat has the person's eyes now (the focused pane's chat): its messages are read as they land, so no unread mark
// shows for it, not even for the moment before chat.seen answers.
import { useSyncExternalStore } from 'react';

let reading: string | null = null;
const subs = new Set<() => void>();

/** Sets (or, with null, clears when it is still `agent`'s) the chat being read. */
export function setReading(agent: string | null, was?: string): void {
  if (agent === null && reading !== was) return;
  if (reading === agent) return;
  reading = agent;
  subs.forEach((f) => f());
}

/** The chat being read now, outside React. */
export const readingNow = (): string | null => reading;

export const useReading = (): string | null =>
  useSyncExternalStore(
    (f) => {
      subs.add(f);
      return () => subs.delete(f);
    },
    () => reading,
  );
