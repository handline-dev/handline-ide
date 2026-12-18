import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Event, type RpcError } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { githubOf } from '#src/modules.ts';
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

test("device.update has a Mac on another build take the master's: its blocker goes, nodes changes, and a second Update is refused", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  daemon.spaces.putOn('handline', 'n-d-laptop');
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['nodes']);
  const laptop = async () => {
    const r = (await client.call('node.status', {})) as {
      nodes: { device?: string | null; version?: string; updating?: boolean; blockers: { detail?: string }[] }[];
    };
    return r.nodes.find((n) => n.device === 'd-laptop')!;
  };
  assert.match((await laptop()).blockers[0]?.detail ?? '', /^Runs Handline .*: it is starting again on the main computer's build$/);
  await client.call('setting.set', { key: 'cluster_name', value: 'Home', request_id: 'du-1' });
  await until(() => seen.some((e) => e.type === 'nodes.changed'), 'nodes.changed');
  const changes = () => seen.filter((e) => e.type === 'nodes.changed').length;
  const before = changes();
  await client.call('device.update', { device: 'd-laptop', request_id: 'du-2' });
  const pressed = (await client.call('node.status', {})) as {
    update: { to: string; ended: boolean; failed: unknown[]; machines: { node: string; pct: number }[] } | null;
  };
  assert.deepEqual(pressed.update && { ...pressed.update, started: undefined, machines: undefined }, {
    to: '0.44.0',
    ended: false,
    failed: [],
    started: undefined,
    done: 4,
    total: 5,
    pct: 88,
    machines: undefined,
  });
  assert.deepEqual(
    pressed.update?.machines.filter((m) => m.pct < 100),
    [{ node: 'n-d-laptop', pct: 40 }],
  );
  assert.equal((await laptop()).updating, true);
  await assert.rejects(client.call('device.update', { device: 'd-laptop', request_id: 'du-5' }), (e: RpcError) => e.data?.gate === 'build');
  daemon.admin.clusterUpdate.back('n-d-laptop');
  assert.equal((await laptop()).updating, false);
  assert.deepEqual((await laptop()).blockers, []);
  assert.equal(((await client.call('node.status', {})) as { update: unknown }).update, null);
  await until(() => changes() >= before + 2, 'nodes.changed at the press and the end');
  await assert.rejects(client.call('device.update', { device: 'd-laptop', request_id: 'du-3' }), (e: RpcError) => e.data?.gate === 'build');
  await assert.rejects(client.call('device.update', { device: 'd-mini', request_id: 'du-4' }), (e: RpcError) => e.data?.gate === 'build');
  client.close();
});

test('a push GitHub refused the key for names who connects GitHub to clear it, and its row goes once they have', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'cluster3');
  githubOf(daemon).loginMs = 5;
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['nodes']);
  const push = async () =>
    (await client.call('node.status', {})).nodes.find((n) => n.id === 'n-d-air')?.blockers.find((b) => b.kind === 'push');
  assert.equal((await push())?.connect_github, daemon.admin.lentNodes(daemon.iso())[0]?.person);
  await client.call('github.connect', { machine: 'n-d-air', request_id: 'gp-1' });
  await until(() => seen.some((e) => e.type === 'nodes.changed'), 'nodes.changed');
  assert.equal(await push(), undefined);
  client.close();
});

test('devices.update_all says of each machine it updated whether it is the master, and its update shows until they come back', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  await client.start();
  const r = (await client.call('devices.update_all', {})) as { updated: { device: string; master: boolean }[] };
  assert.deepEqual(r.updated, [{ device: 'd-laptop', name: 'MacBook', master: false }]);
  const s = (await client.call('node.status', {})) as {
    update: { ended: boolean } | null;
    nodes: { device?: string; updating?: boolean }[];
  };
  assert.equal(s.update?.ended, false);
  assert.deepEqual(
    s.nodes.filter((n) => n.updating).map((n) => n.device),
    ['d-laptop'],
  );
  client.close();
});

test("the cluster's newest is a lent Mac app's release newer than the master's, and the master's row updates to it", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  await client.start();
  const { newest, nodes } = await client.call('node.status', {});
  assert.equal(newest, '0.44.0');
  assert.equal(nodes.find((n) => n.master)?.update_to, '0.44.0');
  client.close();
});

test('an offline machine has no agents and no load on its node.status row, and keeps its version', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'devices');
  await client.start();
  const { nodes } = await client.call('node.status', {});
  const row = (id: string) => {
    const { online, agents, cpu_pct, mem_pct, cores, ram_total, version } = nodes.find((n) => n.device === id)!;
    return { online, load: [agents, cpu_pct, mem_pct, cores, ram_total], version };
  };
  const mini = row('d-mini');
  assert.equal(mini.online, false);
  assert.deepEqual(mini.load, [null, null, null, null, null]);
  assert.ok(mini.version);
  assert.ok(row('d-laptop').load.every((v) => v !== null && v !== undefined));
  client.close();
});

test('a setting node.status shows and an agent field send nodes.changed', async () => {
  const { client } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['nodes']);
  const changes = () => seen.filter((e) => e.type === 'nodes.changed').length;
  await client.call('setting.set', { key: 'cluster_name', value: 'Home', request_id: 'np-1' });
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

test('an update of two Macs plays out from 0 to done, its pct never going back', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'update2');
  daemon.admin.clusterUpdate.playStepMs = 5;
  await client.start();
  await client.call('devices.update_all', {});
  const seen: { done: number; total: number; pct: number }[] = [];
  for (let i = 0; ; i++) {
    assert.ok(i < 400, 'the update did not end');
    const u = ((await client.call('node.status', {})) as { update: { done: number; total: number; pct: number } | null }).update;
    if (!u) break;
    seen.push({ done: u.done, total: u.total, pct: u.pct });
    await new Promise((r) => setTimeout(r, 2));
  }
  assert.deepEqual([seen[0].done, seen[0].total], [1, 3], 'the master counts as there from the press');
  assert.ok(seen[0].pct >= 33 && seen[0].pct < 50, 'it starts at the master and the first download');
  assert.ok(
    seen.some((u) => u.done === 2 && u.total === 3 && u.pct >= 66 && u.pct < 100),
    'one Mac back, the other downloading',
  );
  for (let i = 1; i < seen.length; i++) assert.ok(seen[i].pct >= seen[i - 1].pct, `pct went back: ${JSON.stringify(seen)}`);
  client.close();
});
