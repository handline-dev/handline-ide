import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Event, type Node, type RpcError } from '@handline/client';
import { applySeeds } from '#src/seeds.ts';
import { githubOf } from '#src/modules.ts';
import { second, setup, until } from '#src/helpers.ts';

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
  daemon.admin.lend({ id: 'd-old', name: 'Old MacBook', kind: 'mac', on: true, lent: { version: '0.41.0' } });
  daemon.spaces.putOn('handline', 'n-d-old');
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['nodes']);
  const laptop = async () => {
    const r = (await client.call('node.status', {})) as {
      nodes: { device?: string | null; version?: string; blockers: { detail?: string }[]; updating: unknown }[];
    };
    return r.nodes.find((n) => n.device === 'd-old')!;
  };
  assert.match(
    (await laptop()).blockers[0]?.detail ?? '',
    /^Runs Handline 0\.41\.0, too old for this main computer: update it to take work$/,
  );
  await client.call('setting.set', { key: 'cluster_name', value: 'Home', request_id: 'du-1' });
  await until(() => seen.some((e) => e.type === 'nodes.changed'), 'nodes.changed');
  const changes = () => seen.filter((e) => e.type === 'nodes.changed').length;
  const before = changes();
  assert.equal((await laptop()).updating, null);
  await client.call('device.update', { device: 'd-old', request_id: 'du-2' });
  assert.deepEqual((await laptop()).updating, { phase: 'preparing' });
  await assert.rejects(client.call('device.update', { device: 'd-old', request_id: 'du-5' }), (e: RpcError) => e.data?.gate === 'build');
  daemon.admin.nodeUpdate.back('n-d-old');
  assert.deepEqual((await laptop()).blockers, []);
  assert.equal((await laptop()).updating, null);
  await until(() => changes() >= before + 1, 'nodes.changed once it runs the build');
  await assert.rejects(client.call('device.update', { device: 'd-old', request_id: 'du-3' }), (e: RpcError) => e.data?.gate === 'build');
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

test('the Devices demo offers the newest release to the main computer before its online followers', async (t) => {
  const { daemon, client } = setup();
  t.after(() => client.close());
  applySeeds(daemon, 'devices');
  await client.start();
  const { newest, nodes } = await client.call('node.status', {});
  assert.equal(newest, '0.44.0');
  const main = nodes.find((n) => n.master)!;
  assert.equal(main.update_to, newest);
  const followers = nodes.filter((node) => !node.master && node.online);
  assert.ok(followers.some((node) => node.device === 'd-laptop'));
  for (const follower of followers) {
    assert.equal(follower.version, main.version, follower.name);
    assert.equal(follower.update_to, null, follower.name);
  }
  t.mock.timers.enable({ apis: ['setTimeout'] });
  await client.call('device.update', { device: main.device!, request_id: 'update-main' });
  const progress = await client.call('node.status', {});
  assert.deepEqual(
    progress.nodes.filter((node) => node.updating).map((node) => node.device),
    [main.device],
  );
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

test("devices.list says what the owner may do on each device, and device.rename refuses another person's", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'sharing');
  await client.start();
  const r = (await client.call('devices.list', {})) as { devices: { id: string; master?: boolean; may?: string[] }[] };
  assert.deepEqual(r.devices.find((d) => d.master)!.may, ['update', 'switch', 'rename']);
  assert.deepEqual(r.devices.find((d) => d.id === 'd-share-mina')!.may, ['remove']);
  await assert.rejects(
    client.call('device.rename', { device: 'd-share-mina', name: 'Mine', request_id: 'dr-4' }),
    (e: RpcError) => e.data?.gate === 'person',
  );
  client.close();
});

test("the main computer's update goes in steps, then the owner's online Macs follow and the offline one waits", async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, 'owner-update');
  daemon.admin.nodeUpdate.restartMs = 50;
  await client.start();
  const nodes = async () => ((await client.call('node.status', {})) as { nodes: Node[] }).nodes;
  const at = async (device: string) => (await nodes()).find((n) => n.device === device)!;
  assert.equal(client.hello?.role, 'owner');
  assert.equal(client.hello?.caller.device, 'd-pro');
  assert.equal((await at('d-pro')).name, 'MacBook Pro');
  assert.equal((await at('d-pro')).master, false);
  assert.equal((await at('d-studio')).online, false);
  assert.equal((await at('d-master')).update_to, '0.44.0');
  await client.call('device.update', { device: 'd-master', request_id: 'ou-1' });
  assert.equal((await at('d-master')).updating?.phase, 'downloading');
  for (let i = 0; i < 100 && (await at('d-pro')).version !== '0.44.0'; i++) await new Promise((r) => setTimeout(r, 10));
  assert.equal((await at('d-master')).version, '0.44.0');
  assert.equal((await at('d-pro')).version, '0.44.0');
  for (let i = 0; i < 100 && (await at('d-air')).version !== '0.44.0'; i++) await new Promise((r) => setTimeout(r, 10));
  assert.equal((await at('d-air')).version, '0.44.0');
  assert.equal((await at('d-studio')).update_to, '0.44.0');
  await assert.rejects(client.call('device.update', { device: 'd-master', request_id: 'ou-2' }), (e: RpcError) => e.data?.gate === 'build');
  client.close();
});

