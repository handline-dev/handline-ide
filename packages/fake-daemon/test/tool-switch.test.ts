import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { AGENTS } from '#src/fixtures.ts';
import { setup } from '#src/helpers.ts';
import { TOOL_MODELS } from '#src/toolmodels.ts';

const AGENT = AGENTS[0].name;

test('cross-tool preview, stored effort and agent views use the same effort', async (t) => {
  const target = TOOL_MODELS.find((model) => model.id === 'gpt-5.6-sol')!;
  const efforts = target.efforts;
  const defaultEffort = target.default_effort;
  t.after(() => Object.assign(target, { efforts, default_effort: defaultEffort }));
  Object.assign(target, { efforts: ['low', 'medium', 'high'], default_effort: 'high' });

  for (const [effort, configured, expected, write] of [
    ['max', 'low', 'low', 'move'],
    ['max', 'max', 'high', 'move'],
    ['medium', 'low', 'medium', 'move'],
    ['max', 'low', 'low', 'setting'],
  ]) {
    const { client, daemon } = setup();
    await client.start();
    try {
      daemon.accounts.add({ name: 'cx', vendor: 'codex' });
      const session = daemon.sessions.get(AGENT)!;
      session.state = 'idle';
      session.settings = { ...session.settings, model: 'claude-sonnet-5-5', effort };
      await client.call('setting.set', { key: 'default_effort_codex', value: configured, request_id: 'configure' });
      const options = await client.call('agent.options', { agent: AGENT });
      assert.deepEqual(options.move_models, [{ tool: 'codex', model: target.id, effort: expected }]);
      if (write === 'move') {
        await client.call('agent.move', { agent: AGENT, account: 'cx', model: target.id, request_id: 'move' });
      } else {
        await client.call('setting.set', { key: 'model', agent: AGENT, value: target.id, request_id: 'model' });
      }
      assert.equal(session.settings.effort, expected);
      const detail = await client.call('agent.get', { agent: AGENT });
      assert.equal(detail.effort, expected);
      assert.equal(detail.settings?.effort, expected);
      const { agents } = await client.call('agents.list', {});
      assert.equal(agents.find((agent) => agent.key === AGENT)?.effort, expected);
    } finally {
      client.close();
    }
  }
});

test('a model of another tool moves the agent to it only once an account of that tool is logged in', async () => {
  const { client, daemon } = setup();
  await client.start();
  const o = await client.call('agent.options', { agent: AGENT });
  assert.ok(o.tool_models.some((m) => m.tool === 'codex' && m.short));
  assert.deepEqual(o.tools, ['claude']);
  const set = (value: string, id: string) => client.call('setting.set', { key: 'model', agent: AGENT, value, request_id: id });
  await assert.rejects(set('gpt-6-luna', 't1'), (e: RpcError) => e.code === 'refused' && /Codex has no account/.test(e.message));
  await assert.rejects(set('llama-9', 't2'), (e: RpcError) => /not one Claude Code or Codex offers/.test(e.message));
  daemon.accounts.add({ name: 'cx', vendor: 'codex' });
  assert.deepEqual((await client.call('agent.options', { agent: AGENT })).tools, ['claude', 'codex']);
  await set('gpt-6-luna', 't3');
  assert.equal(daemon.sessions.get(AGENT)?.settings.vendor, 'codex');
  assert.deepEqual((await client.call('agent.options', { agent: AGENT })).tools, ['codex', 'claude']);
  client.close();
});

test('agent.options gives the same-tier model of each other tool, and a move to it writes that model and tool', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.accounts.add({ name: 'cx', vendor: 'codex' });
  const s = daemon.sessions.get(AGENT)!;
  s.state = 'idle';
  s.settings = { ...s.settings, model: 'claude-sonnet-5-5', effort: 'high' };
  const o = await client.call('agent.options', { agent: AGENT });
  assert.deepEqual(o.move_models, [{ tool: 'codex', model: 'gpt-5.6-sol', effort: 'high' }]);
  const move = (p: Record<string, unknown>, id: string) => client.call('agent.move', { agent: AGENT, account: 'cx', request_id: id, ...p });
  await assert.rejects(move({}, 'm1'), (e: RpcError) => e.code === 'refused' && /name the model/.test(e.message));
  await assert.rejects(move({ model: 'claude-opus-5-5' }, 'm2'), (e: RpcError) => /does not run/.test(e.message));
  await move({ model: 'gpt-5.6-sol' }, 'm3');
  assert.equal(s.settings.vendor, 'codex');
  assert.equal(s.settings.model, 'gpt-5.6-sol');
  assert.equal(s.fx.account, 'cx');
  client.close();
});

test('a move asked mid-turn keeps its model in pending_move and writes nothing yet', async () => {
  const { client, daemon } = setup();
  await client.start();
  daemon.accounts.add({ name: 'cx', vendor: 'codex' });
  const s = daemon.sessions.get(AGENT)!;
  s.state = 'running';
  await client.call('agent.move', { agent: AGENT, account: 'cx', model: 'gpt-6-luna', request_id: 'k1' });
  assert.equal(s.fx.view?.pending_move?.model, 'gpt-6-luna');
  assert.notEqual(s.settings.vendor, 'codex');
  await client.call('agent.move_now', { agent: AGENT, request_id: 'k2' });
  assert.equal(s.fx.view?.pending_move?.model, 'gpt-6-luna');
  client.close();
});
