// Where a member may log in, for account.login and github.connect (go: mayLogInOn).
import { refused } from '#src/errors.ts';
import { SELF_NODE } from '#src/usage.ts';

type Host = { admin: { shares: { allows(node: string, person: string): boolean } } };

/** Refuses a member a login on a machine that is neither this one nor one its Share allows them: theirs, or one shared and approved. */
export function mayLogInOn(d: Host, { role, caller }: { role: string; caller: { key: string } }, machine: unknown): void {
  if (role !== 'member' || typeof machine !== 'string' || machine === SELF_NODE) return;
  if (d.admin.shares.allows(machine, caller.key)) return;
  throw refused({ gate: 'role', reason: 'You can log in only on a Mac of your own or one that is shared with you.' });
}
