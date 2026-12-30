// Pictures marked up for the next message, kept as marks until it goes: the viewer puts them here, the box under the chat shows
// them as chips, and the send draws the marks in (Baker.tsx). Kept while the app runs, per box.
import { createContext, useSyncExternalStore } from 'react';
import { keptMarks, type Mark } from '@handline/app-core/shared';

/** A picture with the marks it goes out with; `width` and `height` are its pixels, which the marks are in. */
export type Marked = { id: string; marks: Mark[]; width: number; height: number };

/** The box a screen's pictures can be marked for: set by the screens that have one under their messages. */
export const SendBox = createContext<string | null>(null);

const boxes = new Map<string, Marked[]>();
const listeners = new Set<() => void>();
const NONE: Marked[] = [];
/** How many times notes were added to a box from the viewer. */
const additions = new Map<string, number>();
const put = (box: string, list: Marked[]) => {
  if (list.length) boxes.set(box, list);
  else boxes.delete(box);
  listeners.forEach((l) => l());
};
const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => void listeners.delete(l);
};
export const markedIn = (box: string): Marked[] => boxes.get(box) ?? NONE;

/** Keeps `picture` in the box with its words-bearing marks, in place if it was there; with none it leaves the box. */
export function holdMarks(box: string, picture: Marked): void {
  const marks = keptMarks(picture.marks);
  const list = markedIn(box);
  if (!marks.length)
    return put(
      box,
      list.filter((m) => m.id !== picture.id),
    );
  const next = { ...picture, marks };
  additions.set(box, (additions.get(box) ?? 0) + 1);
  put(box, list.some((m) => m.id === picture.id) ? list.map((m) => (m.id === picture.id ? next : m)) : [...list, next]);
}
export const dropMarked = (box: string, id: string) =>
  put(
    box,
    markedIn(box).filter((m) => m.id !== id),
  );
export const clearMarked = (box: string) => put(box, []);
/** Puts back what a message that did not go had taken, before what was marked since. */
export const giveBackMarked = (box: string, list: Marked[]) => {
  const since = markedIn(box);
  put(box, [...list.filter((m) => !since.some((x) => x.id === m.id)), ...since]);
};

export const useMarked = (box: string): Marked[] => useSyncExternalStore(subscribe, () => markedIn(box));
/** Changes each time notes are added to the box from the viewer. */
export const useNotesAdded = (box: string): number => useSyncExternalStore(subscribe, () => additions.get(box) ?? 0);
