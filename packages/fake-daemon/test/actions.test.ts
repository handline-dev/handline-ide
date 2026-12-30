import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Device, LastAction, Node, RpcError } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { setup } from '#src/helpers.ts';
import { OWNER } from '#src/names.ts';

type Listed = { devices: (Device & { last_action?: LastAction })[]; last_pairing?: LastAction };

test("a lent machine's update is an action that ends done with its name, and rides node.status and its device", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  daemon.admin.lend({ id: 'd-old', name: 'Old MacBook', kind: 'mac', on: true, lent: { version: '0.41.0' } });
  await client.start();
  const lastOf = async () => {
    const { nodes } = (await client.call('node.status', {})) as { nodes: (Node & { last_action?: LastAction })[] };
    return nodes.find((n) => n.device === 'd-old')?.last_action;
  };
  assert.equal(await lastOf(), undefined);
  await client.call('device.update', { device: 'd-old', request_id: 'ac-1' });
  assert.deepEqual([(await lastOf())?.kind, (await lastOf())?.state, (await lastOf())?.stage], ['update', 'running', 'preparing']);
  daemon.admin.nodeUpdate.back('n-d-old');
  const done = await lastOf();
  assert.equal(done?.state, 'done');
  assert.match(done?.said ?? '', /^Old MacBook updated to /);
  const listed = (await client.call('devices.list', {})) as Listed;
  assert.equal(listed.devices.find((d) => d.id === 'd-old')?.last_action?.state, 'done');
  client.close();
});

test("a press hides how the person's other machines' earlier updates failed, offline ones included", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  daemon.admin.lend({ id: 'd-old', name: 'Old MacBook', kind: 'mac', on: true, lent: { version: '0.41.0' } });
  daemon.admin.lend({ id: 'd-off', name: 'Off Mac', kind: 'mac', on: true, lent: { version: '0.41.0', online: false } });
  const { actions } = daemon.admin.nodeUpdate;
  actions.begin('update', 'n-d-off', 'preparing');
  actions.end('update', 'n-d-off', { state: 'failed', said: 'Off Mac stopped updating.' });
  await client.start();
  await client.call('device.update', { device: 'd-old', request_id: 'ac-9' });
  assert.equal(actions.last('n-d-off', 'update'), undefined);
  client.close();
});

test('make main ends failed with why, as the daemon does when the machine does not take over', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  daemon.admin.lend({ id: 'd-old', name: 'Old MacBook', kind: 'mac', on: true });
  daemon.admin.nodeUpdate.restartMs = 5;
  await client.start();
  await assert.rejects(
    client.call('device.make_master', { device: 'd-gone', request_id: 'ac-10' }),
    (e: RpcError) => e.data?.what === 'device',
  );
  await assert.rejects(
    client.call('device.make_master', { device: 'd-old', request_id: 'ac-11' }),
    (e: RpcError) => e.data?.gate === 'share',
  );
  daemon.admin.shares.set({ key: 'share', node: 'n-d-old' }, 'team', OWNER);
  await client.call('device.make_master', { device: 'd-old', request_id: 'ac-2' });
  const last = async () =>
    ((await client.call('devices.list', {})) as Listed).devices.find((d) => d.id === 'd-old')?.last_action as LastAction;
  assert.deepEqual([(await last()).kind, (await last()).state], ['make_main', 'running']);
  await new Promise((r) => setTimeout(r, 40));
  const failed = await last();
  assert.equal(failed.state, 'failed');
  assert.equal(failed.said, 'Old MacBook did not take over as the main computer, so this one stays it.');
  client.close();
});

test("a pairing is an action: running while its code waits, failed with the device's reason, done when a device joins", async () => {
  const { client } = setup();
  await client.start();
  const lastPairing = async () => ((await client.call('devices.list', {})) as Listed).last_pairing;
  assert.equal(await lastPairing(), undefined);
  const first = (await client.call('device.pair', { request_id: 'ac-3' })) as { code: string };
  assert.deepEqual(
    [(await lastPairing())?.kind, (await lastPairing())?.state, (await lastPairing())?.stage],
    ['pair', 'running', 'waiting'],
  );
  await assert.rejects(
    client.call('device.redeem_failed', { code: 'NOPE-NOPE-NOPE-NOPE', reason: 'x', request_id: 'ac-4' }),
    (e: RpcError) => e.data?.gate === 'pairing_code',
  );
  await client.call('device.redeem_failed', { code: first.code, reason: 'This app is too old\nto join.', request_id: 'ac-5' });
  assert.equal((await lastPairing())?.state, 'failed');
  assert.equal((await lastPairing())?.said, 'The device could not join: This app is too old to join.');
  await assert.rejects(
    client.call('device.redeem', { code: first.code, name: 'Phone', request_id: 'ac-6' }),
    (e: RpcError) => e.data?.gate === 'pairing_code',
  );
  const second = (await client.call('device.pair', { request_id: 'ac-7' })) as { code: string };
  await client.call('device.redeem', { code: second.code, name: 'Phone', request_id: 'ac-8' });
  assert.deepEqual([(await lastPairing())?.state, (await lastPairing())?.said], ['done', 'Phone joined.']);
  client.close();
});

test('the alone seed leaves no paired device, stale ones included', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'alone');
  await client.start();
  const listed = (await client.call('devices.list', {})) as Listed;
  assert.deepEqual(
    listed.devices.map((d) => d.id),
    ['d-master'],
  );
  client.close();
});
