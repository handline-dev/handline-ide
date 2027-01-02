import { test } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import { createWebSocketStream, WebSocketServer } from 'ws';
import { connectPort, listenSocks } from '#src/port-socks.ts';
import { openPort, openRunning } from '#src/port-tunnel.ts';
import { doorOf, machineDeps } from '#src/web-doors.ts';
import { OWN, PARTITION, partitionOf, proxyOf, WebMachines, type MachineDeps } from '#src/web-machines.ts';
import type { Joined } from '#src/joined.ts';

function machines(self: Record<string, string>) {
  const proxies: Record<string, unknown> = {};
  const cleared: string[] = [];
  const closed: number[] = [];
  let next = 9000;
  const d: MachineDeps = {
    self: (c) => self[c] ?? '',
    dial: () => Promise.reject(new Error('unused')),
    dialRunning: () => Promise.reject(new Error('unused')),
    listen: async () => {
      const port = next++;
      return { port, close: () => closed.push(port) };
    },
    session: (p) => ({
      setProxy: async (c) => void (proxies[p] = c),
      clearStorageData: async () => void cleared.push(p),
    }),
  };
  return { m: new WebMachines(d), proxies, cleared, closed };
}

test('a page on this Mac loads in its own session; one on another machine in that machine’s, readied with its proxy', async () => {
  const { m, proxies } = machines({ [OWN]: 'mini', c1: 'air' });
  assert.equal(await m.route(OWN, 'mini'), PARTITION);
  assert.equal(await m.route('c1', 'air'), PARTITION);
  assert.equal(await m.route('c1', ''), PARTITION);
  const p = await m.route('c1', 'mini');
  assert.equal(p, partitionOf('c1', 'mini'));
  assert.notEqual(partitionOf(OWN, 'mini'), p);
  assert.deepEqual(proxies[p], proxyOf(9000));
  assert.equal(await m.route('c1', 'mini'), p, 'readied once');
  assert.ok(m.attachable(PARTITION) && m.attachable(p));
  assert.ok(!m.attachable(partitionOf('c1', 'other')));
});

test('recorded listeners use their own tunnel even on this Mac and cannot dial another port', async () => {
  const target = { id: 'mini/123.456', address: '0.0.0.0', port: 8080 };
  let dial: (port: number) => Promise<unknown> = () => Promise.reject(new Error('not ready'));
  const calls: unknown[] = [];
  const m = new WebMachines({
    self: () => 'mini',
    dial: () => Promise.reject(new Error('ordinary port used')),
    dialRunning: async (cluster, running) => {
      calls.push({ cluster, running });
      return new net.Socket();
    },
    listen: async (open) => {
      dial = open;
      return { port: 9000, close: () => undefined };
    },
    session: () => ({ setProxy: async () => undefined, clearStorageData: async () => undefined }),
  });
  const partition = await m.route('', 'mini', target);
  assert.notEqual(partition, PARTITION);
  assert.ok(m.attachable(partition));
  await assert.rejects(dial(8081));
  const socket = (await dial(8080)) as net.Socket;
  socket.destroy();
  assert.deepEqual(calls, [{ cluster: '', running: target }]);
  assert.notEqual(await m.route('', 'mini', { ...target, id: 'mini/999.456' }), partition);
});

test('the recorded listener door receives the exact row, address and owner token', async () => {
  const server = http.createServer();
  const sockets = new WebSocketServer({ noServer: true });
  let received = '';
  server.on('upgrade', (req, socket, head) => {
    received = `${req.headers.authorization} ${req.url}`;
    sockets.handleUpgrade(req, socket, head, (ws) => ws.close());
  });
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
  const host = `127.0.0.1:${(server.address() as net.AddressInfo).port}`;
  const stream = await openRunning({ host, fp: '', token: 'owner' }, { id: 'node/123.456', address: '::', port: 8080 });
  assert.equal(received, 'Bearer owner /running?id=node%2F123.456&address=%3A%3A&port=8080');
  stream.destroy();
  sockets.close();
  server.close();
});

test('a machine whose pages are refused as same network only says so until a connection opens', async () => {
  const answers = [new Error('403: same network only'), new Error('503: mini is offline'), new Error('409: same network only'), null];
  let dial: (port: number) => Promise<unknown> = () => Promise.resolve();
  const m = new WebMachines({
    self: () => '',
    dial: async () => {
      const e = answers.shift();
      if (e) throw e;
      return new net.Socket();
    },
    dialRunning: () => Promise.reject(new Error('unused')),
    listen: async (d) => {
      dial = d;
      return { port: 9000, close: () => undefined };
    },
    session: () => ({ setProxy: async () => undefined, clearStorageData: async () => undefined }),
  });
  await m.route('c1', 'mini');
  const said: boolean[] = [];
  while (answers.length) {
    await dial(80).catch(() => undefined);
    said.push(m.sameNetworkOnly('c1', 'mini'));
  }
  assert.deepEqual(said, [true, false, true, false]);
});

