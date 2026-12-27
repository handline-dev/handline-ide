import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';

test('chats.list pages by a cursor kept to the nanosecond', async () => {
  const { client } = setup();
  await client.start();
  const all = (await client.call('chats.list', { folder: '/fake/site' })).chats;
  assert.equal(all[0]?.last, '2026-12-24T09:00:00Z');
  // A cursor a nanosecond after the newest chat still lists it; the chat's own time excludes it.
  const later = await client.call('chats.list', { folder: '/fake/site', before: '2026-12-24T09:00:00.000000001Z' });
  assert.equal(later.chats[0]?.id, all[0]?.id);
  const same = await client.call('chats.list', { folder: '/fake/site', before: '2026-12-24T09:00:00Z' });
  assert.ok(!same.chats.some((c) => c.id === all[0]?.id));
  client.close();
});

test('chats.list with before_id lists the chats that share the boundary time after it', async () => {
  const { client } = setup();
  await client.start();
  const all = (await client.call('chats.list', { folder: '/fake/site' })).chats;
  const [first] = all;
  assert.ok(first);
  const same = await client.call('chats.list', { folder: '/fake/site', before: first.last, before_id: 'zzz' });
  assert.ok(
    same.chats.some((c) => c.id === first.id),
    'an equal time with a smaller id is still listed',
  );
  const after = await client.call('chats.list', { folder: '/fake/site', before: first.last, before_id: first.id });
  assert.ok(!after.chats.some((c) => c.id === first.id));
  client.close();
});
