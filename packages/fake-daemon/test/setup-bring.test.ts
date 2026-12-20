import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';

test('setup.scan lists by kind what can be brought, setup.bring brings the picked ones and their keys, and a later scan leaves them out', async () => {
  const { client } = setup();
  await client.start();
  const first = await client.call('setup.scan', {});
  assert.equal(first.recent_asks, true);
  const kinds = new Map(first.kinds.map((k) => [k.kind, k]));
  assert.deepEqual(
    [...kinds.keys()],
    ['instructions', 'skills', 'commands', 'subagents', 'plugins', 'permissions', 'mcp_servers', 'hooks'],
  );
  assert.equal(kinds.get('skills')?.count, 2, 'a same_name skill is not counted');
  const linear = kinds.get('mcp_servers')!.items.find((i) => i.needs_key)!;
  assert.deepEqual([linear.ticked, linear.keys], [false, ['LINEAR_API_KEY']]);
  const same = kinds.get('skills')!.items.find((i) => i.same_name)!;

  const r = await client.call('setup.bring', { items: [linear.id, same.id, 'skills:claude:gone'], request_id: 'sb-1' });
  assert.deepEqual([r.brought, r.keys], [[linear.id], ['LINEAR_API_KEY']]);
  const ids = (await client.call('setup.scan', {})).kinds.flatMap((k) => k.items.map((i) => i.id));
  assert.ok(!ids.includes(linear.id) && ids.includes(same.id), 'the brought one is left out; the same_name one stays');
  await assert.rejects(client.call('setup.bring', { items: [], request_id: 'sb-2' }), (e: RpcError) => e.code === 'bad_request');

  await client.call('setting.set', { key: 'recent_asks', value: false, request_id: 'sb-3' });
  assert.equal((await client.call('setup.scan', {})).recent_asks, false);
});

test('team.cases lists each case without its text, gives the named one whole, and an unknown name is not_found', async () => {
  const { client } = setup();
  await client.start();
  const { cases } = await client.call('team.cases', {});
  assert.ok(cases.length >= 1 && cases.every((c) => c.name && c.title && c.line && c.text === undefined));
  const one = (await client.call('team.cases', { name: 'two-repos' })).cases;
  assert.deepEqual(
    [one.length, one[0]?.title, one[0]?.text?.startsWith('# Two repos, one reviewer')],
    [1, 'Two repos, one reviewer', true],
  );
  await assert.rejects(client.call('team.cases', { name: 'nope' }), (e: RpcError) => e.code === 'not_found');
});

test("the proposal-team seed raises the lead's bundle with what it saw, the case it follows and each agent's job", async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'proposal-team');
  await client.start();
  const p = (await client.call('proposal.list', {})).proposals.find((x) => x.kind === 'bundle')!;
  assert.equal(p.saw?.length, 3);
  assert.deepEqual(p.follows, { name: 'two-repos', title: 'Two repos, one reviewer' });
  assert.deepEqual(
    p.changes?.map((c) => c.job),
    ['Fixes and features in shop-api', 'Screens in shop-web', 'Reads each change · not its author · remembers your corrections'],
  );
});
