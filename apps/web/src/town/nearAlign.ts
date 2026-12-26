// Which end of the free place the floating nearby window sits at (Windows.tsx): the one it was last dropped at, kept while other windows
// close and the founder walks; else the end nearIn gives it. `inset` is how far in from the town's edge that end is.
import { useState } from 'react';
import { GAP, type Side, type WindowAction } from '#src/town/windows.ts';

type Box = { left: number; top: number; width: number; height: number };

/** What NearWindow does with a drop of its handle: keep an end, show an end's box, or pin it as a tab in a tab bar. */
export type NearMove = {
  set: (align: Side) => void;
  boxOf: (align: Side) => Box;
  pinTo: (what: { opens: string; title: string; pane: string; id?: string }) => void;
  /** Pins it as a tab and gives that window all the room (the nearby window carried to the town's top). */
  fill: (what: { opens: string; title: string; id?: string }) => void;
  /** Gives a full window's room back to the town: the windows stand at their own widths (the breadcrumb leaves the full window). */
  unfill: () => void;
};

export const NO_MOVE: NearMove = {
  set: () => {},
  boxOf: () => ({ left: 0, top: 0, width: 0, height: 0 }),
  pinTo: () => {},
  fill: () => {},
  unfill: () => {},
};

export function useNearAlign({
  side,
  width,
  narrow,
  coverOf,
  rect,
  pinTo,
  act,
}: {
  side: Side;
  width: number;
  narrow: boolean;
  /** How much of the town's `side` a window there takes, in px, gap included. */
  coverOf: (side: Side) => number;
  rect: () => DOMRect;
  pinTo: NearMove['pinTo'];
  act: (a: WindowAction) => void;
}) {
  const fill: NearMove['fill'] = ({ opens, title, id }) => {
    act({ type: 'place', what: { opens, title, id }, side });
    act({ type: 'top', side });
  };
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
  return {
    align,
    inset,
    coverAt,
    move: { set: setKept, boxOf, pinTo, fill, unfill: () => act({ type: 'fill', side: null }) } satisfies NearMove,
  };
}
