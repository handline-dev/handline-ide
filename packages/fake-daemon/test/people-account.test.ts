import { test } from 'node:test';
import assert from 'node:assert/strict';
import { FakePeople } from '#src/people.ts';
import { OWNER } from '#src/names.ts';

test('people.list carries a person their own account and an owner every one; the owner has none while the main is signed out', () => {
  let signedIn = true;
  const people = new FakePeople(
    () => signedIn,
    () => new Date(),
  );
  const mina = people.add({ display_name: 'Mina Lee', role: 'member' });
  const accounts = (caller: string, role: string) =>
    Object.fromEntries(people.listFor(caller, role).people.flatMap((p) => (p.account ? [[p.key, p.account.email]] : [])));
  assert.deepEqual(accounts(OWNER, 'owner'), { [OWNER]: 'owner@example.com', [mina]: 'minalee@example.com' });
  assert.deepEqual(accounts(mina, 'member'), { [mina]: 'minalee@example.com' });
  signedIn = false;
  assert.deepEqual(accounts(OWNER, 'owner'), { [mina]: 'minalee@example.com' });
  people.call('person.leave', {}, mina);
  assert.deepEqual(accounts(OWNER, 'owner'), {});
});
