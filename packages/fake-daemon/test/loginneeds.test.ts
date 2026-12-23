import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { Event, RequestsChange, Topic } from '@handline/contract';
import { second, setup, until } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';
import { RUNNER_NODE } from '#src/usage.ts';

test('login fixtures show a remote need, a pin, and Add account on separate Requests rows', async (t) => {
  let now = Date.UTC(2026, 0, 1);
  const { daemon, client } = setup({ daemon: { now: () => new Date(now++) } });
  t.after(() => client.close());
  applySeeds(daemon, ['login-needs']);
  await client.start();
  const { turn } = await client.call('requests.view', {});
  const rows = turn.filter((row) => row.source === 'login');
  // Requests sorts newest first. The fixture promises distinct rows regardless of their order.
  assert.deepEqual(
    new Set(rows.map(({ login_need, agents }) => [login_need?.vendor, login_need?.accounts, agents])),
    new Set([
      ['claude', ['alpha', 'beta'], ['studio']],
      ['claude', ['beta'], ['studio.review']],
      ['codex', [], ['studio.notes']],
    ]),
  );
  assert.equal((await client.call('agent.get', { agent: 'studio' })).needs_login?.machine, RUNNER_NODE);
});

test('the move fixture previews logins for both tools before the workspace moves', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, ['move-login-needs']);
  await client.start();
  const { needs } = await client.call('workspace.move.login_needs', { workspace: 'studio', machine: RUNNER_NODE });
  assert.deepEqual(
    needs.map((row) => [row.login_need.vendor, row.agent_count]),
    [
      ['claude', 1],
      ['codex', 1],
    ],
  );
  client.close();
});

test('move login needs intersect the effective accounts rule with an agent pin', async (t) => {
  const { daemon, client } = setup();
  applySeeds(daemon, ['move-login-needs']);
  const claude = daemon.sessions.get('studio')!;
  await client.start();
  t.after(() => client.close());
  const setAccounts = (value: string[] | null, workspace?: string) => daemon.rules.put({ workspace, key: 'accounts', value });
  const choices = async () => {
    const { needs } = await client.call('workspace.move.login_needs', { workspace: 'studio', machine: RUNNER_NODE });
    return needs.map(({ login_need }) => [login_need.vendor, login_need.accounts]);
  };

  await setAccounts(['sigma']);
  assert.deepEqual(await choices(), [['codex', ['sigma']]]);

  await setAccounts(['alpha', 'beta'], 'studio');
  assert.deepEqual(await choices(), [['claude', ['alpha', 'beta']]]);
  claude.settings.account = 'beta';
  assert.deepEqual(await choices(), [['claude', ['beta']]]);

  await setAccounts(['alpha'], 'studio');
  assert.deepEqual(await choices(), []);

  await setAccounts([], 'studio');
  assert.deepEqual(await choices(), [
    ['claude', ['beta']],
    ['codex', ['sigma']],
  ]);

  await setAccounts(null, 'studio');
  assert.deepEqual(await choices(), [['codex', ['sigma']]]);
});

for (const resume of ['live', 'replay'] as const) {
  test(`login-needed reads and ${resume} patches use the viewing person`, async (t) => {
    const { daemon, client: owner, net } = setup();
    applySeeds(daemon, ['login-needs']);
    const person = daemon.people.add({ display_name: 'Member', role: 'member' });
    const member = second(daemon, net, { role: 'member', person });
    t.after(() => {
      owner.close();
      member.close();
    });
    await Promise.all([owner.start(), member.start()]);

    const agent = 'studio.notes';
    const topics: Topic[] = ['agents', 'for_you'];
    const since = daemon.log.head;
    const observe = (client: typeof owner) => {
      const events: Event[] = [];
      client.onEvent((event) => events.push(event));
      return events;
    };
    const ownerEvents = observe(owner);
    const memberEvents = observe(member);
    if (resume === 'live') await Promise.all([owner.subscribe(topics), member.subscribe(topics)]);
    const { account } = await owner.call('account.add', { vendor: 'codex', request_id: 'add' });
    if (resume === 'replay') await Promise.all([owner.call('subscribe', { topics, since }), member.call('subscribe', { topics, since })]);

    for (const { client, events, need } of [
      { client: member, events: memberEvents, need: null },
      { client: owner, events: ownerEvents, need: { machine: RUNNER_NODE, vendor: 'codex', accounts: [account] } },
    ]) {
      const { agents } = await client.call('agents.list', {});
      assert.deepEqual(agents.find((row) => row.key === agent)?.needs_login, need);
      assert.deepEqual((await client.call('agent.get', { agent })).needs_login, need);
      const { turn, counts } = await client.call('requests.view', {});
      assert.equal(turn.filter((row) => row.source === 'login').length, need ? 3 : 0);

      await until(() => events.some((event) => event.type === 'for_you.changed'), 'Requests patch');
      const changed = events.find((event) => event.type === 'agent.changed' && event.agent === agent);
      assert.deepEqual(changed?.data.needs_login, need);
      const carried = events.find((event) => event.type === 'for_you.changed')?.data.requests as RequestsChange;
      assert.deepEqual(Object.keys(carried.view.rows.turn), carried.view.order.turn);
      assert.deepEqual(
        carried.view.order.turn.map((key) => carried.view.rows.turn[key]),
        turn,
      );
      assert.deepEqual(carried.view.counts, counts);
    }
  });
}

test('the tool-missing fixture names the tool to install and raises no login row', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, ['tool-missing']);
  await client.start();
  const need = (await client.call('agent.get', { agent: 'studio.notes' })).needs_login;
  assert.deepEqual(need, { machine: RUNNER_NODE, vendor: 'claude', accounts: [], tool_missing: true });
  const { turn } = await client.call('requests.view', {});
  assert.equal(turn.filter((row) => row.source === 'login').length, 0);
  client.close();
});
