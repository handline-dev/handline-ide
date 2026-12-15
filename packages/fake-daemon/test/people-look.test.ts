import { test } from 'node:test';
import assert from 'node:assert/strict';
import { FakePeople } from '#src/people.ts';
import { OWNER } from '#src/names.ts';
import { setup } from '#src/helpers.ts';

test('person.set_look keeps a look there is, clears on empty, and refuses an unknown part, kind or a missing look as the daemon does', () => {
  const people = new FakePeople(
    () => true,
    () => new Date(),
  );
  const look = () => people.list().people.find((p) => p.key === OWNER)?.look;
  people.call('person.set_look', { look: 'hood/teal/navy' }, OWNER);
  assert.deepEqual(look(), { head: 'hood', top: 'teal', bottom: 'navy' });
  for (const p of [{ look: 'hood/neon/navy' }, { look: 'a/b/c/d' }, { look: 'hood/teal/navy/sweater' }, {}, { look: 3 }]) {
    assert.throws(() => people.call('person.set_look', p, OWNER), { code: 'bad_request', rpc: -32602 }, JSON.stringify(p));
  }
  assert.deepEqual(look(), { head: 'hood', top: 'teal', bottom: 'navy' });
  people.call('person.set_look', { look: '' }, OWNER);
  assert.equal(look(), undefined);
});

test('person.set_look is served over the wire: the caller sets their own look and people.list carries it', async () => {
  const { client } = setup();
  await client.start();
  await client.call('person.set_look', { look: 'hood/teal/navy', request_id: 'k1' });
  const { people } = (await client.call('people.list', {})) as { people: { look?: unknown }[] };
  assert.ok(people.some((p) => JSON.stringify(p.look) === JSON.stringify({ head: 'hood', top: 'teal', bottom: 'navy' })));
  client.close();
});
