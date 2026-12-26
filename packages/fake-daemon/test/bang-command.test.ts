import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

test("a person's ! message runs in a window of its own: rows stream into it, then the run ends with them as its output", async () => {
  const { daemon, client } = setup();
  await client.start();
  const agent = [...daemon.sessions.keys()][0];
  const sent = await client.call('chat.send', { agent, body: '!make test', request_id: 'b1' });
  const run = async () => (await client.call('chat.page', { agent })).messages.find((m) => m.id === sent.request)?.runs?.[0];
  assert.equal((await run())?.state, 'running');
  assert.equal((await run())?.terminal, sent.terminal);
  daemon.settle();
  const ended = await run();
  assert.equal(ended?.state, 'done');
  assert.match(ended?.output ?? '', /^\$ make test\n[\s\S]*ok$/);
  assert.equal(daemon.sessions.get(agent)!.received.length, 0, 'never typed at the agent');
});

test('a ! message with a task is that task, and one that names an image is refused, as the daemon answers', async () => {
  const { daemon, client } = setup();
  await client.start();
  const agent = [...daemon.sessions.keys()][0];
  const sent = await client.call('chat.send', { agent, body: '!ls', task: { title: 'List' }, request_id: 't1' });
  assert.equal(sent.terminal, undefined);
  assert.equal(daemon.script.shells.size, 0, 'no window opened');
  await assert.rejects(
    client.call('chat.send', { agent, body: '!ls ![a](attachment:1)', request_id: 't2' }),
    (e: RpcError) => e.data?.field === 'attachments',
  );
});

test('a ! command that is `false` or `exit N` ends failed with that exit code and its output', async () => {
  const { daemon, client } = setup();
  await client.start();
  const agent = [...daemon.sessions.keys()][0];
  const sent = await client.call('chat.send', { agent, body: '!exit 2', request_id: 'f1' });
  daemon.settle();
  const ended = (await client.call('chat.page', { agent })).messages.find((m) => m.id === sent.request)?.runs?.[0];
  assert.equal(ended?.state, 'failed');
  assert.equal(ended?.exit, 2);
  assert.match(ended?.output ?? '', /error: exit 2 failed/);
});
