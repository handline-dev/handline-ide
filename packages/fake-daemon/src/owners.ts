// Who may act on an agent: every fake agent is the founder's, so a member hires on no machine here. A member works with an agent through
// a seat of their own, which the daemon shows them under the agent's name; the fake does not tell that seat apart from the agent.

import { refused } from '#src/errors.ts';
import type { Session } from '#src/session.ts';

const HIRES = new Set(['agent.create', 'workspace.create']);

/** Throws the refusal the daemon gives a member for a method that a member may call only on a machine of their own. */
export function refuseMember(role: string, method: string): void {
  if (role === 'member' && HIRES.has(method))
    throw refused({ gate: 'role', reason: 'a member hires agents only on a machine of their own' });
}

/** Throws for a member typing into or resizing terminal s, a shell: only the owner types into one. */
export function refuseTyping(role: string, s: Session): void {
  if (role === 'member' && s.handle)
    throw refused({ gate: 'role', reason: `terminal ${s.handle} is a shell, which only the owner types into` });
}
