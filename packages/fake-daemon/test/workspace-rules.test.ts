import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Failure } from '#src/errors.ts';
import { setup } from '#src/helpers.ts';

const at = new Date('2026-11-12T10:00:00Z');

test('workspace.rules: a workspace value beats the machine default, a key set nowhere is not listed, and null clears', async () => {
  const { client, daemon } = setup({ daemon: { now: () => at } });
  await client.start();
  const [a] = (await client.call('workspaces.list', {})).workspaces;
  assert.ok(a, 'a seeded workspace');
  const set = (key: string, value: unknown, workspace?: string) => daemon.rules.put({ ...(workspace ? { workspace } : {}), key, value });
  const rules = async (workspace?: string) =>
    (await client.call('workspace.rules', workspace ? { workspace } : {})).rules.map((r) => [r.key, r.value, r.on, r.source]);

  assert.deepEqual(await rules(a.key), []);
  const { text_bytes, limit_bytes } = await client.call('workspace.rules', { workspace: a.key });
  assert.deepEqual([text_bytes, limit_bytes], [0, 2048]);
  assert.equal('text_bytes' in (await client.call('workspace.rules', {})), false);
  set('agent_cap', 3);
  set('agent_cap', 1, a.key);
  const reviewRequired = false;
  set('review_required', reviewRequired, a.name);
  assert.deepEqual(await rules(a.key), [
    ['agent_cap', 1, true, 'workspace'],
    ['review_required', false, false, 'workspace'],
  ]);
  assert.deepEqual(await rules(), [['agent_cap', 3, true, 'machine']]);
  const [row] = (await client.call('workspace.rules', {})).rules;
  assert.equal(row?.set_at, at.getTime() / 1000);

  set('agent_cap', null, a.key);
  assert.deepEqual((await rules(a.key))[0], ['agent_cap', 3, true, 'machine']);
  client.close();
});

test('a rule put refuses an unknown key, a value of the wrong kind, an account no login has and an unknown workspace', () => {
  const { daemon } = setup();
  const bad = (p: Record<string, unknown>, code: string, field?: string) =>
    assert.throws(
      () => daemon.rules.put(p),
      (e: Failure) => {
        assert.equal(e.code, code);
        if (field) assert.equal(e.data.field, field);
        return true;
      },
    );
  bad({ key: 'nope', value: 1 }, 'bad_request', 'key');
  bad({ key: 'agent_cap', value: -1 }, 'bad_request', 'value');
  bad({ key: 'mode_max', value: 'yolo' }, 'bad_request', 'value');
  bad({ key: 'accounts', value: ['no-such-account'] }, 'bad_request', 'value');
  bad({ workspace: 'w999', key: 'agent_cap', value: 1 }, 'not_found');
});

test("a land_by rule put is kept as the agent's key, by name or key, and a name no agent has is refused", async () => {
  const { client, daemon } = setup();
  await client.start();
  const [a] = (await client.call('workspaces.list', {})).workspaces;
  assert.ok(a, 'a seeded workspace');
  const agent = (await client.call('agents.list', {})).agents.find((x) => x.workspace === a.key && x.name !== 'lead');
  assert.ok(agent, 'an agent of the workspace');
  const set = (value: string) => daemon.rules.put({ workspace: a.key, key: 'land_by', value });
  const landBy = async () => (await client.call('workspace.rules', { workspace: a.key })).rules.find((r) => r.key === 'land_by')?.value;

  set(agent.name);
  assert.equal(await landBy(), agent.key);
  set(agent.key);
  assert.equal(await landBy(), agent.key);
  assert.throws(
    () => set('no-such-agent'),
    (e: Failure) => {
      assert.equal(e.code, 'bad_request');
      assert.equal(e.message, 'no agent no-such-agent');
      assert.equal(e.data.field, 'value');
      return true;
    },
  );
  assert.equal(await landBy(), agent.key);
  client.close();
});

test('agent.retire takes the agent out of the rules that name it, and clears one left naming none', async () => {
  const { client, daemon } = setup();
  await client.start();
  const [a] = (await client.call('workspaces.list', {})).workspaces;
  assert.ok(a, 'a seeded workspace');
  const agent = (await client.call('agents.list', {})).agents.find((x) => x.workspace === a.key && x.name !== 'lead');
  assert.ok(agent, 'an agent of the workspace');
  daemon.sessions.get(agent.key)!.state = 'idle';
  daemon.rules.put({ workspace: a.key, key: 'land_by', value: agent.key });
  daemon.rules.put({ workspace: a.key, key: 'agent_cap', value: 2 });
  await client.call('agent.retire', { agent: agent.key, request_id: 'ret-rules' });
  const { rules } = await client.call('workspace.rules', { workspace: a.key });
  assert.deepEqual(
    rules.map((r) => r.key),
    ['agent_cap'],
  );

  // A workspace delete retires its agents the same way, so the machine default forgets them too.
  const [other] = (await client.call('agents.list', {})).agents.filter((x) => x.workspace === a.key);
  assert.ok(other, 'another agent of the workspace');
  daemon.rules.put({ key: 'screen_check_by', value: other.key });
  for (const s of daemon.sessions.values()) if (s.state === 'running') s.state = 'idle';
  await client.call('workspace.delete', { workspace: a.key, worktree: 'force', request_id: 'del-rules' });
  assert.deepEqual((await client.call('workspace.rules', {})).rules, []);
  client.close();
});
