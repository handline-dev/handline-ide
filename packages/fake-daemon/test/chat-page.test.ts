import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

const at = (s: number) => new Date(Date.UTC(2026, 9, 1, 0, 0, s)).toISOString();

/** A chat of four parts: before any request, a person's word, a task given and closed since, a person's word taken back, a ! line. */
async function seeded() {
  const { daemon, client } = setup();
  await client.start();
  const { chat } = daemon;
  const agent = [...daemon.sessions.keys()][0];
  const say = (body: string, s: number, more = {}) => chat.seed(agent, { body, from: 'human', to: agent, at: at(s), ...more });
  const step = (text: string, s: number) => chat.seedItem(agent, { kind: 'reply', text, at: at(s) });
  step('early', 1);
  const first = say('first', 10);
  step('same second', 10);
  chat.seed(agent, { body: 'answer', from: agent, to: 'human', at: at(11), parent: first });
  const given = say('T1 handed', 20, { from: 'other', kind: 'task', tasks: [{ id: 1, title: 't' }], landing: 'withdrawn' }); // local-ref-ok: a test task
  step('on the task', 21);
  say('never sent', 30, { landing: 'withdrawn', typed_at: null, landed_at: null });
  step('still on it', 31);
  const bang = say('!ls', 40);
  const last = say('last', 50);
  chat.seedItem(agent, { kind: 'bash', command: 'ls', done: true, request: bang, at: at(55) });
  return { client, agent, first, given, bang, last };
}

test('chat.page answers whole parts, and its pages joined are the chat', async () => {
  const { client, agent, first, given, bang, last } = await seeded();
  const whole = await client.call('chat.page', { agent, limit: 200 });
  const part = [...whole.messages.map((m) => [m.body, m.part]), ...whole.items.map((i) => [i.text ?? i.command, i.part])];
  assert.deepEqual(part, [
    ['first', first],
    ['answer', first],
    ['!ls', bang],
    ['last', last],
    ['early', 0],
    ['same second', first],
    ['on the task', given],
    ['still on it', given],
    ['ls', bang],
  ]);
  assert.equal(whole.messages[1].parent_text, 'first');
  assert.deepEqual([whole.more, whole.from, whole.before, whole.wrote_at], [false, null, null, at(50)]);
  for (const limit of [1, 2, 3]) {
    const pages = [await client.call('chat.page', { agent, limit })];
    while (pages[0].before) pages.unshift(await client.call('chat.page', { agent, limit, before: pages[0].before }));
    assert.equal(pages.length, Math.ceil(5 / limit));
    assert.deepEqual(
      pages.flatMap((p) => p.messages),
      whole.messages,
    );
    assert.deepEqual(
      pages.flatMap((p) => p.items),
      whole.items,
    );
  }
  await assert.rejects(client.call('chat.page', { agent, before: 'x' }), (e: RpcError) => /before/.test(e.message));
});

test('chat.locate answers the part of the message whole', async () => {
  const { client, first } = await seeded();
  const got = await client.call('chat.locate', { request: first, limit: 1 });
  assert.deepEqual(
    [got.messages.map((m) => m.body), got.transcript.map((i) => i.text), got.more_older, got.more_newer],
    [['answer', 'first'], ['same second'], true, true],
  );
});
