// Who swings an office's door: the founder walking out of it, sent there by a click, or one of the people coming or going, one at a time.
import { useState } from 'react';
import { useThroughDoor } from '#src/town/Cast.tsx';
import type { Crowd } from '#src/town/crowd.ts';
import type { Way } from '#src/town/door.tsx';
import type { Founder } from '#src/town/founder.tsx';
import { wayOut } from '#src/town/moves.ts';
import type { Drawn } from '#src/town/office.ts';
import type { Spot } from '#src/town/walk.ts';

/** The door as it swings: `out`, toward the viewer; `from`, where the founder stood when it pushed it open; `crowd`, one of the people
 *  holds it. */
export type Swing = { way: Way; from?: Spot; out?: boolean; crowd?: boolean };

/** The door of `drawn` swinging `swing`: `goOut` walks the founder out of it and then `onBack`; `shutDoor` hears a swing end. */
export function useOfficeDoor({
  swing,
  setSwing,
  founder,
  crowd,
  drawn,
  onBack,
}: {
  swing: Swing | null;
  setSwing: (swing: Swing | null) => void;
  founder: Founder;
  crowd: Crowd;
  drawn: Drawn;
  onBack: () => void;
}) {
  // The door opens for whoever comes near it once it is free, and shuts when nobody is near.
  const through = useThroughDoor(crowd, drawn.stage.door);
  // Where the founder stands to go out once the door is free, after a click on it.
  const [leaving, setLeaving] = useState<Spot | null>(null);
  if (leaving && (!swing || (swing.crowd && swing.way === 'shut'))) {
    setLeaving(null);
    setSwing({ way: 'open', from: leaving, out: true });
  } else if (through && (!swing || (swing.crowd && swing.way === 'shut'))) setSwing({ way: 'open', out: through === 'out', crowd: true });
  else if (!through && swing?.crowd && swing.way === 'open') setSwing({ way: 'shut', out: swing.out, crowd: true });

  /** Walks out of the door: up to it, facing it, then, once nobody else swings it, it opens and the founder goes back to the city. */
  const goOut = () => {
    const entry = drawn.ground.entry;
    founder.go(entry, () => {
      founder.turn('down');
      setLeaving(founder.get()?.at ?? entry);
    });
  };
  const shutDoor = () => {
    if (!swing || swing.way === 'held' || (swing.crowd && swing.way === 'open')) return; // held open till they are through
    if (swing.way !== 'open') return setSwing(null);
    // Sent somewhere else while it opened: it shuts again.
    const [me, from] = [founder.get()?.at, swing.from];
    if (me && from && Math.hypot(me[0] - from[0], me[1] - from[1]) < 0.05) founder.through(wayOut(drawn.stage.door), onBack);
    else setSwing({ way: 'shut', out: true });
  };
  return { goOut, shutDoor };
}
