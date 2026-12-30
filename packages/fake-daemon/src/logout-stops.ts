import type { Actor } from '@handline/contract';
import type { FakeAccounts } from '#src/accounts.ts';
import type { Script } from '#src/script.ts';
import type { Session } from '#src/session.ts';

/** account.logout with stop_agents: the open sessions on the account end first, so the logout then finds no agent on it. A logout
 * that would be refused for an account not logged in ends none. */
export function endSessionsOn(
  d: { accounts: FakeAccounts; sessions: Map<string, Session>; script: Script },
  actor: Actor,
  account: unknown,
): void {
  if (d.accounts.list().accounts.find((a) => a.name === account)?.login_state !== 'ok') return;
  for (const s of d.sessions.values()) if (s.fx.account === account && s.open) d.script.stopSession(s, 'close', actor);
}
