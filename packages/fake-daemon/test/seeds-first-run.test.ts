import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

const status = async (names: string) => {
  const { client, daemon } = setup();
  applySeeds(daemon, names);
  await client.start();
  return { client, daemon };
};

test('start-light: no AI tool, no recent folder, nothing to bring', async (context) => {
  const { client } = await status('start-light');
  context.after(() => client.close());
  assert.deepEqual((await client.call('accounts.list', {})).accounts, []);
  assert.deepEqual((await client.call('accounts.discover', {})).found, []);
  assert.deepEqual((await client.call('repos.recent', {})).folders, []);
  assert.deepEqual((await client.call('setup.scan', {})).kinds, []);
  assert.equal(
    (await client.call('daemon.status', {})).vendors?.some((v) => v.installed),
    false,
  );
});

test('start-claude and start-codex: one connected account, the setup card of that tool only', async (context) => {
  for (const [name, vendor, other] of [
    ['start-claude', 'claude', 'codex'],
    ['start-codex', 'codex', 'claude'],
  ]) {
    const { client } = await status(name);
    context.after(() => client.close());
    const { accounts } = await client.call('accounts.list', {});
    assert.deepEqual(
      accounts.map((a) => [a.vendor, a.login_state]),
      [[vendor, 'ok']],
    );
    const found = (await client.call('accounts.discover', {})).found;
    assert.deepEqual(
      found.map((f) => f.vendor),
      [vendor],
    );
    const { kinds } = await client.call('setup.scan', {});
    assert.ok(kinds.length > 0 && kinds.every((k) => k.items.every((i) => i.from === vendor && i.from !== other)));
    assert.equal((await client.call('repos.recent', {})).folders.length > 0, true);
  }
});

test('ai-found: both logins found, no account yet', async (context) => {
  const { client } = await status('fresh,ai-found');
  context.after(() => client.close());
  assert.equal((await client.call('accounts.list', {})).accounts.length, 0);
  assert.equal((await client.call('accounts.discover', {})).found.length, 2);
});

test('clone-fails refuses Copy from GitHub, clone-running holds it', async (context) => {
  const failing = await status('start-light,clone-fails');
  context.after(() => failing.client.close());
  await assert.rejects(
    failing.client.call('folder.clone', { url: 'https://github.com/me/private', request_id: 'c1' }),
    /repository not found/,
  );
  const held = await status('start-light,clone-running');
  context.after(() => held.client.close());
  const pending = held.client.call('folder.clone', { url: 'https://github.com/me/app', request_id: 'c2' });
  const raced = await Promise.race([pending.then(() => 'answered'), new Promise((r) => setTimeout(() => r('held'), 100))]);
  assert.equal(raced, 'held');
});

test('first-day: a first message gets a settings card, a second a task that finishes and a result from the lead', async (context) => {
  const { client, daemon } = await status('first-day');
  context.after(() => client.close());
  await client.call('chat.send', { agent: 'myapp', body: 'answer faster please', request_id: 'f1' });
  daemon.settle();
  const cards = (await client.call('proposal.list', {})).proposals;
  assert.deepEqual(
    cards.map((p) => [p.kind, p.agent, p.diff]),
    [['settings', 'myapp', 'effort: high -> low']],
  );
  await client.call('chat.send', { agent: 'myapp', body: 'add a pricing link to the footer', request_id: 'f2' });
  daemon.settle();
  const done = daemon.tasks
    .all()
    .filter((t) => t.state === 'done')
    .map((t) => t.title);
  assert.deepEqual(done, ['Add a link to the pricing page in the footer']);
  assert.equal(daemon.sessions.get('myapp.builder')!.state, 'idle');
});
