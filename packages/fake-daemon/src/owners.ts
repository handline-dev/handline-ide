// Who may act on an agent: every fake agent is the founder's, so a member hires on no machine here. A member works with an agent through
// a seat of their own, which the daemon shows them under the agent's name; the fake does not tell that seat apart from the agent.

import type { Prompt, Role } from '@handline/contract';
import { Failure, refused } from '#src/errors.ts';
import type { Session } from '#src/session.ts';

const HIRES = new Set(['agent.create', 'workspace.create']);

/** Throws the refusal the daemon gives a member for a method that a member may call only on a machine of their own. */
export function refuseMember(role: string, method: string): void {
  if (role === 'member' && HIRES.has(method))
    throw refused({ gate: 'role', reason: 'a member hires agents only on a machine of their own' });
  // A member dismisses only their own GitHub warning, and the fake raises none.
  if (role === 'member' && method === 'warning.dismiss') throw new Failure('not_found', 'no such warning', { what: 'warning' });
}

/** Throws for a member typing into or resizing terminal s, a shell: only the owner types into one. */
export function refuseTyping(role: string, s: Session): void {
  if (role === 'member' && s.handle)
    throw refused({ gate: 'role', reason: `terminal ${s.handle} is a shell, which only the owner types into` });
}

/** Throws for anyone but the owner answering a prompt with always: what is kept outlives the question, so only the owner keeps it. */
export function refuseAlways(role: Role, choice: unknown): void {
  if (role !== 'owner' && choice === 'always')
    throw refused({ gate: 'role', reason: 'only the owner can allow always: it keeps a rule or an app for later sessions' });
}

/** A message as the wire carries it to a connection of this role: every prompt in it has only the choices the role can take. */
export function wireFor(role: Role, message: object): string {
  if (role === 'owner') return JSON.stringify(message);
  return JSON.stringify(message, (_key, value: unknown) => (offersAlways(value) ? withoutAlways(value) : value));
}

function offersAlways(value: unknown): value is Pick<Prompt, 'options'> {
  const options = (value as { options?: unknown } | null)?.options;
  return Array.isArray(options) && options.some((o: { key?: unknown } | null) => o?.key === 'always');
}

/** The prompt without always, and without the "once" that only means something beside it. */
function withoutAlways<P extends Pick<Prompt, 'options'>>(prompt: P): P {
  const kept = prompt.options.filter((o) => o.key !== 'always');
  return { ...prompt, options: kept.map((o) => (o.answer === 'yes' ? { ...o, label: 'Allow' } : o)) };
}
