import type { Account, Actor } from '@handline/contract';
import { agentNode, type Places } from '#src/agentnode.ts';
import { Failure, invalidParams } from '#src/errors.ts';
import type { Script } from '#src/script.ts';
import type { Session } from '#src/session.ts';
import { SELF_NODE } from '#src/usage.ts';

/** The open sessions on an account on one machine, and how a logout ends each. */
export type SessionsOn = (account: string, node: string) => { name: string; end: () => void }[];

/** The sessions account.logout finds, each ended as actor's close. */
export function sessionsOn(d: Places & { sessions: Map<string, Session>; script: Script }, actor: Actor): SessionsOn {
  return (account, node) =>
    [...d.sessions.values()]
      .filter((s) => s.open && s.fx.account === account && agentNode(s, d) === node)
      .map((s) => ({ name: s.fx.name, end: () => d.script.stopSession(s, 'close', actor) }));
}

/** One machine's logout of an account: the account and its other machines stay. Refused while a session of the account is open on
 * that machine, unless stop_agents says to end those first; a logout refused for any other reason ends none. */
export function logoutFrom(r: Account, p: Record<string, unknown>, found?: SessionsOn): void {
  if (p.machine != null && (typeof p.machine !== 'string' || !p.machine)) throw invalidParams('machine is a node id', 'machine');
  const machine = typeof p.machine === 'string' && p.machine !== SELF_NODE ? p.machine : undefined;
  const on = found?.(r.name, machine ?? SELF_NODE) ?? [];
  if (on.length && p.stop_agents !== true)
    throw new Failure('refused', `${r.name} has a session open there for ${on.map((s) => s.name).join(', ')}`, {
      reason: 'agents_on_account',
      gate: 'state',
    });
  if (machine === undefined ? r.login_state !== 'ok' : !r.machines.includes(machine))
    throw new Failure('refused', `${r.name} is not logged in there`, { reason: 'not_logged_in', gate: 'state' });
  for (const s of on) s.end();
  if (machine === undefined) r.login_state = 'needs_login';
  else r.machines = r.machines.filter((m) => m !== machine);
}
