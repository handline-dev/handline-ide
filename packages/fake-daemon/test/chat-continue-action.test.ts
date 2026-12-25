import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';

test('chats.continue is kept on the agent as a done takeover, which agents.list carries', async (t) => {
  const { client } = setup();
  t.after(() => client.close());
  await client.start();
  const before = (await client.call('agents.list', {})).agents[0];
  assert.equal(before.last_action, undefined);
  await client.call('chats.continue', { agent: before.key, chat: 'abcd1234', request_id: 'k1' });
  const after = (await client.call('agents.list', {})).agents.find((a) => a.key === before.key);
  assert.deepEqual(
    [after?.last_action?.kind, after?.last_action?.state, after?.last_action?.said],
    ['continue_chat', 'done', 'Taking it over'],
  );
});
