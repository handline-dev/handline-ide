// Settings > People: every person with their role and device count, the invites still open, and the owner's writes on them.
import type { Person } from '@handline/client';
import { useRead, useWrite } from '@handline/app-data';
import { useHello, useMe } from '@handline/app-react';
import { createStore } from '#src/persist/store.ts';
import { uuid } from '#src/ui/uuid.ts';

export type PersonRow = Person & { devices: number; you: boolean };

// The daemon gives an invite's link only in its reply, so the links made here stay for Copy while the app runs.
const links = createStore<Record<string, string>>({});
export const keepLink = (person: string, link: string) => links.set({ ...links.get(), [person]: link });
export const useLinkOf = (person: string): string | null => links.useValue()[person] ?? null;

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
    invite: (role: Person['role']) =>
      invite.mutateAsync({ role, request_id: uuid() }).then((r) => {
        keepLink(r.person, r.link);
        return r;
      }),
    rename: (name: string) => rename.mutateAsync({ name, request_id: uuid() }),
    setRole: (person: string, role: Person['role']) => setRole.mutateAsync({ person, role, request_id: uuid() }),
    remove: (person: string) => remove.mutateAsync({ person, request_id: uuid() }),
  };
}