test('a recorded listener reports its own network refusal independently of other sessions', async () => {
  const target = { id: 'mini/123.456', address: '127.0.0.1', port: 8080 };
  const other = { ...target, id: 'mini/789.456' };
  const dials: ((port: number) => Promise<unknown>)[] = [];
  let refuse = true;
  const m = new WebMachines({
    self: () => '',
    dial: () => Promise.reject(new Error('unused')),
    dialRunning: async () => {
      if (refuse) throw new Error('403: same network only');
      return new net.Socket();
    },
    listen: async (dial) => {
      dials.push(dial);
      return { port: 9000 + dials.length, close: () => undefined };
    },
    session: () => ({ setProxy: async () => undefined, clearStorageData: async () => undefined }),
  });
  await m.route('c1', 'mini', target);
  await m.route('c1', 'mini', other);
  await assert.rejects(dials[0](8080));
  assert.equal(m.sameNetworkOnly('c1', 'mini', target), true);
  assert.equal(m.sameNetworkOnly('c1', 'mini', other), false);
  assert.equal(m.sameNetworkOnly('c1', 'mini'), false);
  refuse = false;
  const socket = (await dials[0](8080)) as net.Socket;
  socket.destroy();
  assert.equal(m.sameNetworkOnly('c1', 'mini', target), false);
});

test('the proxy sends only loopback addresses through the forwarder', () => {
  assert.deepEqual(proxyOf(5), { mode: 'fixed_servers', proxyRules: 'socks5://127.0.0.1:5', proxyBypassRules: '*;<-loopback>' });
});

test('a left cluster’s machines close their forwarders and clear their storage; the own cluster’s stay', async () => {
  const { m, cleared, closed } = machines({});
  const a = await m.route('c1', 'n');
  const own = await m.route(OWN, 'n');
  m.keep(new Set());
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(cleared, [a]);
  assert.deepEqual(closed, [9000]);
  assert.ok(!m.attachable(a) && m.attachable(own));
});

test('a CONNECT names its port by IPv4, IPv6 or name; anything else is refused', () => {
  const v4 = Buffer.from([5, 1, 0, 1, 127, 0, 0, 1, 0x1f, 0x90]);
  assert.equal(connectPort(v4), 8080);
  assert.equal(connectPort(v4.subarray(0, 8)), null);
  const name = Buffer.concat([Buffer.from([5, 1, 0, 3, 9]), Buffer.from('localhost'), Buffer.from([0, 80])]);
  assert.equal(connectPort(name), 80);
  assert.equal(connectPort(Buffer.from([5, 2, 0, 1, 0, 0, 0, 0, 0, 0])), -1);
});

/** A stand-in master door: /port opens `target` for the token `ok`, refusing anything else with a status. */
async function door() {
  const wss = new WebSocketServer({ noServer: true });
  const server = http.createServer();
  server.on('upgrade', (req, sock, head) => {
    const u = new URL(req.url ?? '', 'http://x');
    if (req.headers.authorization !== 'Bearer ok' || u.searchParams.get('node') !== 'mini') {
      sock.end('HTTP/1.1 401 Unauthorized\r\nContent-Length: 7\r\n\r\nrefused');
      return;
    }
    wss.handleUpgrade(req, sock, head, (ws) => {
      const port = Number(u.searchParams.get('port'));
      const tcp = net.connect(port, '127.0.0.1');
      const s = createWebSocketStream(ws);
      s.pipe(tcp).pipe(s);
      s.on('error', () => tcp.destroy());
      tcp.on('error', () => s.destroy());
    });
  });
  await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
  return { port: (server.address() as net.AddressInfo).port, close: () => server.close() };
}

/** A SOCKS5 CONNECT to localhost:port through the forwarder; resolves with the reply code and the socket. */
function socksConnect(socks: number, port: number): Promise<{ code: number; sock: net.Socket }> {
  return new Promise((resolve, reject) => {
    const sock = net.connect(socks, '127.0.0.1');
    let buf = Buffer.alloc(0);
    sock.on('error', reject);
    sock.write(Buffer.from([5, 1, 0]));
    sock.on('data', function on(d: Buffer) {
      buf = Buffer.concat([buf, d]);
      if (buf.length === 2) {
        const p = Buffer.alloc(2);
        p.writeUInt16BE(port);
        sock.write(Buffer.concat([Buffer.from([5, 1, 0, 3, 9]), Buffer.from('localhost'), p]));
      } else if (buf.length >= 12) {
        sock.off('data', on);
        resolve({ code: buf[3], sock });
      }
    });
  });
}

