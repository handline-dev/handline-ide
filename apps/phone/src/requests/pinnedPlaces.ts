// Where each section header of Requests is held on screen. A header scrolled past stays at the top, under the ones before it; Your turn and
// Done are held at the bottom while their section is still below. Numbers in, numbers out, so it runs on the UI thread and in a test.
import type { Section } from '#src/requests/SectionHead.tsx';

/** Content y of each header and of the end of Done; -1 for one that is not there. */
export type MarkerYs = Record<Section | 'end', number>;
/** `arrow`: where the section's rows are while none is in view. */
export interface Place {
  y: number;
  arrow: 'none' | 'up' | 'down';
}
export interface Places extends Record<Section, Place> {
  /** The height the held headers take at the top and at the bottom: the scroll bar runs between them. */
  covered: { top: number; bottom: number };
}
const AWAY = -1000;

export function pinnedPlaces(at: { scrolled: number; inset: number; viewHeight: number; head: number; ys: MarkerYs }): Places {
  'worklet';
  const { scrolled, inset, viewHeight, head, ys } = at;
  const seenTop = scrolled + inset;
  const seenBottom = scrolled + viewHeight;
  const pastDone = ys.done >= 0 && seenTop >= ys.end;
  const places: Places = {
    progress: { y: AWAY, arrow: 'none' },
    turn: { y: AWAY, arrow: 'none' },
    done: { y: AWAY, arrow: 'none' },
    covered: { top: 0, bottom: 0 },
  };
  const hold = (section: Section, rowsEnd: number) => {
    const y = ys[section];
    const slot = places.covered.top;
    // Also at its slot exactly, where it covers the list's own header: the scroll bar starts under it there too.
    if (y < 0 || pastDone || y > seenTop + slot + 0.5) return;
    places.covered.top = slot + head;
    places[section] = { y: inset + slot, arrow: rowsEnd >= 0 && rowsEnd <= seenTop + slot + head + 1 ? 'up' : 'none' };
  };
  hold('progress', ys.turn);
  hold('turn', ys.done);
  hold('done', ys.end);
  const holdBelow = (section: Section) => {
    // Held from where its own place would go below its slot: under the header held there already, or out of the view.
    if (ys[section] < 0 || ys[section] <= seenBottom - places.covered.bottom - head) return;
    places.covered.bottom += head;
    places[section] = { y: viewHeight - places.covered.bottom, arrow: 'down' };
  };
  holdBelow('done');
  holdBelow('turn');
  return places;
}
