// What the alert says when the desktop app's daemon did not start; the daemon's own words stay in its log.
import type { ShellUpdate } from '@handline/app-core/shared';

const NO_VPN = /plain HTTP, which only a VPN interface address/;
const NOT_ANSWERING = /silent for/;

export type Failure = { newer: boolean; title: string; line: string };

export function failureOf(reason: string): Failure {
  if (reason === 'data-too-new' /* the app's reason for a daemon that exited on newer data (apps/electron/src/owner.ts) */)
    return { newer: true, title: 'Handline needs an update', line: 'Your data was saved by a newer Handline. Update to open it.' }; // copy-ok: the agreed design's sentence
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
