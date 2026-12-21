import { test } from 'node:test';
import assert from 'node:assert/strict';
import { memoryPair, redeemPairing, type Event, type RpcError } from '@handline/client';
import type { FakeDaemon } from '#src/daemon.ts';
import { setup, until } from '#src/helpers.ts';
import { EMAIL } from '#src/signin.ts';
import { createHash } from 'node:crypto';

test('device.pair names the address it is given, with that door scheme and fingerprint; one not listed is refused', async () => {
  const { client } = setup();
  await client.start();
  const pick = await client.call('device.pair', { request_id: 'p1' });
  assert.match(pick.web_link, /^https:\/\/mac\.tail1\.ts\.net:7443\/#pair=/);
  const wifi = await client.call('device.pair', { host: '192.168.1.20', request_id: 'p2' });
  assert.match(wifi.web_link, new RegExp(`^https://192\\.168\\.1\\.20:7443/#pair=${wifi.code}&fp=${wifi.fingerprint}$`));
  assert.ok(wifi.fingerprint);
  const local = await client.call('device.pair', { host: 'mac.local', request_id: 'p3' }); // not listening yet: the pair opens its door
  assert.match(local.web_link, /^https:\/\/mac\.local:7443\//);
  await assert.rejects(client.call('device.pair', { host: '10.9.9.9', request_id: 'p4' }), (e: RpcError) => e.data?.gate === 'network');
});

test('device.pair gives the code the life ttl_s asks, 1 to 600 seconds, 300 when absent, as the daemon does', async () => {
  const at = Date.parse('2026-11-01T09:00:00Z');
  const { client } = setup({ daemon: { now: () => new Date(at) } });
  await client.start();
  assert.equal((await client.call('device.pair', { request_id: 't1' })).expires_in_s, 300);
  for (const ttl of [1, 120, 600]) {
    const c = await client.call('device.pair', { ttl_s: ttl, request_id: `t${ttl}` });
    assert.deepEqual([c.expires_in_s, Date.parse(c.expires_at) - at], [ttl, ttl * 1000]);
  }
  for (const ttl of [0, 601, 1.5, '120', null]) {
    await assert.rejects(
      client.call('device.pair', { ttl_s: ttl as number, request_id: `bad-${String(ttl)}` }),
      (e: RpcError) => e.code === 'bad_request' && e.data?.field === 'ttl_s',
    );
  }
});

const through = (daemon: FakeDaemon, door: string) => async () => {
  const [a, b] = memoryPair();
  daemon.acceptNetwork(b, door);
  return a;
};

test('device.redeem returns the node and its person’s login owner only for machines', async (t) => {
  const { daemon, client } = setup();
  t.after(() => {
    client.close();
    daemon.stop();
  });
  await client.start();
  const redeem = async (kind: string, node?: string) => {
    const { code } = await client.call('device.pair', { request_id: kind });
    const raw = await through(daemon, '100.101.1.2')();
    try {
      return await new Promise<{ result: Record<string, unknown> }>((resolve) => {
        raw.onmessage = (message) => resolve(JSON.parse(message));
        raw.send(
          JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'device.redeem', params: { code, name: kind, kind, node, request_id: kind } }),
        );
      });
    } finally {
      raw.close();
    }
  };

  const unknown = (await redeem('server', 'n-server')).result;
  assert.equal(unknown.node, 'n-server');
  assert.equal(unknown.login_owner, '');

  await client.call('signin.start', { code: 'fake-browser-code', request_id: 'signin' });
  const known = (await redeem('mac', 'n-mac')).result;
  assert.equal(known.node, 'n-mac');
  assert.equal(known.login_owner, createHash('sha256').update(EMAIL).digest('hex'));

  for (const kind of ['web', 'ios']) {
    const ordinary = (await redeem(kind)).result;
    assert.equal(ordinary.node, null);
    assert.equal(Object.hasOwn(ordinary, 'login_owner'), false);
    assert.match(String(ordinary.token), /^hld_/);
    assert.match(String(ordinary.device), /^dev_/);
  }
});

test('a door listens only while a live code or a device paired through it names its host, Tailscale IP and name together', async () => {
  let at = Date.parse('2026-11-01T09:00:00Z');
  const { daemon, client } = setup({ daemon: { now: () => new Date(at) } });
  await client.start();
  const listening = async () =>
    ((await client.call('connection.addresses', {})).addresses as { host: string; listening: boolean }[])
      .filter((a) => a.listening)
      .map((a) => a.host);
  assert.deepEqual(await listening(), []);
  await client.call('device.pair', { request_id: 'l1' });
  assert.deepEqual(await listening(), ['100.101.1.2', 'mac.tail1.ts.net']);
  const wifi = await client.call('device.pair', { host: '192.168.1.20', request_id: 'l2' });
  assert.deepEqual(await listening(), ['192.168.1.20', '100.101.1.2', 'mac.tail1.ts.net']);
  const { device } = await redeemPairing({ connect: through(daemon, '192.168.1.20'), code: wifi.code, deviceName: 'laptop' });
  at += 301_000; // both codes expired: the device paired on Wi-Fi keeps its door
  assert.deepEqual(await listening(), ['192.168.1.20']);
  await client.call('device.revoke', { device, request_id: 'l3' });
  assert.deepEqual(await listening(), []);
});

