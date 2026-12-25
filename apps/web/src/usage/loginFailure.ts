import { classify } from '@handline/app-data';
import type { Failure } from '#src/ui/FailureCard.tsx';
import { failureOf } from '#src/ui/toastFailed.ts';

/** The daemon no longer knows the login: it ran out its time or Handline restarted. For a cancel that is already what was asked. */
export const loginEnded = (e: unknown): boolean => {
  const f = classify(e);
  return f.kind === 'not_found' && /no such login/i.test(f.message);
};

/* eslint-disable handline/copy -- the owner-approved words */
const ENDED: Failure = {
  line: 'This sign-in ended before it finished.',
  details: 'It stays open 10 minutes (GitHub: 15), or Handline restarted. Start again for a new link.',
};
const FAILED_LINE = 'The sign-in failed.';
/* eslint-enable handline/copy */

/** What the window's card says of a login: it ended, it failed with the daemon's reason, or the last step was refused. */
export function failureFor({
  ended,
  failed,
  reason,
  error,
}: {
  ended: boolean;
  failed: boolean;
  reason?: string;
  error: unknown;
}): Failure | undefined {
  if (ended) return ENDED;
  if (failed) return { line: reason ? reason[0].toUpperCase() + reason.slice(1) : FAILED_LINE };
  return error ? failureOf(error) : undefined;
}
