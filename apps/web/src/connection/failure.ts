// One plain line for why the desktop app's daemon did not start; its own words go under Details.

/** The store's refusal of a home a newer build has migrated (go/kit/store): only an update helps. */
const NEWER_DATA = /is at schema version \d+, newer than the \d+ this code knows/;
const NOT_ANSWERING = /has not answered/;

export function failureLine(reason: string): string {
  if (NEWER_DATA.test(reason)) return 'A newer version of Handline used this data. Install the latest version.';
  if (NOT_ANSWERING.test(reason)) return 'It is running but does not answer.';
  return 'It stopped while starting.';
}
