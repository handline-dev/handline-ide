import { useEffect, useState } from 'react';
import { useSelected } from '@handline/app-react';

/** `on` once it held for `ms`: a connection made again at once is not said. */
export function useHeld(on: boolean, ms: number): boolean {
  const [held, setHeld] = useState(false);
  useEffect(() => {
    if (!on) return;
    const timer = setTimeout(() => setHeld(true), ms);
    return () => {
      clearTimeout(timer);
      setHeld(false);
    };
  }, [on, ms]);
  return held;
}

/** The computer cannot be reached now, and that has lasted. */
export const useLost = () => useHeld(useSelected((x) => x.conn !== 'open' && !x.client.refusal) ?? false, 1500);
