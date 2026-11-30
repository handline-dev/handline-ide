import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';

test('chat.seen_all marks every agent that wrote to the person seen up to the newest message, and a later one stays unseen', async () => {
  const { daemon, client } = setup();
  const a = daemon.chat.ask('handline.lander', 'one', 'human');
  const newest = daemon.chat.ask('handline.architect', 'two', 'human');
  await client.start();
  const r = await client.call('chat.seen_all', { request_id: 'sa-1' });
  assert.equal(r.accepted, true);
  assert.ok(newest > a);
  assert.equal(daemon.chat.seenUpTo.get('handline.lander'), newest);
  assert.equal(daemon.chat.seenUpTo.get('handline.architect'), newest);
  const later = daemon.chat.ask('handline.lander', 'three', 'human');
  assert.ok((daemon.chat.seenUpTo.get('handline.lander') ?? 0) < later);
  client.close();
});
