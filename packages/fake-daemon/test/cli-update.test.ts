import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { setup, until } from '#src/helpers.ts';
import { MASTER_NODE } from '#src/lentnode.ts';

test('missing tool seeds expose install states and clear the hold only on success', async () => {
  for (const [seed, capable, state] of [
    ['tool-missing', true, undefined],
    ['tool-missing-unsupported', false, undefined],
    ['tool-missing-waiting', true, 'running'],
    ['tool-missing-failed', true, 'failed'],
  ] as const) {
    const { daemon, client } = setup();
    applySeeds(daemon, seed);
    await client.start();
    const agent = async () => (await client.call('agents.list', {})).agents.find((item) => item.key === 'studio.notes')!;
    assert.equal((await agent()).needs_login?.tool_missing, true);
    const node = (await client.call('node.status', {})).nodes.find((item) => item.id === 'n-d-studio')!;
    assert.equal(node.cli_installs?.claude === true, capable);
    assert.equal((await client.call('device.cli_update', { device: 'd-studio', vendor: 'claude' })).action?.state, state);
    if (seed === 'tool-missing') {
      await client.call('device.install_cli', { device: 'd-studio', vendor: 'claude', request_id: 'failed-install' });
      daemon.admin.cliUpdate.finish('n-d-studio', 'claude', { said: 'Install failed', command: '', output: '' });
      assert.equal((await agent()).needs_login?.tool_missing, true);
      await client.call('device.install_cli', { device: 'd-studio', vendor: 'claude', request_id: 'install' });
      daemon.admin.cliUpdate.finish('n-d-studio', 'claude');
      assert.equal((await agent()).needs_login, null);
    }
    client.close();
  }
});

function lent(restartMs = 60_000) {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  daemon.admin.lend({ id: 'd-old', name: 'Old MacBook', kind: 'mac' });
  daemon.admin.nodeUpdate.restartMs = restartMs;
  const read = (device = 'd-old', vendor = 'codex') => client.call('device.cli_update', { device, vendor });
  const update = (request_id: string, device = 'd-old', vendor = 'codex') =>
    client.call('device.update_cli', { device, vendor, request_id });
  return { daemon, client, read, update };
}

test('a CLI install takes a node id, uses the same action, and exposes capability', async () => {
  const { daemon, client, read } = lent();
  await client.start();
  const node = (await client.call('node.status', {})).nodes.find((item) => item.id === 'n-d-old')!;
  assert.equal(node.cli_installs?.codex, true);
  const started = await client.call('device.install_cli', { device: 'n-d-old', vendor: 'codex', request_id: 'install' });
  assert.equal(started.action.stage, 'installing');
  assert.equal((await read('n-d-old')).action?.id, started.action.id);
  daemon.admin.cliUpdate.finish('n-d-old', 'codex');
  assert.equal((await read()).action, null);
  daemon.admin.lend({ id: 'd-legacy', name: 'Legacy', kind: 'mac', lent: { cli_installs: {} } });
  await assert.rejects(
    client.call('device.install_cli', { device: 'n-d-legacy', vendor: 'codex', request_id: 'old' }),
    (e: RpcError) => e.data?.gate === 'state',
  );
  daemon.admin.lend({ id: 'd-older', name: 'Older', kind: 'mac', lent: { cli_installs: undefined } });
  const older = (await client.call('node.status', {})).nodes.find((item) => item.id === 'n-d-older')!;
  assert.equal(older.cli_installs, undefined);
  await assert.rejects(
    client.call('device.install_cli', { device: 'n-d-older', vendor: 'codex', request_id: 'older' }),
    (e: RpcError) => e.data?.gate === 'state',
  );
  daemon.admin.lend({ id: 'd-absent', name: 'Absent', kind: 'mac' });
  const absent = daemon.admin.lent.get('d-absent')!.row;
  Reflect.deleteProperty(absent, 'cli_installs');
  assert.equal('cli_installs' in absent, false);
  const absentNode = (await client.call('node.status', {})).nodes.find((item) => item.id === 'n-d-absent')!;
  assert.equal(absentNode.cli_installs, undefined);
  await assert.rejects(
    client.call('device.install_cli', { device: 'n-d-absent', vendor: 'codex', request_id: 'absent' }),
    (e: RpcError) => e.data?.gate === 'state',
  );
  client.close();
});

test('a CLI update is one action a resend answers, a second press is refused, and a success leaves nothing', async () => {
  const { daemon, client, read, update } = lent();
  await client.start();
  assert.deepEqual(await read(), { action: null, command: '', output: '' });
  const first = await update('cu-1', 'Old MacBook');
  assert.deepEqual(
    [first.accepted, first.action.kind, first.action.state, first.action.stage],
    [true, 'cli_update', 'running', 'updating'],
  );
  assert.equal((await update('cu-1', 'Old MacBook')).action.id, first.action.id);
  await assert.rejects(update('cu-2'), (e: RpcError) => e.data?.gate === 'state');
  daemon.admin.cliUpdate.finish('n-d-old', 'codex');
  assert.deepEqual(await read(), { action: null, command: '', output: '' });
  client.close();
});

