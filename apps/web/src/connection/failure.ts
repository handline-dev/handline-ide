// What the alert says when the desktop app's daemon did not start; the daemon's own words go under Details.
import type { ShellUpdate } from '@handline/app-core/shared';

/** The store's refusal of a home a newer build has migrated (go/kit/store): only an update helps. */
const NEWER_DATA = /is at schema version \d+, newer than the \d+ this code knows/;
const NO_VPN = /plain HTTP, which only a VPN interface address/;
const NOT_ANSWERING = /silent for/;

export type Failure = { newer: boolean; title: string; line: string };

export function failureOf(reason: string): Failure {
  if (NEWER_DATA.test(reason)) return { newer: true, title: 'Handline needs an update', line: 'Data from a newer version' };
  if (NO_VPN.test(reason)) return { newer: false, title: 'Handline could not start', line: 'Tailscale is off' };
  const line = NOT_ANSWERING.test(reason) ? 'Running, not responding' : 'Quit while starting';
  return { newer: false, title: 'Handline could not start', line };
}

/** What Update does with the shell's update as it stands: install the one offered, wait for one installing, retry a failed one, or look. */
export function updateStep(u: Pick<ShellUpdate, 'phase'> | null): 'install' | 'wait' | 'retry' | 'look' {
  if (u?.phase === 'ready' || u?.phase === 'later') return 'install';
  if (u?.phase === 'preparing') return 'wait';
  if (u?.phase === 'failed') return 'retry';
  return 'look';
}
