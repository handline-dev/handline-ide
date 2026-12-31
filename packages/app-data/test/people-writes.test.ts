import { QueryClient } from '@tanstack/react-query';
import { expect, test } from 'vitest';
import { peopleWrites } from '#src/people-writes.ts';
import { qk } from '#src/reads.ts';
import { writes } from '#src/writes.ts';

const D = 'd1';
const seen = () => {
  const qc = new QueryClient();
  qc.setQueryData(qk.resource(D, 'people.list'), {
    people: [
      { key: 'p1', role: 'owner', removed: false },
      { key: 'p2', role: 'member', removed: false },
    ],
  });
  const people = () =>
    (qc.getQueryData(qk.resource(D, 'people.list')) as { people: { key: string; role: string; removed: boolean }[] }).people;
  return { qc, people };
};

test('an accepted remove takes the person out of the list before the re-read', () => {
  const { qc, people } = seen();
  peopleWrites['person.remove'].reconcile?.({ qc, d: D } as never, { person: 'p2' } as never, {} as never);
  expect(people().find((p) => p.key === 'p2')?.removed).toBe(true);
  expect(people().find((p) => p.key === 'p1')?.removed).toBe(false);
});

test('an accepted role change shows at once', () => {
  const { qc, people } = seen();
  peopleWrites['person.set_role'].reconcile?.({ qc, d: D } as never, { person: 'p2', role: 'owner' } as never, {} as never);
  expect(people().find((p) => p.key === 'p2')?.role).toBe('owner');
});

test('invite, remove and role change wait for the people list to be read again', () => {
  for (const m of ['person.invite', 'person.remove', 'person.set_role'])
    expect(writes[m].confirm?.(D, {} as never)).toEqual([qk.resource(D, 'people.list')]);
});
