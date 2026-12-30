import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test('the copy of a Mac with a build too old says it needs an update, and no other copy does', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'all,sharing,copy-update');
  await client.start();
  const { chats } = await client.call('data.status', {});
  assert.equal(chats.length > 2, true);
  assert.deepEqual(
    chats.filter((c) => c.update_needed).map((c) => c.node),
    ['n-d-old'],
  );
  client.close();
});
