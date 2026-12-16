import { useEffect, useState } from 'react';
import { restOf, type Activity } from '@handline/app-core/shared';

/** Whether `until` is still ahead, turning false by itself when it passes. */
function useAhead(until: string | null | undefined) {
  const at = until ? Date.parse(until) : 0;
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!at) return;
    const left = Math.max(at - Date.now(), 0);
    const t = setTimeout(() => setNow(Date.now()), Math.min(left + 50, 2 ** 31 - 1));
    return () => clearTimeout(t);
  }, [at]);
  return at > now;
}

/** `act` as the agent's prompt cache has it (restOf), changing by itself when the cache ends. `cacheUntil` left out: `act` as it is. */
export function useRest(act: Activity, cacheUntil: string | null | undefined): Activity {
  const warm = useAhead(cacheUntil);
  return cacheUntil === undefined ? act : restOf(act, { warm });
}
