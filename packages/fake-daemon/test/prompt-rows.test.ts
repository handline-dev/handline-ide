import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Event, RpcError } from '@handline/client';
import { setup, typeAt, until } from '#src/helpers.ts';
import { SEEDS } from '#src/seeds.ts';

const [BUILD, AUD] = ['handline.term-build', 'handline.auditor']; // local-ref-ok: fixture agents

/** The fake with the prompt rows of requests.view, as need, kind, title and agent. */
async function prompts() {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const rows = async () => {
    const { turn, counts } = await s.client.call('requests.view', {});
    const open = turn.filter((r) => r.source === 'prompt');
    assert.equal(counts.by.permission, open.filter((r) => r.need === 'permission').length);
    return open.map((r) => [r.id, r.need, r.kind, r.title, r.agent]);
  };
  return { ...s, rows };
}
const FIRST = ['pr1', 'permission', 'allow', 'rm -rf build', BUILD]; // the fixtures' own

test("a question's row is a decision, worded by its tool, and goes once it is answered", async () => {
  const { daemon, client, rows } = await prompts();
  SEEDS.question(daemon);
  assert.deepEqual(await rows(), [['q-seed', 'decision', 'decide', 'AskUserQuestion', AUD], FIRST]);
  await client.answerPrompt(AUD, 'q-seed', '1');
  assert.deepEqual(await rows(), [FIRST]);
  for (const [words, title] of [
    [{ tool: 'Edit', reason: 'why' }, 'Edit'],
    [{ reason: 'why' }, 'why'],
    [{}, 'needs your answer'],
  ] as const) {
    daemon.sessions.get(AUD)!.prompt = { id: 'x', agent: AUD, kind: 'dialog', lines: [], options: [], since: daemon.iso(), ...words };
    assert.deepEqual((await rows())[0], ['x', 'decision', 'decide', title, AUD]);
  }
  client.close();
});

test("a session's own prompt is a row while it is open, and the event that tells of it carries the rows", async () => {
  const { daemon, client, rows } = await prompts();
  const told: [string, unknown, string[]][] = [];
  client.onEvent((e: Event) => {
    if (e.type !== 'for_you.opened' && e.type !== 'for_you.closed') return;
    const { count, requests } = e.data as { count: number; requests: { view: { order: { turn: string[] } } } };
    const { turn } = requests.view.order;
    told.push([e.type, count === turn.length, turn.filter((k) => k.startsWith('prompt:'))]);
  });
  await client.subscribe(['for_you']);
  await client.attachTerminal(BUILD);
  await client.startSession(BUILD);
  await typeAt(client, BUILD, 'push\r');
  daemon.settle();
  await until(() => told.length === 1, 'opened');
  const { id, command } = daemon.sessions.get(BUILD)!.prompt!;
  // The agent's one open prompt: the fixtures' own stands behind it.
  assert.deepEqual(await rows(), [[id, 'permission', 'allow', command, BUILD]]);
  await typeAt(client, BUILD, '\x1b');
  await until(() => told.length === 2, 'closed');
  assert.deepEqual(await rows(), [FIRST]);
  assert.deepEqual(told, [
    ['for_you.opened', true, [`prompt:${id}`]],
    ['for_you.closed', true, ['prompt:pr1']],
  ]);
  client.close();
});

test('a prompt the fixtures put in the inbox is answered as a session’s own, once', async () => {
  const { client, rows } = await prompts();
  assert.equal((await client.call('agent.get', { agent: BUILD })).prompt?.id, 'pr1');
  await assert.rejects(client.answerPrompt(BUILD, 'pr1', 'maybe'), (e: RpcError) => e.code === 'bad_request');
  assert.deepEqual(await rows(), [FIRST]);
  await client.answerPrompt(BUILD, 'pr1', 'allow');
  assert.deepEqual(await rows(), []);
  await assert.rejects(client.answerPrompt(BUILD, 'pr1', 'allow'), (e: RpcError) => e.gate === 'settled' && /Allowed/i.test(e.message));
  client.close();
});

test('a prompt both its session and its inbox item carry is one row, so (kind, id) names one item', async () => {
  const { daemon, client, rows } = await prompts();
  SEEDS['prompt-asks'](daemon);
  const ids = (await rows()).map(([id]) => id);
  assert.deepEqual([...ids].sort(), ['ask-plain', 'ask-question', 'ask-reason']);
  client.close();
});
