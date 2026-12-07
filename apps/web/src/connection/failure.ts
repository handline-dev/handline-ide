// What the alert says when the desktop app's daemon did not start; the daemon's own words go under Details.
import type { ShellUpdate } from '@handline/app-core/shared';

/** The store's refusal of a home a newer build has migrated (go/kit/store): only an update helps. */
const NEWER_DATA = /is at schema version \d+, newer than the \d+ this code knows/;
const NOT_ANSWERING = /has not answered/;

export type Failure = { newer: boolean; title: string; line: string };

export function failureOf(reason: string): Failure {
  if (NEWER_DATA.test(reason)) return { newer: true, title: 'Handline needs an update', line: 'Your data was saved by a newer version.' };
  const line = NOT_ANSWERING.test(reason) ? 'Handline is running but not responding.' : 'Handline quit while starting.';
  return { newer: false, title: 'Handline could not start', line };
}

/** What Update does with the shell's update as it stands: install the one offered, wait for one installing, retry a failed one, or look. */
export function updateStep(u: Pick<ShellUpdate, 'phase'> | null): 'install' | 'wait' | 'retry' | 'look' {
  if (u?.phase === 'ready' || u?.phase === 'later') return 'install';
  if (u?.phase === 'preparing') return 'wait';
  if (u?.phase === 'failed') return 'retry';
  return 'look';
}
