// Which end of the free place the floating nearby window sits at (Windows.tsx): the one it was last dropped at, kept while other windows
// close and the founder walks; else the end nearIn gives it. `inset` is how far in from the town's edge that end is.
import { useState } from 'react';
import { GAP, type Side } from '#src/town/windows.ts';

type Box = { left: number; top: number; width: number; height: number };

/** What NearWindow does with a drop of its handle: keep an end, show an end's box, or pin it as a tab in a tab bar. */
export type NearMove = {
  set: (align: Side) => void;
  boxOf: (align: Side) => Box;
  pinTo: (what: { opens: string; title: string; pane: string; id?: string }) => void;
};

export const NO_MOVE: NearMove = { set: () => {}, boxOf: () => ({ left: 0, top: 0, width: 0, height: 0 }), pinTo: () => {} };

export function useNearAlign({
  side,
  width,
  narrow,
  coverOf,
  rect,
  pinTo,
}: {
  side: Side;
  width: number;
  narrow: boolean;
  /** How much of the town's `side` a window there takes, in px, gap included. */
  coverOf: (side: Side) => number;
  rect: () => DOMRect;
  pinTo: NearMove['pinTo'];
}) {
  const [kept, setKept] = useState<Side | null>(null);
  const align = narrow ? 'right' : (kept ?? side);
  const inset = narrow ? 0 : coverOf(align);
  const boxOf = (a: Side): Box => {
    const r = rect();
    const edge = coverOf(a);
    return { left: a === 'left' ? r.left + edge + GAP : r.right - edge - GAP - width, top: r.top + GAP, width, height: r.height - 2 * GAP };
  };
  /** How much of the town's `s` side it covers while it floats. */
  const coverAt = (s: Side) => (align === s ? inset + width + GAP : 0);
  return { align, inset, coverAt, move: { set: setKept, boxOf, pinTo } satisfies NearMove };
}