test('a page through the forwarder and the door gets the server’s whole body; a refusal fails the CONNECT', async () => {
  const body = Buffer.alloc(3 << 20, 7);
  const app = http.createServer((_q, r) => r.end(body));
  await new Promise<void>((r) => app.listen(0, '127.0.0.1', r));
  const appPort = (app.address() as net.AddressInfo).port;
  const d = await door();
  const host = `127.0.0.1:${d.port}`;
  const ok = await listenSocks((p) => openPort({ host, fp: '', token: 'ok' }, 'mini', p));
  const got = await new Promise<number>((resolve, reject) => {
    void socksConnect(ok.port, appPort).then(({ code, sock }) => {
      assert.equal(code, 0);
      let n = 0;
      sock.on('data', (c: Buffer) => (n += c.length));
      sock.on('close', () => resolve(n));
      sock.on('error', reject);
      sock.write('GET / HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n');
    }, reject);
  });
  assert.ok(got > body.length, `${got} bytes`);
  const bad = await listenSocks((p) => openPort({ host, fp: '', token: 'no' }, 'mini', p));
  assert.equal((await socksConnect(bad.port, appPort)).code, 5);
  await assert.rejects(openPort({ host, fp: '', token: 'no' }, 'mini', appPort), /401: refused/);
  await assert.rejects(openPort({ host: '10.0.0.2:7443', fp: '', token: 'ok' }, 'mini', appPort), /no pinned certificate/);
  await assert.rejects(
    openPort({ host: 'mini.example.ts.net:7443', fp: '', token: 'ok' }, 'mini', appPort),
    (e: Error) => !/no pinned/.test(e.message),
  );
  for (const c of [ok, bad, d]) c.close();
  app.close();
});

const joined = (host: string): Joined => ({
  master: { host, fingerprint: 'ff', token: 'tok', device: 'dev' },
  floor: null,
  doors: [],
});

test('a joined cluster’s door is its current master’s, with the token it joined with; the own one is the loopback door', async () => {
  const deps = {
    home: '/nowhere',
    listen: '100.1.2.3:7443',
    token: () => 'own',
    engine: (id: string) => (id === 'c1' ? { joined: joined('old:1'), node: 'air', relay: '127.0.0.1:50100' } : null),
    relay: () => null,
    find: async (j: Joined) => ({ ...j.master, host: 'moved:2', fingerprint: 'ee' }),
  };
  assert.deepEqual(await doorOf(deps, 'c1'), { host: 'moved:2', fp: 'ee', token: 'tok' });
  const asked: unknown[] = [];
  await doorOf(
    {
      ...deps,
      find: async (j, o) => {
        asked[0] = o?.relay?.();
        return j.master;
      },
    },
    'c1',
  );
  assert.equal(asked[0], '127.0.0.1:50100');
  assert.deepEqual(await doorOf(deps, OWN), { host: '127.0.0.1:7443', fp: '', token: 'own' });
  await assert.rejects(doorOf(deps, 'c2'), /not joined/);
  await assert.rejects(doorOf({ ...deps, token: () => null }, OWN), /not connected/);
  assert.equal(machineDeps(deps).self('c1'), 'air');
});

test('a connection that fails through a kept door looks for the master again', async () => {
  let finds = 0;
  const deps = {
    home: '/nowhere',
    listen: undefined,
    token: () => null,
    engine: () => ({ joined: joined('a:1'), node: 'air', relay: null }),
    relay: () => null,
    find: async (j: Joined) => ({ ...j.master, host: `m${++finds}:1` }),
  };
  const hosts: string[] = [];
  const m = machineDeps(deps, async (at) => {
    hosts.push(at.host);
    if (at.host === 'm1:1' && hosts.length > 1) throw new Error('moved');
    return new net.Socket();
  });
  await m.dial('c1', 'mini', 80);
  await m.dial('c1', 'mini', 80);
  assert.deepEqual(hosts, ['m1:1', 'm1:1', 'm2:1']);
});

test('a relay door is looked up anew for each connection, so a stopped daemon’s port is not dialled again', async () => {
  let finds = 0;
  const deps = {
    home: '/nowhere',
    listen: undefined,
    token: () => null,
    engine: () => ({ joined: joined('a:1'), node: 'air', relay: '127.0.0.1:50100' }),
    relay: () => null,
    find: async (j: Joined) => (finds++ ? null : { ...j.master, host: '127.0.0.1:50100', fingerprint: null }),
  };
  const hosts: string[] = [];
  const m = machineDeps(deps, async (at) => {
    hosts.push(at.host);
    throw new Error('403: same network only');
  });
  await assert.rejects(m.dial('c1', 'mini', 80), /same network only/);
  await assert.rejects(m.dial('c1', 'mini', 80), /The main computer does not answer/);
  assert.deepEqual(hosts, ['127.0.0.1:50100']);
});
