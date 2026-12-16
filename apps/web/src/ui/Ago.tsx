import { useNow } from '@handline/app-react';
import { agoOrDate } from '@handline/app-core/shared';

/** How long ago `at` was (now, 5m, 2h, 4d), kept true as time passes: the one way a past moment is written. */
export function Ago({ at }: { at: string }) {
  const now = useNow();
  return <>{agoOrDate(at, now)}</>;
}
