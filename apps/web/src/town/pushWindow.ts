// The window beside one whose edge is dragged gives it room (pushedIn): drawn narrower as the edge moves, and kept at that width once it is
// let go, as two panes beside a divider share theirs.
import { useMotionValue, type MotionValue } from 'framer-motion';
import type { Size } from '#src/layout/tree.ts';
import { leastOf, other, pushedIn, type Side, type WindowAction, type Windows } from '#src/town/windows.ts';

export function usePush({ width, w, min, act }: { width: number; w: Windows; min: Size; act: (a: WindowAction) => void }) {
  const left = useMotionValue(Infinity);
  const right = useMotionValue(Infinity);
  const caps: Record<Side, MotionValue<number>> = { left, right };
  const pushed = (side: Side, px: number) => pushedIn({ width, w, side, min, px });
  return {
    cap: (side: Side) => caps[side],
    drag: (side: Side, px: number) => {
      const to = pushed(side, px);
      if (to !== null) caps[other(side)].set(to);
    },
    done: (side: Side, px: number) => {
      const [to, there] = [pushed(side, px), w[other(side)]];
      act({ type: 'width', side, w: px });
      // Against its own width, not as drawn: one the town squeezed keeps the width it is let go at too.
      if (to !== null && there && to < Math.max(there.w, leastOf(there, min))) act({ type: 'width', side: other(side), w: to });
      else caps[other(side)].set(Infinity);
    },
    /** Let go where it was pressed, or gone mid-drag: the other is drawn at its own width again. */
    off: (side: Side) => caps[other(side)].set(Infinity),
  };
}
