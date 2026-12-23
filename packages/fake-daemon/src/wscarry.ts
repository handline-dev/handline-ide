// workspace.create's carry, as the daemon checks it before any operation starts.
import { invalidParams } from '#src/errors.ts';
import { CHATS } from '#src/recentfolders.ts';
import { SELF_NODE } from '#src/usage.ts';

/** Whether the carry names chats: an object of chats (session ids repos.chats lists, from 1 to 12) and team, for a workspace on this machine. */
export function carryOf(carry: unknown, machine: string | null | undefined): boolean {
  if (carry === undefined || carry === null) return false;
  const c = carry as { chats?: unknown; team?: unknown };
  if (typeof carry !== 'object' || !Array.isArray(c.chats) || typeof c.team !== 'boolean')
    throw invalidParams('carry is an object with chats (session ids) and team (true or false)', 'carry');
  if (machine && machine !== SELF_NODE)
    throw invalidParams('chats are carried only into a workspace that runs where they are kept', 'carry');
  const known = new Set(Object.values(CHATS).flatMap((chats) => chats.map((chat) => chat.id)));
  const missing = c.chats.find((id) => typeof id !== 'string' || !known.has(id));
  if (missing !== undefined) throw invalidParams(`${JSON.stringify(missing)} is no chat in your own Claude Code`, 'carry');
  if (c.chats.length < 1 || c.chats.length > 12) throw invalidParams('carry names from 1 to 12 chats', 'carry');
  return true;
}
