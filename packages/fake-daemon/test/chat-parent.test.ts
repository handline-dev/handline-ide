import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { ChatMessage } from '@handline/contract';
import { setup } from '#src/helpers.ts';

test("chat.page and the live event carry the first words of a message's parent", async () => {
  const { daemon, client } = setup();
  await client.start();
  const agent = [...daemon.sessions.keys()][0];
  const parent = daemon.chat.seed(agent, { body: '가😀'.repeat(200), from: 'human', to: agent });
  const empty = daemon.chat.seed(agent, { body: '', from: 'human', to: agent });
  const answer = daemon.chat.seed(agent, { body: 'answer', from: agent, to: 'human', parent });
  const bare = daemon.chat.seed(agent, { body: 'bare', from: agent, to: 'human', parent: empty });
  const { messages } = await client.call('chat.page', { agent });
  const of = (id: number) => messages.find((m) => m.id === id)!;
  assert.equal(of(answer).parent_text, '가😀'.repeat(150));
  assert.equal('parent_text' in of(bare), false);
  assert.equal('parent_text' in of(parent), false);

  const seen: ChatMessage[] = [];
  client.onEvent((e) => e.type === 'chat.line' && seen.push((e.data as { message: ChatMessage }).message));
  await client.subscribe(['chat']);
  daemon.chat.change(daemon.chat.find(answer), { state: 'landed' });
  await client.call('chat.page', { agent }); // the event goes out before this reply
  assert.equal(seen.at(-1)?.parent_text, '가😀'.repeat(150));
});

test("another person's words to an agent are not given as a parent's outside their chat", async () => {
  const { daemon, client } = setup();
  await client.start();
  const agent = [...daemon.sessions.keys()][0];
  const { chat } = daemon;
  const theirs = chat.seed(agent, { body: 'private', from: 'p2', to: agent });
  const given = chat.seed(agent, { body: 'a task', from: 'p2', to: agent, kind: 'task', tasks: [{ id: 7, title: 't' }] });
  const ids = [
    chat.seed(agent, { body: 'to the owner', from: agent, to: 'human', parent: theirs }),
    chat.seed(agent, { body: 'to an agent', from: agent, to: 'other', parent: theirs }),
    chat.seed(agent, { body: 'in their chat', from: agent, to: 'p2', parent: theirs }),
    chat.seed(agent, { body: 'of a task', from: agent, to: 'human', parent: given }),
  ];
  const { messages } = await client.call('chat.page', { agent });
  assert.deepEqual(
    ids.map((id) => messages.find((m) => m.id === id)?.parent_text),
    [undefined, undefined, 'private', 'a task'],
  );
});
