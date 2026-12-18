// Settings > People: every person with their role and device count, the invites still open, and the owner's writes on them.
import type { Person } from '@handline/client';
import { useRead, useWrite } from '@handline/app-data';
import { useHello, useMe } from '@handline/app-react';
import { uuid } from '#src/ui/uuid.ts';

export type PersonRow = Person & { devices: number; you: boolean };

/** An open invite as its row shows it: its link to copy while it works, and until when; past that, Expired. */
export function inviteState(p: Person, now: number): { link: string | null; left: string } {
  const ms = new Date(p.invited_until ?? 0).getTime() - now;
  if (ms <= 0) return { link: null, left: 'Expired' };
  const n = Math.ceil(ms / 86_400_000);
  return { link: p.invite_link || null, left: `Expires in ${n} ${n === 1 ? 'day' : 'days'}` };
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
  const q = useRead('people.list', {});
  const devices = useRead('devices.list', {}).data?.devices ?? [];
  const me = useMe();
  const all = (q.data?.people ?? []).filter((p) => !p.removed);
  const rows: PersonRow[] = all
    .filter((p) => p.invited_until === null)
    .map((p) => ({ ...p, you: p.key === me, devices: devices.filter((d) => d.person === p.key).length }));
  const invites = all.filter((p) => p.invited_until !== null);
  return { q, rows, invites, mine: rows.find((r) => r.you) ?? null, owner: useHello()?.role === 'owner' };
}

export function usePeopleWrites() {
  const invite = useWrite('person.invite');
  const rename = useWrite('person.rename');
  const setRole = useWrite('person.set_role');
  const remove = useWrite('person.remove');
  return {
    invite: (role: Person['role']) => invite.mutateAsync({ role, request_id: uuid() }),
    rename: (name: string) => rename.mutateAsync({ name, request_id: uuid() }),
    setRole: (person: string, role: Person['role']) => setRole.mutateAsync({ person, role, request_id: uuid() }),
    remove: (person: string) => remove.mutateAsync({ person, request_id: uuid() }),
  };
}
