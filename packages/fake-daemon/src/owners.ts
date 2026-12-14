// Who may act on an agent: every fake agent is the founder's, so a member hires on no machine here and works in no agent's session.

import { refused } from '#src/errors.ts';
import type { Session } from '#src/session.ts';

const HIRES = new Set(['agent.create', 'workspace.create']);
/** A member logs in only an account of their own on a machine of their own, and no fake machine is a member's. */
const LOGINS = new Set(['account.login']);
/** The methods the daemon refuses before their handler runs to a person whose session the named agent's is not. */
const IN_SESSION = new Set([
  'session.input',
  'session.keys',
  'session.interrupt',
  'prompt.answer',
  'prompt.list',
  'input.take',
  'input.release',
  'terminal.open',
  'session.start',
  'session.wake',
  'session.restart',
  'session.compact',
  'session.park',
  'session.stop',
  'agent.open_terminal',
  'agent.jobs',
  'agent.job.stop',
  'agent.jobs.stop',
  'screen.attach',
  'screen.take',
  'screen.input',
  'screen.give_back',
  'screen.close',
]);

const notOwner = () =>
  refused({
    gate: 'owner',
    reason: "an agent's session (its chat, transcript and terminal) is its owner's only; reach it by a task or a comment",
  });

/** Throws the refusal the daemon gives a member for a method that a member may call only on a machine or an agent of their own; a chat
 * message with a task is a brief, open to anyone's agent. */
export function refuseMember(role: string, method: string, p: Record<string, unknown>): void {
  if (role !== 'member') return;
  if (HIRES.has(method)) throw refused({ gate: 'role', reason: 'a member hires agents only on a machine of their own' });
  if (LOGINS.has(method)) throw refused({ gate: 'role', reason: 'you can log in an account only on a machine of your own' });
  const words = method === 'chat.send' && (p.task === undefined || p.task === null);
  if ((IN_SESSION.has(method) && typeof p.agent === 'string' && p.agent !== '') || words) throw notOwner();
}

/** Throws for a member reading an agent's session (its transcript, a step, its terminal), once the call's params and agent are checked; a
 * shell (s with a handle) is anyone's to watch. */
export function refuseWatch(role: string, s?: Session): void {
  if (role === 'member' && !s?.handle) throw notOwner();
}

/** Whether an event is kept from connection c: a member sees no agent's transcript items. */
export function hidden(c: { role: string }, e: { topic: string; type: string }): boolean {
  return c.role === 'member' && e.topic === 'chat' && e.type === 'chat.transcript';
}

/** Throws for a member typing into or resizing terminal s: an agent's is its owner's, and a shell only the owner types into. */
export function refuseTyping(role: string, s: Session): void {
  if (role !== 'member') return;
  if (s.handle) throw refused({ gate: 'role', reason: `terminal ${s.handle} is a shell, which only the owner types into` });
  throw notOwner();
}
