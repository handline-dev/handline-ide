// What hangs in an office where the founder can see it: each board, easel and screen with something on it, the squares in front of it
// one stands on to look at it, and what that opens in the nearby window (near.ts). Pure.
import { hungOf } from '#src/layout/kinds.tsx';
import { footprintOf, labelOf, type Rect } from '#src/town/arrange.ts';
import type { OfficeLayout } from '#src/town/offer.ts';
import { holdsOf, opensOf, titleOf, type Pin } from '#src/town/pins.ts';
import { freeAt, type Floor, type Spot } from '#src/town/walk.ts';

/** A piece things hang on, with something on it. `at`: the free squares in front of it, the nearest its middle first; `where`: its
 *  middle on the floor; `one`: the only thing on it, null for a board of several. */
export type Hung = {
  piece: string;
  kind: string;
  foot: Rect;
  at: Spot[];
  where: Spot;
  opens: string;
  title: string;
  one: Pin | null;
  lock: boolean;
};

/** The free squares of `floor` right in front of `foot`, each seen from there past no wall: those whose middle it spans, else its own
 *  middle's. Pieces things hang on face the camera (hang.ts) and do not turn. */
function before(floor: Floor, foot: Rect): Spot[] {
  const { cell, cols, shut } = floor;
  const mid = (foot.x0 + foot.x1) / 2;
  const row = Math.floor((foot.z1 - 1e-6) / cell) + 1;
  const spans = [];
  for (let c = Math.floor(foot.x0 / cell); (c + 0.5) * cell <= foot.x1 + 1e-6; c++) if ((c + 0.5) * cell >= foot.x0 - 1e-6) spans.push(c);
  return (spans.length ? spans : [Math.floor(mid / cell)])
    .filter((c) => row < floor.rows && !shut?.[((row - 1) * cols + c) * 2 + 1])
    .map((c): Spot => [(c + 0.5) * cell, (row + 0.5) * cell])
    .filter((s) => freeAt(floor, s))
    .sort((a, b) => Math.abs(a[0] - mid) - Math.abs(b[0] - mid));
}

/** What hangs in `workspace`'s office as laid out, on its `floor`. The team's board opens the team's page and is none of these. */
export function hungIn({ workspace, layout, floor }: { workspace: string; layout: OfficeLayout; floor: Floor }): Hung[] {
  return layout.pieces.flatMap((p) => {
    const pins = p.pins ?? [];
    if (!pins.length || p.kind === 'teamBoard' || !holdsOf(p.kind).length) return [];
    const one = pins.length === 1 ? pins[0] : null;
    const opens = one ? opensOf(one) : hungOf(workspace, p.id);
    if (!opens) return [];
    const foot = footprintOf(layout, p);
    return {
      piece: p.id,
      kind: p.kind,
      foot,
      at: before(floor, foot),
      where: [(foot.x0 + foot.x1) / 2, (foot.z0 + foot.z1) / 2] as Spot,
      opens,
      title: one ? titleOf(one) : labelOf(p.kind),
      one,
      lock: p.lock === true,
    };
  });
}

/** Whether it is a board, which a click opens for hanging and taking down (HangPanel.tsx); a click on any other walks up to it. */
export const isBoard = (h: Hung) => h.kind === 'board';
