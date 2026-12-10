import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { memoryPair, type Transport } from '@handline/client';
import { deviceTokenFile, ensureToken, founderKeyFile, NoFounderKey, pairSelf, stillPaired, TokenFile } from '#src/pair.ts';

/** A daemon's local socket: founder hello with the right key, device.pair, device.redeem, devices.list. */
function daemon(key: string) {
  const seen: string[] = [];
  const devices: string[] = [];
  let n = 0;
  const open = async (): Promise<Transport> => {
    const [client, server] = memoryPair();
    let founder = false;
    server.onmessage = (m) => {
      const { id, method, params } = JSON.parse(m);
      seen.push(method);
      const ok = (result: unknown) => server.send(JSON.stringify({ jsonrpc: '2.0', id, result }));
      const no = (reason: string) => server.send(JSON.stringify({ jsonrpc: '2.0', id, error: { message: 'refused', data: { reason } } }));
      if (method === 'hello') {
        founder = params.key === key;
        return founder ? ok({ role: 'owner' }) : no('bad key');
      }
      if (method === 'device.pair')
        return founder ? ok({ code: 'C0DE', uri: 'handline://pair?host=h&code=C0DE', expires_at: '2026-01-01T00:00:00Z' }) : no('role');
      if (method === 'device.redeem') {
        if (devices.includes(params.replaces)) devices.splice(devices.indexOf(params.replaces), 1);
        if (params.code !== 'C0DE') return no('pairing code');
        devices.push(`d${++n}`);
        return ok({ token: `tok${n}`, device: `d${n}` });
      }
      if (method === 'devices.list') return founder ? ok({ devices: devices.map((id) => ({ id })) }) : no('role');
      no('unknown');
    };
    return client;
  };
  return { open, seen, devices };
}

test('the key file is where the daemon keeps it, one folder per home', () => {
  assert.equal(founderKeyFile('/Users/a', '/Users/a/.handline'), '/Users/a/.config/handline/protected/-Users-a--handline/founder-keys/key'); // local-ref-ok
});

test('the device token is kept beside the founder key, in the folder agent sessions may not read, one per data folder', () => {
  const app = deviceTokenFile('/u/a', '/u/a/.handline', '/u/a/data');
  assert.match(app, /^\/u\/a\/\.config\/handline\/protected\/-u-a--handline\/founder-keys\/device-[0-9a-f]{12}$/);
  assert.equal(deviceTokenFile('/u/a', '/u/a/.handline', '/u/a/data'), app);
  assert.notEqual(deviceTokenFile('/u/a', '/u/a/.handline', '/u/a/dev-data'), app);
});

test('a fresh pairing writes the token only to the protected store, and a restart reuses it', async (t) => {
  const user = fs.mkdtempSync(path.join(os.tmpdir(), 'pair-'));
  t.after(() => fs.rmSync(user, { recursive: true, force: true }));
  const old = path.join(user, 'userData', 'device.json');
  const g = daemon('K');
  const d = { readKey: () => 'K', open: g.open, name: 'x' };
  const start = () => {
    const file = new TokenFile(deviceTokenFile(user, path.join(user, '.handline'), path.dirname(old)));
    file.adopt(old);
    return ensureToken({ d, file, wait: async () => undefined });
  };
  assert.equal(await start(), 'tok1');
  assert.equal(fs.existsSync(old), false);
  const kept = deviceTokenFile(user, path.join(user, '.handline'), path.dirname(old));
  assert.deepEqual(fs.readdirSync(path.dirname(kept)), [path.basename(kept)]);
  assert.equal(fs.statSync(kept).mode & 0o777, 0o600);
  assert.equal(await start(), 'tok1');
  assert.equal(g.devices.length, 1);
});

test('a token an older app kept in its data folder is moved to the protected store once and its file deleted', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'pair-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const old = path.join(dir, 'device.json');
  new TokenFile(old).write({ token: 'tok1', device: 'd1' });
  const file = new TokenFile(path.join(dir, 'store', 'device'));
  file.adopt(old);
  assert.deepEqual(file.read(), { token: 'tok1', device: 'd1' });
  assert.equal(fs.existsSync(old), false);
  new TokenFile(old).write({ token: 'stale', device: 'd0' });
  file.adopt(old);
  assert.deepEqual(file.read(), { token: 'tok1', device: 'd1' }, 'a token kept in the store is not replaced by a leftover');
  assert.equal(fs.existsSync(old), false);
});

test('pairSelf proves the key, asks for a code and trades it for a token; no key file is its own error', async () => {
  const g = daemon('K');
  const k = await pairSelf({ readKey: () => 'K', open: g.open, name: 'x' });
  assert.deepEqual(k, { token: 'tok1', device: 'd1' });
  assert.deepEqual(g.seen, ['hello', 'device.pair', 'device.redeem']);
  await assert.rejects(pairSelf({ readKey: () => null, open: g.open, name: 'x' }), NoFounderKey);
  await assert.rejects(pairSelf({ readKey: () => 'wrong', open: g.open, name: 'x' }), /bad key/);
});

test('a kept token is reused while the daemon lists its device, and replaced when it was revoked', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'pair-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = new TokenFile(path.join(dir, 'sub', 'device.json'));
  const g = daemon('K');
  const d = { readKey: () => 'K', open: g.open, name: 'x' };
  const wait = async () => undefined;
  assert.equal(await ensureToken({ d, file, wait }), 'tok1');
  assert.equal(await ensureToken({ d, file, wait }), 'tok1');
  assert.equal(g.devices.length, 1);
  assert.equal(fs.statSync(file['file']).mode & 0o777, 0o600);
  g.devices.length = 0; // revoked
  assert.equal(await stillPaired(d, 'd1'), false);
  assert.equal(await ensureToken({ d, file, wait }), 'tok2');
  assert.deepEqual(file.read(), { token: 'tok2', device: 'd2', memoryOnly: true });
});

test('a token a page may have written to its storage is replaced once, its device gone, though the daemon still lists it', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'pair-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = new TokenFile(path.join(dir, 'device'));
  file.write({ token: 'old', device: 'd0' });
  const g = daemon('K');
  g.devices.push('d0');
  const start = () => ensureToken({ d: { readKey: () => 'K', open: g.open, name: 'x' }, file, wait: async () => undefined });
  assert.equal(await start(), 'tok1');
  assert.deepEqual(g.devices, ['d1']);
  assert.equal(await start(), 'tok1');
});

test('it waits for the daemon to make its key, then pairs; with no key at all it gives up', async (t) => {
  const g = daemon('K');
  let reads = 0;
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'pair-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = new TokenFile(path.join(dir, 'device.json'));
  const d = { readKey: () => (++reads > 3 ? 'K' : null), open: g.open, name: 'x' };
  assert.equal(await ensureToken({ d, file, wait: async () => undefined }), 'tok1');
  await assert.rejects(
    ensureToken({
      d: { ...d, readKey: () => null },
      file: new TokenFile(path.join(os.tmpdir(), `none-${Date.now()}.json`)),
      wait: async () => undefined,
      tries: 3,
    }),
    NoFounderKey,
  );
});
