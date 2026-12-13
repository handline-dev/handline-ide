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
  'terminal.open',
  'prompt.list',
]);

/** Throws the refusal the daemon gives a member for a method that a member may call only on a machine or an agent of their own; a chat message with a task is a brief, open to anyone's agent. */
export function refuseMember(role: string, method: string, p: Record<string, unknown>): void {
  if (role !== 'member') return;
  if (HIRES.has(method)) throw refused({ gate: 'role', reason: 'a member hires agents only on a machine of their own' });
  const words = method === 'chat.send' && (p.task === undefined || p.task === null);
  if (IN_SESSION.has(method) || words)
    throw refused({
      gate: 'owner',
      reason: "an agent's session (its chat, transcript and terminal) is its owner's only; reach it by a task or a comment",
    });
}
