// Settings > People: every person with their role and device count, the invites still open, and the owner's writes on them.
import type { Person } from '@handline/client';
import { daysText } from '@handline/app-core/shared';
import { useMembers, useWrite } from '@handline/app-data';
import { useHello, useMe } from '@handline/app-react';
import { uuid } from '#src/ui/uuid.ts';

export type PersonRow = Person & { devices: number | null; you: boolean };

/** An open invite as its row shows it: its link to copy while it works, and until when; once the daemon says it expired, Expired, and once it says no link was made, Not made. */
export function inviteState(p: Person, now: number): { link: string | null; left: string } {
  if (p.join_state === 'expired') return { link: null, left: 'Expired' };
  if (p.join_state === 'failed') return { link: null, left: 'Not made' };
  return { link: p.invite_link || null, left: `Expires in ${daysText(new Date(p.invited_until ?? 0).getTime() - now)}` };
}

/** Two letters for a person's face: the first letters of their first two words. */
export const initials = (name: string) =>
  name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0].toUpperCase())
    .join('');

export function usePeople() {
  const { q, joined, invites } = useMembers();
  const me = useMe();
  const rows: PersonRow[] = joined.map((p) => ({ ...p, you: p.key === me }));
  return { q, rows, invites, mine: rows.find((r) => r.you) ?? null, owner: useHello()?.role === 'owner' };
}

export function usePeopleWrites() {
  const invite = useWrite('person.invite');
  const newLink = useWrite('person.new_link', undefined, { inline: true }); // the row's button says a failure itself
  const rename = useWrite('person.rename');
  const setRole = useWrite('person.set_role');
  const remove = useWrite('person.remove');
  return {
    invite: (role: Person['role']) => invite.mutateAsync({ role, request_id: uuid() }),
    newLink: (person: string) => newLink.mutateAsync({ person, request_id: uuid() }),
    rename: (name: string) => rename.mutateAsync({ name, request_id: uuid() }),
    setRole: (person: string, role: Person['role']) => setRole.mutateAsync({ person, role, request_id: uuid() }),
    remove: (person: string) => remove.mutateAsync({ person, request_id: uuid() }),
  };
}
