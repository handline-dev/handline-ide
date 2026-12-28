import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applySeeds } from '#src/seeds.ts';
import { callerNodeOf } from '#src/callernode.ts';
import { setup } from '#src/helpers.ts';

test('a task opened with this_device keeps the caller node; any other has none until placed', async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'devices');
  await client.start();
  const open = async (extra: Record<string, unknown>) => {
    const { task } = await client.call('task.new', { owner: 'human', title: 'Look', request_id: `r${Math.random()}`, ...extra });
    return (await client.call('task.get', { task: Number(task) })).device;
  };
  assert.equal(await open({ this_device: true }), 'm-fake');
  assert.equal(await open({}), null);
  assert.equal(await open({ this_device: false }), null);
  await assert.rejects(open({ this_device: 'yes' }), /this_device/);
});

test('a device that is no Mac or server of the team runs no work', () => {
  const { daemon } = setup();
  applySeeds(daemon, 'devices');
  const node = (id: string) => daemon.admin.lent.get(id)?.node;
  assert.equal(callerNodeOf({ kind: 'device', device: 'd-master' }, node), 'm-fake');
  assert.throws(() => callerNodeOf({ kind: 'device', device: 'd-unknown' }, node), /runs no work/);
});
