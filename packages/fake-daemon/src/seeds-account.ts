// The states of the main computer's Handline sign-in and of the owner's GitHub connections that no call reaches on the fake. Signed out is
// how it starts, and the `github` seed is connected.
import type { FakeDaemon } from '#src/daemon.ts';
import { githubOf } from '#src/modules.ts';
import { OWNER } from '#src/names.ts';
import { SELF_NODE } from '#src/usage.ts';

const LONG_MS = 24 * 60 * 60_000;
const since = () => new Date(Date.now() - 10 * 60_000).toISOString();

function connected(d: FakeDaemon, machine: string, more: { refused?: string; disconnecting?: boolean } = {}): void {
  const g = githubOf(d);
  g.connections = [...g.connections, { person: OWNER, login: 'octo-fake', name: 'Octo Fake', machine, ...more }];
}

/** A login of the owner's that waits over the connection already there. */
function connecting(d: FakeDaemon, more: { refused?: string } = {}): void {
  connected(d, SELF_NODE, more);
  const g = githubOf(d);
  const { loginMs } = g;
  g.loginMs = LONG_MS;
  g.call('github.connect', {}, { caller: OWNER, ok: (said, extra) => ({ accepted: true, said, ...extra }) });
  g.loginMs = loginMs;
}

export const ACCOUNT_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  'signin-signed-in': (d) => void (d.pairing.signin.signedIn = true),
  'signin-waiting': (d) => d.pairing.signin.waitForPerson(),
  'signin-ended': (d) => d.pairing.signin.refuse('ended'),
  'signin-suspended': (d) => d.pairing.signin.refuse('suspended'),
  'signin-waiting-ended': (d) => {
    d.pairing.signin.refuse('ended');
    d.pairing.signin.waitForPerson();
  },
  'signin-signing-out': (d) => d.pairing.signin.signOutStuck(),
  'github-refused': (d) => connected(d, SELF_NODE, { refused: since() }),
  'github-connecting': (d) => connecting(d),
  'github-connecting-refused': (d) => connecting(d, { refused: since() }),
  /** Disconnected while its machine is off: the row waits for it. */
  'github-disconnecting': (d) => {
    d.admin.lend({ id: 'd-away', name: 'away-mini', kind: 'mac', connected: false, lent: { online: false, last_seen: since() } });
    connected(d, 'n-d-away', { disconnecting: true });
  },
};
