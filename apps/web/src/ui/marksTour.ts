// The tour of the marks on the agent rows: each mark registers itself, and the tour walks the kinds present on screen now, one per kind,
// at the first mark of that kind. Seen once by itself; Help runs it again.
import { useEffect, useState } from 'react';
import { createStore } from '#src/persist/store.ts';
import { read, write } from '#src/persist/kv.ts';

/** The tour's order: the kinds of mark that explain themselves. */
export const TOUR_KINDS = ['working', 'resting', 'asleep', 'you', 'error', 'queued', 'server', 'web', 'screen'] as const;
export type TourKind = (typeof TOUR_KINDS)[number];

const marks = createStore<readonly { kind: TourKind; el: HTMLElement }[]>([]);
const at = createStore<TourKind | null>(null);

/** Kinds with a mark on screen now, in the tour's order. */
const present = (): TourKind[] => TOUR_KINDS.filter((k) => marks.get().some((m) => m.kind === k));

/** The first mark of `kind` in the page's order. */
const firstOf = (kind: TourKind): HTMLElement | undefined =>
  marks
    .get()
    .filter((m) => m.kind === kind)
    .map((m) => m.el)
    .sort((a, b) => (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1))[0];

export const useTourTotal = (): number => {
  marks.useValue();
  return present().length;
};

export const startTour = () => {
  write('marks-tour-seen', { seen: true });
  at.set(present()[0] ?? null);
};
export const endTour = () => at.set(null);

/** Starts the tour once by itself, when `ready` (the first run is over and marks are on screen). */
export function useTourStartOnce({ ready }: { ready: boolean }) {
  const total = useTourTotal();
  useEffect(() => {
    if (ready && total > 0 && !read('marks-tour-seen', { seen: false }).seen && at.get() === null) startTour();
  }, [ready, total]);
}

export type TourStep = { index: number; total: number; back: (() => void) | null; next: () => void; end: () => void };

/** A mark's part in the tour: registers it, and says where the tour stands when it is the one being explained (else null). */
export function useTourMark(kind: TourKind | undefined, el: HTMLElement | null): TourStep | null {
  const now = at.useValue();
  marks.useValue();
  const [, bump] = useState(0);
  useEffect(() => {
    if (!kind || !el) return;
    marks.set([...marks.get(), { kind, el }]);
    return () => marks.set(marks.get().filter((m) => m.el !== el));
  }, [kind, el]);
  if (!kind || !el || now !== kind || firstOf(kind) !== el) return null;
  const kinds = present();
  const index = kinds.indexOf(kind);
  const go = (to: TourKind | undefined) => {
    at.set(to ?? null);
    bump((n) => n + 1);
  };
  return {
    index,
    total: kinds.length,
    back: index > 0 ? () => go(kinds[index - 1]) : null,
    next: () => go(kinds[index + 1]),
    end: endTour,
  };
}
