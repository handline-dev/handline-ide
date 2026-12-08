// Which task's comment box is writing a Send back: the Ready card's Send back opens it, the box sends the words as the send-back note.
import { useSyncExternalStore } from 'react';

let open: number | null = null;
const listeners = new Set<() => void>();
const tell = () => listeners.forEach((f) => f());

export const openSendBack = (task: number) => {
  open = task;
  tell();
};
export const closeSendBack = () => {
  open = null;
  tell();
};
export const useSendBackOpen = (task: number) =>
  useSyncExternalStore(
    (f) => {
      listeners.add(f);
      return () => listeners.delete(f);
    },
    () => open === task,
  );
