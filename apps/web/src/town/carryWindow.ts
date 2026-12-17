// A town window carried by its grip (windowGrip.tsx) follows the pointer: moved by how far the pointer is from where the grip was
// pressed, and let go, it glides from there into where it goes (its place, the other one, or hidden at a side).
import { animate, useMotionValue, useReducedMotion, type MotionValue } from 'framer-motion';
import { useState } from 'react';
import type { At } from '#src/layout/paneGrip.tsx';
import type { Side } from '#src/town/windows.ts';

/** How far a carried window is moved from where it is placed, in px. */
export type Shift = { x: MotionValue<number>; y: MotionValue<number> };

/** Which window (by its key, `keys`) is carried or gliding back from being let go, and by how much; `carry` and `move` are the grip's. */
export function useCarry(keys: Record<Side, string>) {
  const x = useMotionValue(0);
  const y = useMotionValue(0);
  const still = useReducedMotion();
  const [carried, setCarried] = useState<Side | null>(null);
  // The key of the window last carried: it keeps the shift as it glides back, a swap having changed its side.
  const [held, setHeld] = useState<string | null>(null);
  const carry = (side: Side | null) => {
    setCarried(side);
    if (side) {
      // Stops a glide back still going, which would pull against the pointer.
      x.jump(0);
      y.jump(0);
      setHeld(keys[side]);
      return;
    }
    for (const v of [x, y]) animate(v, 0, still ? { duration: 0 } : { duration: 0.2, ease: 'easeOut' });
  };
  const move = (by: At) => {
    x.set(by.x);
    y.set(by.y);
  };
  const shiftOf = (key: string): Shift | null => (key === held ? { x, y } : null);
  return { carried, carry, move, shiftOf };
}