test('the master keeps its update held when the app disconnects and clears it when the app reports it stopped', async (t) => {
  const { daemon, client, net } = setup();
  const app = second(daemon, net, { client: 'electron' });
  t.after(() => {
    app.close();
    client.close();
  });
  applySeeds(daemon, 'owner-update');
  await Promise.all([client.start(), app.start()]);
  let changes = 0;
  client.onEvent((event) => {
    if (event.type === 'nodes.changed') changes++;
  });
  await client.subscribe(['nodes']);
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const master = async () => (await client.call('node.status', {})).nodes.find((node) => node.master)!;
  const { version } = await master();
  assert.ok(version);
  await app.call('app.state', { version });
  await client.call('device.update', { device: 'd-master', request_id: 'app-update' });
  await app.call('app.state', { version });
  assert.ok((await master()).updating);
  assert.equal(changes, 1);
  const update = { phase: 'downloading', fraction: 0.25 } as const;
  await app.call('app.state', { version, update });
  assert.deepEqual((await master()).updating, update);
  assert.equal(changes, 2);
  await app.call('app.state', { version });
  const stopped = await master();
  assert.equal(stopped.updating, null);
  assert.equal(stopped.version, version);
  assert.equal(stopped.update_to, '0.44.0');
  assert.equal(changes, 3);

  await client.call('device.update', { device: 'd-master', request_id: 'app-update-retry' });
  await app.call('app.state', { version, update });
  app.close();
  assert.deepEqual((await master()).updating, { phase: 'preparing' });
  assert.equal(changes, 6);
  for (let elapsed = 0; elapsed < daemon.admin.nodeUpdate.restartMs; elapsed += 100) t.mock.timers.tick(100);
  const quiet = await master();
  assert.deepEqual(quiet.updating, { phase: 'preparing' });
  assert.equal(quiet.version, version);

  const reopened = second(daemon, net, { client: 'electron' });
  t.after(() => reopened.close());
  await reopened.start();
  await reopened.call('app.state', { version });
  assert.equal((await master()).updating, null);
  assert.equal(changes, 7);
});

test("only a device's own person updates it, and the press reaches that person's other machines alone", async (t) => {
  const { daemon, client, net } = setup();
  const member = second(daemon, net, { role: 'member', person: 'p2' });
  const owner = second(daemon, net, { role: 'owner', person: 'p3' });
  t.after(() => [client, member, owner].forEach((c) => c.close()));
  const old = { kind: 'mac' as const, on: true, lent: { version: '0.41.0' } };
  daemon.admin.lend({ ...old, id: 'd-theirs', name: 'Theirs', person: 'p2' });
  daemon.admin.lend({ ...old, id: 'd-theirs-too', name: 'Theirs too', person: 'p2' });
  daemon.admin.lend({ ...old, id: 'd-mine', name: 'Mine' });
  await Promise.all([client.start(), member.start(), owner.start()]);
  const refusedFor = (gate: string) => (e: RpcError) => e.data?.gate === gate;
  await assert.rejects(client.call('device.update', { device: 'd-theirs', request_id: 'dp-1' }), refusedFor('person'));
  await assert.rejects(owner.call('device.update', { device: 'd-master', request_id: 'dp-2' }), refusedFor('person'));
  await assert.rejects(member.call('device.update', { device: 'd-mine', request_id: 'dp-3' }), refusedFor('person'));
  await member.call('device.update', { device: 'd-theirs', request_id: 'dp-4' });
  const { nodes } = (await client.call('node.status', {})) as { nodes: Node[] };
  const updating = (device: string) => !!nodes.find((n) => n.device === device)?.updating;
  assert.deepEqual(['d-theirs', 'd-theirs-too', 'd-mine'].map(updating), [true, true, false]);
});
