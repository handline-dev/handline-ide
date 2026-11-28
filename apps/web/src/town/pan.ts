// An office bigger than its pane keeps the founder in the middle of the view as it walks, never showing past the room's edges.
import { useSyncExternalStore } from 'react';
import type { Founder } from '#src/town/founder.tsx';
import { inPane, type Pair } from '#src/town/zoom.ts';

/** The room's top left in the pane, in whole pixels: the founder's `spot` (picture pixels) in the middle where the room allows, the room
 *  in the middle where it fits, its top left where the founder is not there yet. */
export function followOf(spot: Pair | null, size: Pair, pane: Pair, scale: number): Pair {
  const o: Pair = spot ? [pane[0] / 2 - spot[0] * scale, pane[1] / 2 - spot[1] * scale] : [0, 0];
  const [x, y] = inPane(o, size, pane, scale);
  return [Math.round(x), Math.round(y)];
}

/** Where the room sits in the pane as the founder walks. */
export function useFollow(
  founder: Founder,
  toPixel: ((x: number, y: number, z: number) => Pair) | null,
  size: Pair,
  pane: Pair,
  scale: number,
) {
  const at = useSyncExternalStore(founder.subscribe, () => {
    const me = founder.get();
    return followOf(me && toPixel ? toPixel(me.at[0], 0, me.at[1]) : null, size, pane, scale).join(',');
  });
  const [x, y] = at.split(',').map(Number);
  return [x, y] as Pair;
}
