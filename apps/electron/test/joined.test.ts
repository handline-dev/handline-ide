import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { memoryPair, type Transport } from '@handline/client';
import { findMaster, joinedOf, ownConnection, ownOf, refusedBy, removedOf } from '#src/joined.ts';
import { protectedDir } from '#src/pair.ts';

const FP = 'ab'.repeat(32);

/** A runner's home and its stand-in user home: the credential it joined with, its node id and the doors its heartbeat listed. */
function runnerHome(credential: object | null, doors: object[] = []) {
  const user = fs.mkdtempSync(path.join(os.tmpdir(), 'runner-user-'));
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'runner-home-'));
  after(() => [user, home].forEach((d) => fs.rmSync(d, { recursive: true, force: true })));
  fs.writeFileSync(path.join(home, 'node_id'), 'self\n');
  fs.writeFileSync(path.join(home, 'master-doors.json'), JSON.stringify(doors));
  if (credential) {
    const dir = path.join(protectedDir(user, home), 'master');
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'credential'), JSON.stringify(credential));
  }
  return { user, home };
}

test('a home that joined no master is not a runner Mac', () => {
  const { user, home } = runnerHome(null);
  assert.equal(joinedOf(user, home), null);
});

test('a removal mark only supplies a time for a removal attributed by the master', () => {
  const { user, home } = runnerHome(null);
  const dir = path.join(protectedDir(user, home), 'master');
  fs.mkdirSync(dir, { recursive: true });
  const marker = path.join(dir, 'removed');
  const cluster = 'Blue Harbor';
  const at = 1_800_000_000;
  assert.equal(removedOf(user, home), null);
  fs.writeFileSync(marker, JSON.stringify({ cluster, at }));
  assert.deepEqual(removedOf(user, home), { cluster, kept: [] });
  fs.writeFileSync(marker, JSON.stringify({ cluster, by: 'Mina', at }));
  assert.deepEqual(removedOf(user, home), { cluster, kept: [], by: 'Mina', at });
});

test('a team joined over the relay is kept even without a direct master door', async () => {
  const { user, home } = runnerHome({ master: '', fp: '', token: 'hld_x', device: 'dev_1', keys: ['public-key'] });
  const joined = joinedOf(user, home)!;
  assert.equal(joined.master.host, '');
  assert.equal(await findMaster(joined), null);
  const master = await findMaster(joined, {
    relay: () => '127.0.0.1:7443',
    ask: async ({ urls, token }) => {
      assert.deepEqual(urls, ['ws://127.0.0.1:7443/rpc']);
      assert.equal(token, 'hld_x');
      return { url: urls[0], master: { node: 'main', number: 1 } };
    },
  });
  assert.equal(master?.host, '127.0.0.1:7443');
});

test("a master's Mac knows its own device's token, which the daemon keeps beside a join's credential; a runner keeps none", () => {
  const { user, home } = runnerHome(null);
  assert.equal(ownOf(user, home), null);
  const dir = path.join(protectedDir(user, home), 'master');
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, 'own'), JSON.stringify({ token: 'hld_own', device: 'dev_mac' }));
  assert.deepEqual(ownOf(user, home), { token: 'hld_own', device: 'dev_mac' });
});

test('a runner Mac knows the master it obeys, its number, and the owner’s other machines, less itself and doors it may not trust', () => {
  const { user, home } = runnerHome(
    { master: 'studio.tail1.ts.net:7443', fp: '', token: 'hld_x', device: 'dev_1', node: 'm1', number: 2 },
    [
      { node: 'm1', addr: 'studio.tail1.ts.net:7443', fp: '' },
      { node: 'self', addr: '127.0.0.1:7443', fp: '' },
      { node: 'm2', addr: '203.0.113.5:7443', fp: FP },
      { node: 'm3', addr: '203.0.113.6:7443', fp: '' }, // plain on the open network: not trusted
    ],
  );
  const j = joinedOf(user, home);
  assert.deepEqual(j, {
    master: { host: 'studio.tail1.ts.net:7443', fingerprint: null, token: 'hld_x', device: 'dev_1' },
    floor: { node: 'm1', number: 2 },
    doors: [
      { addr: 'studio.tail1.ts.net:7443', fp: '' },
      { addr: '203.0.113.5:7443', fp: FP },
    ],
  });
});

test('a runner Mac dials the first of the doors its daemon keeps for the master', () => {
  const { user, home } = runnerHome({ addrs: ['studio.tail1.ts.net:7443', '192.168.0.5:7443'], fp: '', token: 'hld_x', device: 'dev_1' });
  assert.equal(joinedOf(user, home)?.master.host, 'studio.tail1.ts.net:7443');
});

