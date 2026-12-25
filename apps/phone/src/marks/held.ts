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
const put = (box: string, list: Marked[]) => {
  if (list.length) boxes.set(box, list);
  else boxes.delete(box);
  listeners.forEach((l) => l());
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
  put(box, list.some((m) => m.id === picture.id) ? list.map((m) => (m.id === picture.id ? next : m)) : [...list, next]);
}
export const dropMarked = (box: string, id: string) =>
  put(
    box,
    markedIn(box).filter((m) => m.id !== id),
  );
export const clearMarked = (box: string) => put(box, []);

export const useMarked = (box: string): Marked[] =>
  useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => void listeners.delete(l);
    },
    () => markedIn(box),
  );
