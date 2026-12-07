// The time of day the town and every office show, from this computer's clock: day, evening, and the light turning between them.
import { useEffect, useState } from 'react';

/** When the light turns, in hours: evening comes from DUSK to DARK, and goes from DAWN to DAY. */
const [DAWN, DAY, DUSK, DARK] = [5, 7, 17, 19];
/** How often the clock is read again, in ms. */
const TICK_MS = 60_000;

/** How far into evening `d` is: 0 by day, 1 from evening to dawn, between them while the light turns. */
export function eveningAt(d: Date): number {
  const h = d.getHours() + d.getMinutes() / 60;
  if (h >= DAY && h < DUSK) return 0;
  if (h >= DUSK && h < DARK) return (h - DUSK) / (DARK - DUSK);
  if (h >= DAWN && h < DAY) return (DAY - h) / (DAY - DAWN);
  return 1;
}

/** How far into evening it is now, read again each minute. */
export function useEvening(): number {
  const [evening, setEvening] = useState(() => eveningAt(new Date()));
  useEffect(() => {
    const t = setInterval(() => setEvening(eveningAt(new Date())), TICK_MS);
    return () => clearInterval(t);
  }, []);
  return evening;
}