test('the master found is the highest that answers, asked with the device token and not below the number obeyed', async () => {
  const { user, home } = runnerHome(
    { master: 'studio.tail1.ts.net:7443', fp: '', token: 'hld_x', device: 'dev_1', node: 'm1', number: 2 },
    [{ node: 'm2', addr: '203.0.113.5:7443', fp: FP }],
  );
  const j = joinedOf(user, home)!;
  let asked: unknown[] = [];
  const m = await findMaster(j, {
    ask: async ({ urls, token, client, floor }) => {
      asked = [urls, token, client, floor];
      return { url: 'wss://203.0.113.5:7443/rpc', master: { node: 'm2', number: 3 } };
    },
  });
  assert.deepEqual(asked, [
    ['ws://studio.tail1.ts.net:7443/rpc', 'wss://203.0.113.5:7443/rpc'],
    'hld_x',
    'electron',
    { node: 'm1', number: 2 },
  ]);
  assert.deepEqual(m, { host: '203.0.113.5:7443', fingerprint: FP, token: 'hld_x', device: 'dev_1' });
  assert.equal(await findMaster(j, { ask: async () => null }), null);
});

test('the relay door is asked only once no direct door answered, with the same token and floor', async () => {
  const { user, home } = runnerHome({ master: 'studio.tail1.ts.net:7443', fp: '', token: 'hld_x', device: 'dev_1', node: 'm1', number: 2 });
  const j = joinedOf(user, home)!;
  const relay = '127.0.0.1:7443';
  const asked: unknown[] = [];
  const answering = (...up: string[]) => ({
    relay: () => relay,
    ask: async ({ urls, token, floor }: { urls: string[]; token: string | undefined; floor?: unknown }) => {
      asked.push([urls, token, floor]);
      const url = urls.find((u) => up.includes(u));
      return url ? { url, master: { node: 'm1', number: 2 } } : null;
    },
  });
  const direct = 'ws://studio.tail1.ts.net:7443/rpc';
  const door = `ws://${relay}/rpc`;
  assert.equal((await findMaster(j, answering(direct, door)))?.host, 'studio.tail1.ts.net:7443');
  assert.deepEqual(asked, [[[direct], 'hld_x', { node: 'm1', number: 2 }]]);
  asked.length = 0;
  assert.deepEqual(await findMaster(j, answering(door)), { host: relay, fingerprint: null, token: 'hld_x', device: 'dev_1' });
  assert.deepEqual(asked[1], [[door], 'hld_x', { node: 'm1', number: 2 }]);
  assert.equal(await findMaster(j, answering()), null);
});

test("the shell's own connection is this Mac's daemon with the founder's key, and the master it obeys once it is a runner", async () => {
  const local = { kind: 'local' } as unknown as Transport;
  const remote = { kind: 'remote' } as unknown as Transport;
  const asked: unknown[] = [];
  const own = (h: { user: string; home: string }) =>
    ownConnection({
      userHome: h.user,
      home: h.home,
      local: async () => local,
      key: () => 'founder-key',
      founder: true,
      relay: () => null,
      remote: (j) => async () => {
        asked.push(j.master.host);
        return remote;
      },
    });
  const master = runnerHome(null);
  const c = own(master);
  assert.equal(await c.connect(), local);
  assert.equal(c.key(), 'founder-key');
  assert.equal(c.token(), undefined);
  assert.equal(c.founder(), true);
  const runner = runnerHome({ master: 'studio.tail1.ts.net:7443', fp: '', token: 'hld_x', device: 'dev_1', node: 'm1', number: 2 });
  const r = own(runner);
  assert.equal(await r.connect(), remote);
  assert.deepEqual(asked, ['studio.tail1.ts.net:7443']);
  assert.equal(r.key(), null);
  assert.equal(r.token(), 'hld_x');
  assert.equal(r.founder(), false, 'a remote master takes this Mac as its device person, who may be no owner');
});

test('a master refuses this Mac only when it says its device is not paired', async () => {
  const { user, home } = runnerHome({ master: 'studio.tail1.ts.net:7443', fp: '', token: 'hld_x', device: 'dev_1' });
  const j = joinedOf(user, home)!;
  const answering = (error: object) => async () => {
    const [client, server] = memoryPair();
    server.onmessage = (line) => server.send(JSON.stringify({ jsonrpc: '2.0', id: (JSON.parse(line) as { id: number }).id, error }));
    return client;
  };
  const refusal = (gate: string) => ({ code: -32000, message: 'no', data: { gate } });
  assert.equal(await refusedBy(j, { dial: answering(refusal('unpaired')) }), true);
  assert.equal(await refusedBy(j, { dial: answering(refusal('bad_request')) }), false);
  assert.equal(await refusedBy(j, { dial: () => Promise.reject(new Error('no route')) }), false);
  assert.equal(await refusedBy({ ...j, master: { ...j.master, host: '' } }), false);
});

test('every address the master is kept at is tried, and the one that answered leads from then on', async () => {
  const addrs = ['192.168.0.5:7443', 'studio.local:7443'];
  const kept = ['192.168.0.5:7443', 'Studio.local:7443'];
  const { user, home } = runnerHome({ addrs: kept, fp: FP, token: 'hld_many', device: 'dev_1' });
  const joined = joinedOf(user, home)!;
  assert.equal(joined.master.host, addrs[0]);
  assert.deepEqual(joined.doors, [{ addr: addrs[1], fp: FP }]);
  await findMaster(joined, {
    ask: async ({ urls }) => {
      assert.deepEqual(
        urls,
        addrs.map((a) => `wss://${a}/rpc`),
      );
      return { url: urls[1], master: { node: 'main', number: 1 } };
    },
  });
  assert.equal(joinedOf(user, home)!.master.host, addrs[1]);
});
