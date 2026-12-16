import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Event, type RpcError } from '@handline/client';
import type { Prompt } from '@handline/contract';
import { setup, until } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

const agent = 'handline.term-build'; // local-ref-ok: the capture-ask seed's agent

test('a capture ask names the app; an owner Always allow keeps it on the list, and taking it off says so', async () => {
  const { daemon, client } = setup({ role: 'owner' });
  applySeeds(daemon, 'capture-ask');
  daemon.sessions.get(agent)!.open = true;
  await client.start();
  const prompt = (await client.call('agent.get', { agent })).prompt as Prompt;
  assert.equal(prompt.source, 'capture');
  assert.deepEqual(prompt.app, { bundle: 'com.apple.Safari', name: 'Safari' });
  assert.deepEqual(
    prompt.options.map((o) => o.label),
    ['Allow once', 'Always allow Safari, for all agents', "Don't allow"],
  );
  assert.deepEqual(
    (await client.call('screen.always', {})).apps.map((a) => a.bundle),
    ['com.apple.finder'],
  );
  assert.equal((await client.call('screen.icon', { bundle: 'com.apple.Safari' })).mime, 'image/png');

  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['agents']);
  await client.answerPrompt(agent, prompt.id, 'always');
  assert.deepEqual(
    (await client.call('screen.always', {})).apps.map((a) => a.bundle),
    ['com.apple.Safari', 'com.apple.finder'],
  );
  await until(() => seen.some((e) => e.type === 'screen.always_changed'), 'screen.always_changed');

  const removed = await client.call('screen.always_remove', { bundle: 'com.apple.Safari', request_id: 'r1' });
  assert.equal(removed.removed, true);
  assert.deepEqual(
    (await client.call('screen.always', {})).apps.map((a) => a.bundle),
    ['com.apple.finder'],
  );
  client.close();
});

test('a member cannot take an app off the always list', async () => {
  const { daemon, client } = setup({ role: 'member' });
  applySeeds(daemon, 'capture-ask');
  await client.start();
  await assert.rejects(
    client.call('screen.always_remove', { bundle: 'com.apple.finder', request_id: 'r1' }),
    (e: RpcError) => e.code === 'refused' && e.data?.gate === 'role',
  );
  client.close();
});
