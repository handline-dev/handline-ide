import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';

const TERM = 'handline.term-build'; // a fixture agent, local-ref-ok

test('agent.get says session_unprompted while a fresh session has taken no prompt; a message or a resume leaves it out', async () => {
  const { client } = setup();
  await client.start();
  const unprompted = async () => (await client.call('agent.get', { agent: TERM })).session_unprompted;
  assert.equal(await unprompted(), undefined, 'a seeded session has a conversation');
  await client.call('session.restart', { agent: TERM, fresh: true, request_id: 'r-1' });
  assert.equal(await unprompted(), true);
  await client.call('chat.send', { agent: TERM, body: 'hello', request_id: 'r-2' });
  assert.equal(await unprompted(), undefined);
  await client.call('session.restart', { agent: TERM, fresh: true, request_id: 'r-3' });
  await client.call('session.input', { agent: TERM, text: '', enter: true, request_id: 'r-5' });
  assert.equal(await unprompted(), true, 'an empty Enter is no prompt');
  await client.call('session.input', { agent: TERM, text: 'go on', enter: true, request_id: 'r-6' });
  assert.equal(await unprompted(), undefined, 'a typed prompt');
  await client.call('session.restart', { agent: TERM, fresh: true, request_id: 'r-7' });
  await client.call('session.restart', { agent: TERM, request_id: 'r-4' });
  assert.equal(await unprompted(), undefined, 'a resumed session');
  client.close();
});
