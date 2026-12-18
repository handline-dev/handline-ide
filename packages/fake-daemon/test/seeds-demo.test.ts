import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test('demo: the lead splits the ask, QA waits for the owner to allow the charge, then all finish and the lead says so', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'demo');
  await client.start();
  assert.deepEqual([...daemon.sessions.keys()].sort(), [
    'acme',
    'acme.api',
    'acme.design',
    'acme.docs',
    'acme.payments',
    'acme.qa',
    'acme.web',
  ]);
  await client.call('chat.send', { agent: 'acme', body: 'Add Apple Pay to checkout', request_id: 'op-demo' });
  daemon.settle();
  const qa = daemon.sessions.get('acme.qa')!;
  assert.equal(qa.state, 'waiting');
  assert.match(qa.prompt!.command!, /stripe charges create/);
  const titles = (state: string) =>
    daemon.tasks
      .all()
      .filter((t) => t.state === state && t.from === 'acme')
      .map((t) => t.title);
  assert.equal(titles('doing').length, 6);
  assert.ok(titles('doing').includes('Test a real Apple Pay payment'));

  await client.answerPrompt('acme.qa', qa.prompt!.id, '1');
  daemon.settle();
  assert.equal(daemon.sessions.get('acme')!.state, 'idle');
  assert.equal(qa.state, 'idle');
  assert.deepEqual(titles('done'), [
    'Add the Apple Pay button to checkout',
    'Take Apple Pay in the payments API',
    'Test a real Apple Pay payment',
  ]);

  // A second message gets the usual reply; the day does not play again.
  await client.call('chat.send', { agent: 'acme', body: 'Thanks', request_id: 'op-demo-2' });
  daemon.settle();
  assert.equal(titles('doing').length, 3);
  assert.equal(qa.prompt, null);
  client.close();
});