test('a code redeems only through the door it was made for, and device.paired names its pairing', async () => {
  const { daemon, client } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['devices']);
  const wifi = await client.call('device.pair', { host: '192.168.1.20', request_id: 'r1' });
  await assert.rejects(
    redeemPairing({ connect: through(daemon, '100.101.1.2'), code: wifi.code, deviceName: 'phone' }),
    (e: RpcError) => e.gate === 'pairing_code',
  );
  const local = await client.call('device.pair', { host: 'mac.local', request_id: 'r2' }); // mac.local rides on the Wi-Fi IP
  const { device } = await redeemPairing({ connect: through(daemon, '192.168.1.20'), code: local.code, deviceName: 'laptop' });
  await redeemPairing({ connect: through(daemon, '192.168.1.20'), code: wifi.code, deviceName: 'tablet' }); // the refusal left the code live
  await until(() => seen.filter((e) => e.type === 'device.paired').length === 2, 'device.paired');
  const paired = seen.find((e) => e.type === 'device.paired' && e.data.id === device)!.data as {
    id: string;
    name: string;
    pairing: string;
  };
  assert.deepEqual([paired.id, paired.name, paired.pairing], [device, 'laptop', local.pairing]);
  assert.ok((await client.call('devices.list', {})).devices.some((d) => d.id === device));
  const ts = await client.call('device.pair', { request_id: 'r3' }); // the pick's door is a network connection's by default
  const [a, b] = memoryPair();
  daemon.acceptNetwork(b);
  await redeemPairing({ connect: async () => a, code: ts.code, deviceName: 'watch' });
});

test('an expired code is refused; a door-bound code redeems over the local socket; a revoked token says hello no more', async () => {
  let at = Date.parse('2026-11-01T09:00:00Z');
  const { daemon, client } = setup({ daemon: { now: () => new Date(at) } });
  await client.start();
  const old = await client.call('device.pair', { host: '192.168.1.20', request_id: 'e1' });
  at += 301_000;
  await assert.rejects(
    redeemPairing({ connect: through(daemon, '192.168.1.20'), code: old.code, deviceName: 'late' }),
    (e: RpcError) => e.gate === 'pairing_code',
  );
  const wifi = await client.call('device.pair', { host: '192.168.1.20', request_id: 'e2' });
  const local = async () => {
    const [a, b] = memoryPair();
    daemon.accept(b);
    return a;
  };
  const { token, device } = await redeemPairing({ connect: local, code: wifi.code, deviceName: 'desk' });
  assert.ok(daemon.pairing.knows(token));
  await client.call('device.revoke', { device, request_id: 'e3' });
  assert.equal(daemon.pairing.knows(token), false);
});

test('with network_addresses set its hosts and the pick listen, whatever is in demand, and a host it leaves out is refused', async () => {
  const { client } = setup();
  await client.start();
  const listening = async () =>
    ((await client.call('connection.addresses', {})).addresses as { host: string; listening: boolean }[])
      .filter((a) => a.listening)
      .map((a) => a.host);
  await client.call('setting.set', { key: 'network_addresses', value: ['mac.local'], request_id: 's1' });
  assert.deepEqual(await listening(), ['mac.tail1.ts.net', 'mac.local']);
  await assert.rejects(client.call('device.pair', { host: '192.168.1.20', request_id: 's2' }), (e: RpcError) => e.data?.gate === 'network');
  await client.call('device.pair', { host: 'mac.local', request_id: 's3' });
  await client.call('setting.set', { key: 'network_addresses', value: [], request_id: 's4' });
  assert.deepEqual(await listening(), []);
});

test('connection.addresses names the Wi-Fi address as wifi and leaves the medium null on every other kind', async () => {
  const { client } = setup();
  await client.start();
  const media = (await client.call('connection.addresses', {})).addresses.map((a) => [a.host, a.medium]);
  assert.deepEqual(media, [
    ['192.168.1.20', 'wifi'],
    ['100.101.1.2', null],
    ['mac.tail1.ts.net', null],
    ['mac.local', null],
  ]);
  client.close();
});
