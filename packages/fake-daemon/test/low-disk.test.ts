import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup, until } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';
import { SELF_NODE } from '#src/usage.ts';

test('a low disk is said by the status, its health, requests.view, each naming the machine', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  const title = 'mac: disk low, 7.4 GB free';
  s.daemon.admin.machineNeeds = [{ kind: 'disk', since: new Date().toISOString(), text: title }];

  const status = await s.client.call('daemon.status', {});
  assert.deepEqual(
    status.needs_you?.map((n) => [n.kind, n.text]),
    [['disk', title]],
  );
  assert.deepEqual(
    [status.health?.level, status.health?.text, status.health?.kind, status.health?.machine],
    ['held', 'mac: disk low', 'need', SELF_NODE],
  );

  const view = async () => (await s.client.call('requests.view', {})).alerts.filter((r) => r.id === 'disk');
  const [row] = await view();
  assert.deepEqual([row.title, row.source, row.warning], [title, 'machine', { kind: 'disk', machine: SELF_NODE }]);

  await s.client.call('warning.dismiss', { id: 'disk', request_id: 'd1' });
  assert.deepEqual(await view(), []);
});

test('the low-disk seed opens a for-you item naming the machine', async () => {
  const s = setup({ client: 'boss' });
  await s.client.start();
  await s.client.subscribe(['for_you']);
  const items: unknown[] = [];
  s.client.onEvent((e) => {
    if (e.type === 'for_you.opened') items.push((e.data as { item: unknown }).item);
  });

  applySeeds(s.daemon, 'low-disk');
  await until(() => items.length === 1, 'the for-you item');
  const { id, need, machine } = items[0] as { id: string; need: string; machine: string };
  assert.deepEqual([id, need, machine], ['disk', 'alert', SELF_NODE]);
  const status = await s.client.call('daemon.status', {});
  assert.equal(status.health?.text, 'mac: disk low');
  assert.equal(status.resources?.machine.disk_free_bytes, 7.4 * 2 ** 30);
});
