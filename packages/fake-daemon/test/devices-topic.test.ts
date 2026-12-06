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
  assert.match((await laptop()).lacks![0].why, /starting again on the master's build/);
  await client.call('settings.set', { changes: { node_build_auto: false }, request_id: 'du-1' });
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

test('the placement setting and an agent.set send nodes.changed, as node.status shows both', async () => {
  const { client } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['nodes']);
  const changes = () => seen.filter((e) => e.type === 'nodes.changed').length;
  await client.call('settings.set', { changes: { agent_placement: 'manual' }, request_id: 'np-1' });
  await until(() => changes() === 1, 'nodes.changed after the setting');
  await client.call('agent.set', { agent: AUD, values: { device: '' }, request_id: 'np-2' });
  await until(() => changes() === 2, 'nodes.changed after agent.set');
  client.close();
});

test('placement: an agent a lent Mac lacks something for stays here with why; a pin is read on manual and kept on auto', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  await client.start();
  type Row = { agent: string; device: string; why: string; pin?: string };
  const row = async (agent: string) => {
    const r = ((await client.call('node.status', {})) as { placement: { agents: Row[] } }).placement.agents.find((a) => a.agent === agent);
    assert.ok(r, `${agent} has a row`);
    return r;
  };
  const [here, studio, server] = ['m-fake', 'n-d-studio', 'n-d-build'];
  assert.equal((await row('handline.term-build')).device, studio);
  const auditor = await row('handline.auditor');
  assert.equal(auditor.device, here);
  assert.match(auditor.why, /no other device has room, so it stays here/);
  await client.call('agent.set', { agent: 'handline.term-build', values: { device: server }, request_id: 'pl-1' });
  await client.call('agent.set', { agent: 'handline.auditor', values: { device: studio }, request_id: 'pl-2' });
  assert.equal((await row('handline.term-build')).device, studio);
  await client.call('settings.set', { changes: { agent_placement: 'manual' }, request_id: 'pl-3' });
  const term = await row('handline.term-build');
  assert.equal(term.device, server);
  assert.equal(term.why, 'pinned to build-server');
  const pinned = await row('handline.auditor');
  assert.equal(pinned.device, here);
  assert.match(pinned.why, /pinned to Studio, which cannot take it now \(its project is not there\), so it starts here/);
  await client.call('settings.set', { changes: { agent_placement: 'auto' }, request_id: 'pl-4' });
  assert.equal((await row('handline.term-build')).pin, server);
  client.close();
});
