// Who may act on an agent: every fake agent is the founder's, so a member hires on no machine here and works in no agent's session.

import { refused } from '#src/errors.ts';

const HIRES = new Set(['agent.create', 'workspace.create']);
const IN_SESSION = new Set([
  'session.input',
  'session.keys',
  'session.interrupt',
  'prompt.answer',
  'input.take',
  'input.release',
  'terminal.input',
  'terminal.resize',
]);

/** Throws the refusal the daemon gives a member for a method that a member may call only on a machine or an agent of their own. */
export function refuseMember(role: string, method: string): void {
  if (role !== 'member') return;
  if (HIRES.has(method)) throw refused({ gate: 'role', reason: 'a member hires agents only on a machine of their own' });
  if (IN_SESSION.has(method))
    throw refused({
      gate: 'owner',
      reason: "an agent's session (its chat, transcript and terminal) is its owner's only; reach it by a task or a comment",
    });
}