test('a failed CLI update keeps why, the command and the output until the next try', async () => {
  const { daemon, client, read, update } = lent();
  await client.start();
  await update('cu-1');
  const failure = { said: 'Codex is still 0.1.0', command: '/opt/homebrew/bin/brew upgrade codex', output: 'Error: locked' };
  daemon.admin.cliUpdate.finish('n-d-old', 'codex', failure);
  const failed = await read();
  assert.deepEqual(
    [failed.action?.state, failed.action?.said, failed.command, failed.output],
    ['failed', failure.said, failure.command, failure.output],
  );
  await update('cu-2');
  const again = await read();
  assert.deepEqual([again.action?.state, again.command, again.output], ['running', '', '']);
  daemon.admin.cliUpdate.finish('n-d-old', 'codex');
  assert.deepEqual(await read(), { action: null, command: '', output: '' });
  client.close();
});

test('old-tool seed shows the action on the node and agent and emits changes', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'tool-too-old');
  await client.start();
  const seen: string[] = [];
  client.onEvent((event) => seen.push(event.type));
  await client.subscribe(['nodes', 'agents']);
  const node = async () => (await client.call('node.status', {})).nodes.find((item) => item.id === 'n-d-air')!;
  const agent = async () => (await client.call('agents.list', {})).agents.find((item) => item.key === 'site')!;
  assert.equal((await node()).blockers[0]?.can_update, true);
  assert.equal((await agent()).tool_update?.reason, 'cli_old');
  await client.call('device.update_cli', { device: 'd-air', vendor: 'codex', request_id: 'old-tool' });
  assert.deepEqual((await node()).blockers[0]?.update_action?.progress, { done: 0, of: 2 });
  assert.equal((await agent()).tool_update?.action?.stage, 'waiting');
  await until(() => seen.includes('nodes.changed') && seen.includes('agent.changed'), 'both update events');
  daemon.admin.cliUpdate.finish('n-d-air', 'codex');
  assert.equal((await node()).blockers.length, 0);
  assert.equal((await agent()).tool_update, null);
  client.close();
});

test('old-tool seed variants expose unavailable, updating and both kinds of failure', async () => {
  for (const [seed, can, stage, command] of [
    ['tool-too-old-unavailable', false, undefined, ''],
    ['tool-too-old-updating', true, 'updating', ''],
    ['tool-too-old-failed', true, 'updating', '/opt/homebrew/bin/brew upgrade codex'],
    ['tool-too-old-failed-manual', true, 'updating', ''],
  ] as const) {
    const { daemon, client } = setup();
    applySeeds(daemon, seed);
    await client.start();
    const node = (await client.call('node.status', {})).nodes.find((item) => item.id === 'n-d-air')!;
    assert.equal(node.blockers[0]?.can_update, can, seed);
    assert.equal(node.blockers[0]?.update_action?.stage, stage, seed);
    assert.equal('command' in (node.blockers[0]?.update_action ?? {}), false, seed);
    assert.equal('output' in (node.blockers[0]?.update_action ?? {}), false, seed);
    const detail = await client.call('device.cli_update', { device: 'd-air', vendor: 'codex' });
    assert.equal(detail.command, command, seed);
    client.close();
  }
});

test('a CLI update counts the agents it waits for, then updates and ends by itself; an offline machine fails', async () => {
  const { daemon, client, read, update } = lent(20);
  const working = [...daemon.sessions.values()].find((s) => s.fx.model === 'opus')!;
  working.state = 'running';
  await client.start();
  const waiting = (await update('cu-1', 'd-master', 'claude')).action;
  assert.deepEqual([waiting.stage, waiting.progress], ['waiting', { done: 0, of: 1 }]);
  daemon.admin.lend({ id: 'd-off', name: 'Off Mac', kind: 'mac', lent: { online: false } });
  await update('cu-2', 'd-off');
  await new Promise((r) => setTimeout(r, 80));
  assert.equal((await read('d-master', 'claude')).action?.stage, 'waiting');
  working.state = 'idle';
  const { actions } = daemon.admin.nodeUpdate;
  const ran = (subject: string) => !actions.running('cli_update', subject);
  await until(() => ran(`${MASTER_NODE}:claude`) && ran('n-d-off:codex'), 'both updates to end');
  assert.equal((await read('d-master', 'claude')).action, null);
  assert.equal((await read('d-off')).action?.said, 'The update could not be asked of Off Mac');
  client.close();
});

test("only a device's own person updates its tools, on a machine, with a tool Handline knows", async () => {
  const { daemon, client, read, update } = lent();
  applySeeds(daemon, 'sharing');
  await client.start();
  const gate = (name: string) => (e: RpcError) => e.data?.gate === name;
  await assert.rejects(update('cu-1', 'd-share-mina'), gate('person'));
  await assert.rejects(read('d-share-mina'), gate('person'));
  await assert.rejects(update('cu-2', 'd2'), gate('kind'));
  assert.equal((await read('d2')).action, null);
  await assert.rejects(update('cu-3', 'd-old', 'gemini'), (e: RpcError) => e.data?.field === 'vendor');
  await assert.rejects(update('cu-4', 'd-gone'), (e: RpcError) => e.data?.what === 'device');
  client.close();
});
