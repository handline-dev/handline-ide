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

test('team.templates gives the whole catalogue: tags, teams with their plan and picture, and jobs', async () => {
  const { client } = setup();
  await client.start();
  const { tags, teams, jobs } = await client.call('team.templates', {});
  assert.ok(tags.length > 0 && jobs.length > 0);
  assert.ok(teams.every((t) => t.key && t.picture === t.key && t.agents[0]?.job === 'lead'));
  assert.equal(teams.find((t) => t.key === 'solo-app')?.plan?.key, 'pro');
});

test("the proposal-team seed raises the lead's bundle with what it saw, the case it follows and each agent's job", async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'proposal-team');
  await client.start();
  const p = (await client.call('proposal.list', {})).proposals.find((x) => x.kind === 'bundle')!;
  assert.equal(p.saw?.length, 3);
  assert.deepEqual(p.follows, { name: 'web-product', title: 'Web product' });
  assert.deepEqual(
    p.changes?.map((c) => c.job),
    ['Fixes and features in shop-api', 'Screens in shop-web', 'Reads each change · not its author · remembers your corrections'],
  );
});

test('team.suggest answers a known workspace with a template the catalogue has and facts it has tags for, and an unknown one is not_found', async () => {
  const { client } = setup();
  await client.start();
  const name = (await client.call('workspaces.list', {})).workspaces[0].name;
  const [suggestion, catalogue] = await Promise.all([client.call('team.suggest', { workspace: name }), client.call('team.templates', {})]);
  assert.ok(catalogue.teams.some((t) => t.key === suggestion.template));
  for (const { tag } of suggestion.facts)
    assert.ok(
      catalogue.tags.some((t) => t.key === tag),
      tag,
    );
  await assert.rejects(client.call('team.suggest', { workspace: 'nowhere' }), (e: RpcError) => e.code === 'not_found');
});
