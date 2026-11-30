import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';

test("an agent's chat lists by sender kind, not by whether the sender has a session", async () => {
  const { daemon, client } = setup();
  await client.start();
  const agent = 'handline.architect';
  const other = 'handline.gone'; // an agent with no session: retired, or never started in the fake
  const seeded = ['agent task', 'agent say', 'person say', 'person task', 'board'];
  const task = { kind: 'task' as const, tasks: [{ id: 7, title: 't' }] };
  daemon.chat.seed(agent, { body: 'agent task', from: other, to: agent, ...task });
  daemon.chat.seed(agent, { body: 'agent say', from: other, to: agent });
  daemon.chat.seed(agent, { body: 'person say', from: 'human', to: agent });
  daemon.chat.seed(agent, { body: 'person task', from: 'human', to: agent, ...task });
  daemon.chat.seed(agent, { body: 'board', from: 'sys', to: agent });
  const got = (await client.call('chat.messages', { agent })).messages
    .map((m) => m.body)
    .filter((b) => seeded.includes(b))
    .sort();
  assert.deepEqual(got, ['agent task', 'person say']);
});
