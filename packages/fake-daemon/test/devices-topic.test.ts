import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Event, type RpcError } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { setup, until } from '#src/helpers.ts';

const AUD = 'handline.auditor';

test('a devices event reaches a client that follows devices with other topics, after logged events moved its cursor', async () => {
  const { client } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['operations']);
  await client.subscribe(['devices']);
  await client.call('workspace.create', { name: 'garden', folder: '~/code/garden/src', request_id: 'dt-1' });
  await until(() => seen.some((e) => e.topic === 'operations' && e.cursor > 0), 'operations');
  await client.call('setting.set', { key: 'on', device: 'm-fake', value: false, request_id: 'dt-2' });
  await until(() => seen.some((e) => e.topic === 'devices' && e.type === 'device.changed'), 'device.changed');
  client.close();
});

test("device.update has a Mac on another build take the master's: its lack goes, nodes changes, and a second Update is refused", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  daemon.spaces.putOn('handline', 'n-d-laptop');
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['nodes']);
  const laptop = async () => {
    const r = (await client.call('node.status', {})) as {
      nodes: { device?: string | null; version?: string; lacks?: { why: string }[] }[];
    };
    return r.nodes.find((n) => n.device === 'd-laptop')!;
  };
  assert.match((await laptop()).lacks![0].why, /^MacBook runs Handline .*: it is starting again on the master's build$/);
  await client.call('setting.set', { key: 'node_build_auto', value: false, request_id: 'du-1' });
  assert.match((await laptop()).lacks![0].why, /update to take work/);
  await until(() => seen.some((e) => e.type === 'nodes.changed'), 'nodes.changed');
  await client.call('device.update', { device: 'd-laptop', request_id: 'du-2' });
  assert.deepEqual((await laptop()).lacks, []);
  await assert.rejects(client.call('device.update', { device: 'd-laptop', request_id: 'du-3' }), (e: RpcError) => e.data?.gate === 'build');
  await assert.rejects(client.call('device.update', { device: 'd-mini', request_id: 'du-4' }), (e: RpcError) => e.data?.gate === 'build');
  client.close();
});

test("the cluster's newest is a lent Mac app's release newer than the master's, and the master's row updates to it", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  await client.start();
  assert.equal(((await client.call('node.status', {})) as { newest: string }).newest, '0.44.0');
  const { devices } = (await client.call('devices.list', {})) as { devices: { master?: boolean; update_to: string | null }[] };
  assert.equal(devices.find((d) => d.master)!.update_to, '0.44.0');
  client.close();
});

test('a setting node.status shows and an agent field send nodes.changed', async () => {
  const { client } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['nodes']);
  const changes = () => seen.filter((e) => e.type === 'nodes.changed').length;
  await client.call('setting.set', { key: 'node_build_auto', value: false, request_id: 'np-1' });
  await until(() => changes() === 1, 'nodes.changed after the setting');
  await client.call('setting.set', { key: 'model', agent: AUD, value: 'opus', request_id: 'np-2' });
  await until(() => changes() === 2, 'nodes.changed after an agent field is set');
  client.close();
});

test('device.rename gives a device the one name node.status shows, and refuses a name another device has', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  await client.start();
  await client.call('device.rename', { device: 'd-laptop', name: '  Desk Mac  ', request_id: 'dr-1' });
  const r = (await client.call('node.status', {})) as { nodes: { device?: string | null; name: string }[] };
  assert.equal(r.nodes.find((n) => n.device === 'd-laptop')!.name, 'Desk Mac');
  await assert.rejects(
    client.call('device.rename', { device: 'd-mini', name: 'desk mac', request_id: 'dr-2' }),
    (e: RpcError) => e.data?.gate === 'name',
  );
  await assert.rejects(client.call('device.rename', { device: 'd-mini', name: ' ', request_id: 'dr-3' }));
  client.close();
});
