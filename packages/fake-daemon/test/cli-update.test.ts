import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { RpcError } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { setup, until } from '#src/helpers.ts';
import { MASTER_NODE } from '#src/lentnode.ts';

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
  client.close();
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
