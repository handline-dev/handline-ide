// A door swinging (the city's or an office's): how far open it is as time goes, handed to whatever draws its room, which turns the leaf
// in 3D and draws it again (swing.ts). A door opens away from the viewer, behind its frame: a building's into it, an office's into the
// room; or, swung `out`, toward the viewer, past the bottom of its frame.
import { useEffect, useEffectEvent, useLayoutEffect, useState } from 'react';
import { OPEN } from '#src/town/swing.ts';
import { cancelFrame, requestFrame } from '#src/town/frames.ts';

/** `open` swings it open, `shut` from open to shut, `held` shows it open; a new way swings again. */
export type Way = 'open' | 'shut' | 'held';

const MS = 450;

const ease = (k: number) => (k < 0.5 ? 2 * k * k : 1 - (-2 * k + 2) ** 2 / 2);

/** How open a door is, 0 to 1, swinging `way`; `onDone` hears a swing end. */
function useOpen(way: Way, onDone: () => void): number {
  const [open, setOpen] = useState(way === 'open' ? 0 : 1);
  const done = useEffectEvent(onDone);
  useEffect(() => {
    const [from, to] = way === 'open' ? [0, 1] : way === 'shut' ? [1, 0] : [1, 1];
    const still = way === 'held' || matchMedia('(prefers-reduced-motion: reduce)').matches;
    const start = performance.now();
    let frame = 0;
    const tick = (now: number) => {
      const k = still ? 1 : Math.min(1, (now - start) / MS);
      setOpen(from + (to - from) * ease(k));
      if (k < 1) frame = requestFrame(tick);
      else done();
    };
    frame = requestFrame(tick);
    return () => cancelFrame(frame);
  }, [way]);
  return open;
}

/** A door swinging `way`: `onAngle` hears how far open it is, in radians, each time that changes or what it is drawn `on` does, and null
 *  once it is gone (shut); `onDone` hears a swing end. It draws nothing itself. */
export function DoorSwing({
  way,
  on,
  onAngle,
  onDone,
}: {
  way: Way;
  on?: unknown;
  onAngle: (angle: number | null) => void;
  onDone?: () => void;
}) {
  const angle = useOpen(way, () => onDone?.()) * OPEN;
  const draw = useEffectEvent(onAngle);
  useLayoutEffect(() => draw(angle), [angle, on]);
  useLayoutEffect(() => () => draw(null), []);
  return null;
}
