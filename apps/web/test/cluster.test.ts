import { beforeEach, describe, expect, it, vi } from 'vitest';
import { DaemonClient, memoryPair, PROTOCOL, type MasterSays, type Node, type Transport } from '@handline/client';
import type { KV } from '@handline/app-core/shared';
import {
  doorUrl,
  higher,
  keep,
  keptFor,
  Machines,
  masterConnect,
  onBoard,
  patience,
  withNodes,
  type Kept,
} from '#src/connection/cluster.ts';
import { daemonUrl } from '#src/connection/daemon.ts';

beforeEach(() => sessionStorage.clear());

// Machines by url, each answering hello as the master it names (null: a daemon that names none); a url left out does not answer.
function machines(at: Record<string, MasterSays | null>) {
  const opened: string[] = [];
  const open = async (url: string, _signal?: AbortSignal): Promise<Transport> => {
    opened.push(url);
    if (!(url in at)) throw new Error(`${url} does not answer`);
    const [client, server] = memoryPair();
    server.onmessage = (line) => {
      const { id } = JSON.parse(line) as { id: number };
      const master = at[url];
      const result = {
        protocol: PROTOCOL,
        min_client: 1,
        role: 'owner',
        caller: { kind: 'device', key: 'owner' },
        methods: [],
        capabilities: master ? { master } : {},
      };
      server.send(JSON.stringify({ jsonrpc: '2.0', id, result }));
    };
    return client;
  };
  return { open, opened };
}

const memory = (): KV => {
  const m = new Map<string, string>();
  return { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v) };
};

const node = (id: string, door: Node['door'], extra: Partial<Node> = {}) => ({ id, name: id, door, ...extra }) as Node;

describe('the kept machines', () => {
  it('turn a door into a url: wss with a certificate, plain ws only on loopback or Tailscale', () => {
    expect(doorUrl({ addr: '10.0.0.2:7443', fp: 'ab' })).toBe('wss://10.0.0.2:7443/rpc');
    expect(doorUrl({ addr: '127.0.0.1:7462', fp: '' })).toBe('ws://127.0.0.1:7462/rpc');
    expect(doorUrl({ addr: '[::1]:7462', fp: '' })).toBe('ws://[::1]:7462/rpc');
    expect(doorUrl({ addr: '::1:7462', fp: '' })).toBeNull(); // a bare IPv6 address, not ::1 on a port
    expect(doorUrl({ addr: 'mini.tail1.ts.net:7443', fp: '' })).toBe('ws://mini.tail1.ts.net:7443/rpc');
    expect(doorUrl({ addr: '10.0.0.2:7443', fp: '' })).toBeNull();
  });

  it('open the joined master the shell loads the page on: a plain Tailscale door is not refused, a plain LAN address is', () => {
    const page = { protocol: 'http:', host: '127.0.0.1:17444' };
    const at = (daemon: string) => daemonUrl(`?daemon=${encodeURIComponent(daemon)}`, page).insecure;
    expect(at('ws://mini.tail1.ts.net:7443/rpc')).toBe(false);
    expect(at('ws://10.0.0.2:7443/rpc')).toBe(true);
    expect(at('ws://mini.ts.net.example.com:7443/rpc')).toBe(true);
  });

  it('follow node.status and keep the page url first', () => {
    const k = withNodes({ urls: ['ws://page/rpc'], last: null, master: null }, 'ws://page/rpc', [
      node('a', { addr: '10.0.0.2:7443', fp: 'ab' }),
      node('b', null),
      node('c', { addr: '10.0.0.3:7443', fp: '' }),
    ]);
    expect(k.urls).toEqual(['ws://page/rpc', 'wss://10.0.0.2:7443/rpc']);
    expect(k.machines).toBe(3);
  });

  it('count one Mac with two doors as one machine', () => {
    const k = withNodes({ urls: ['ws://127.0.0.1:7443/rpc'], last: null, master: null }, 'ws://127.0.0.1:7443/rpc', [
      node('a', { addr: 'mini.tail1.ts.net:7443', fp: '' }),
    ]);
    expect(k.urls.length).toBe(2);
    expect(k.machines).toBe(1);
  });

  it('are found again from any of their urls', () => {
    const s = memory();
    const k: Kept = { urls: ['ws://a/rpc', 'ws://b/rpc'], last: 'ws://b/rpc', master: { node: 'b', number: 2, name: 'mini' } };
    keep(s, 'ws://a/rpc', k);
    expect(keptFor(s, 'ws://b/rpc')).toEqual(k);
    expect(keptFor(s, 'ws://c/rpc')).toEqual({ urls: ['ws://c/rpc'], last: null, master: null });
  });

  it('keep the highest master, and its name', () => {
    const seen = { node: 'a', number: 2, name: 'studio' };
    expect(higher(seen, { node: 'b', number: 1 })).toEqual(seen);
    expect(higher(seen, { node: 'b', number: 3 }, 'mini')).toEqual({ node: 'b', number: 3, name: 'mini' });
    expect(higher(seen, { node: 'a', number: 2 }, 'studio 2')).toEqual({ ...seen, name: 'studio 2' });
  });

  it('of a cluster joined again are not ranked below this Mac’s own board, whose door the cluster lists', () => {
    const store = memory();
    const [mac, main] = ['ws://127.0.0.1:7443/rpc', 'ws://mini.tail1.ts.net:7443/rpc'];
    const status = (id: string, nodes: Node[]) => ({ master: { id, number: 1 }, nodes });
    const macNode = node('n9', { addr: '127.0.0.1:7443', fp: '' });
    const open = (url: string) => {
      onBoard(store, url);
      return new Machines(store, url);
    };
    const joined = open(main);
    joined.joined(main, { node: 'n1', number: 1 });
    joined.seen(status('n1', [node('n1', { addr: 'mini.tail1.ts.net:7443', fp: '' }), macNode]));
    const own = open(mac); // left the cluster
    expect(own.get()).toEqual({ urls: [mac], last: null, master: null });
    own.joined(mac, { node: 'n9', number: 1 });
    own.seen(status('n9', [macNode]));
    expect(open(mac).get().master?.node).toBe('n9'); // a reload keeps it
    expect(open(main).get().master).toBeNull();
  });
});

describe('the page connect', () => {
  it('gives a door the 5 s Chromium may hold its socket back, and the try room for it, while 5 connects failed in the last 6 min', async () => {
    vi.useFakeTimers();
    const p = patience(3_000);
    const fail = () => p.of(Promise.reject(new Error('no'))).catch(() => {});
    for (let i = 0; i < 4; i++) await fail();
    expect([p.doorMs(), p.tryMs()]).toEqual([3_000, 10_000]);
    await fail();
    expect([p.doorMs(), p.tryMs()]).toEqual([8_000, 30_000]);
    await p.of(Promise.resolve());
    expect(patience(3_000).doorMs(), 'one that opened, or a page loaded again, ends nothing').toBe(8_000);
    vi.advanceTimersByTime(6 * 60_000);
    expect([p.doorMs(), p.tryMs()]).toEqual([3_000, 10_000]);
    vi.useRealTimers();
  });

  it('goes to the master it last joined, and, when that is gone, to the kept machine that is the highest master', async () => {
    const { open, opened } = machines({ b: { node: 'n-b', number: 2 }, c: { node: 'n-c', number: 3 }, d: null });
    const kept: Kept = { urls: ['a', 'b', 'c', 'd'], last: 'a', master: { node: 'n-a', number: 1, name: 'studio' } };
    const m = masterConnect({ url: 'a', kept: () => kept, open, token: 't' });
    const client = new DaemonClient({ client: 'web-pc', connect: m.connect, reconnect: false });
    await client.start();
    expect(m.at()).toBe('c');
    expect(client.hello?.capabilities.master).toEqual({ node: 'n-c', number: 3 });
    expect(opened[0]).toBe('a');
    client.close();
  });

  it('looks again, past it, after a master below the one seen answered', async () => {
    const { open } = machines({ old: { node: 'n-old', number: 1 }, now: { node: 'n-now', number: 2 } });
    const kept: Kept = { urls: ['old', 'now'], last: 'old', master: { node: 'n-now', number: 2, name: 'mini' } };
    const m = masterConnect({ url: 'old', kept: () => kept, open, token: 't' });
    const client = new DaemonClient({
      client: 'web-pc',
      connect: m.connect,
      reconnect: false,
      master: { floor: () => kept.master, below: m.below },
    });
    await expect(client.start()).rejects.toThrow(/below the 2/);
    await client.start();
    expect(m.at()).toBe('now');
    client.close();
  });

  it('fails with the first reason when no machine answers as master', async () => {
    const { open } = machines({ b: null });
    const m = masterConnect({ url: 'a', kept: () => ({ urls: ['a', 'b'], last: null, master: null }), open, token: 't' });
    await expect(m.connect()).rejects.toThrow('a does not answer');
  });

  const M = { node: 'n-a', number: 2 };
  const over = (at: Record<string, MasterSays | null>, relay: string | null = 'relay') => {
    const kept: Kept = { urls: ['a', 'b'], last: 'a', master: { ...M, name: 'studio' } };
    const net = machines(at);
    return { ...net, m: masterConnect({ url: 'a', kept: () => kept, open: net.open, token: 't', relay: () => relay }) };
  };

  it('goes over the relay only when no kept machine answers, and back to the master when it does', async () => {
    const at: Record<string, MasterSays | null> = { a: M, relay: M };
    const { m, opened } = over(at);
    await m.connect();
    expect(opened).toEqual(['a']);
    delete at.a;
    opened.length = 0;
    await m.connect();
    expect(opened).toEqual(['a', 'b', 'relay']);
    expect(m.at()).toBeNull();
    at.a = M;
    await m.connect();
    expect(m.at()).toBe('a');
  });

  it('fails with the first reason when the relay door closes at once or is none', async () => {
    await expect(over({}).m.connect()).rejects.toThrow('a does not answer');
    const none = over({ relay: M }, null);
    await expect(none.m.connect()).rejects.toThrow('a does not answer');
    expect(none.opened).not.toContain('relay');
  });

  it('does not wait on a master that never answers when there is the relay, and closes it if it opens later', async () => {
    const { open } = machines({ relay: M });
    const [late] = memoryPair();
    let closed = false;
    late.close = () => void (closed = true);
    let answer: (t: Transport) => void = () => {};
    const m = masterConnect({
      url: 'a',
      kept: () => ({ urls: ['a'], last: null, master: null }),
      open: (u) => (u === 'a' ? new Promise((r) => (answer = r)) : open(u)),
      token: 't',
      relay: () => 'relay',
      directMs: 5,
    });
    await m.connect();
    expect(m.at()).toBeNull();
    answer(late);
    await Promise.resolve();
    await Promise.resolve();
    expect(closed).toBe(true);
  });

  it('reaches the relay within one reconnect try when the master stops answering', async () => {
    let gone = false;
    const net = machines({ a: M, relay: M });
    const m = masterConnect({
      url: 'a',
      kept: () => ({ urls: ['a', 'b'], last: null, master: null }),
      open: (u) => (gone && u !== 'relay' ? new Promise(() => {}) : net.open(u)),
      token: 't',
      relay: () => 'relay',
      directMs: 30,
    });
    let cut: Transport | undefined;
    const connect = async () => (cut = await m.connect());
    const client = new DaemonClient({ client: 'web-pc', connect, reconnect: { minMs: 1, maxMs: 1, tryMs: 100 } });
    await client.start();
    gone = true;
    const back = new Promise<void>((r) => client.onState((s) => s === 'open' && r()));
    cut!.close();
    await back;
    expect(m.at()).toBeNull();
    client.close();
  });

  it('closes a door that never opens when its try is given up on, at a first connect and at a reconnect', async () => {
    let hang = true;
    const hung: AbortSignal[] = [];
    const net = machines({ a: M });
    const m = masterConnect({
      url: 'a',
      kept: () => ({ urls: ['a'], last: null, master: null }),
      open: (u, signal) => (hang ? new Promise(() => void hung.push(signal!)) : net.open(u)),
      token: 't',
    });
    let cut: Transport | undefined;
    const connect = async (signal: AbortSignal) => (cut = await m.connect(signal));
    const client = new DaemonClient({ client: 'web-pc', connect, reconnect: { minMs: 1, maxMs: 1, tryMs: 30 } });
    await expect(client.start()).rejects.toThrow('no answer in 0.03 s');
    expect(hung.map((s) => s.aborted)).toEqual([true]);
    hang = false;
    await client.start();
    hang = true;
    cut!.close();
    await vi.waitUntil(() => hung.length > 1 && hung[1].aborted);
    hang = false;
    await vi.waitUntil(() => client.state === 'open');
    expect(hung.every((s) => s.aborted)).toBe(true);
    client.close();
  });

  it('finds the moved master within a first connect while the old one never opens, with no relay', async () => {
    const net = machines({ b: M });
    const m = masterConnect({
      url: 'a',
      kept: () => ({ urls: ['a', 'b'], last: 'a', master: null }),
      open: (u, signal) => (u === 'a' ? new Promise(() => {}) : net.open(u, signal)),
      token: 't',
      directMs: 10,
    });
    const client = new DaemonClient({ client: 'web-pc', connect: (s) => m.connect(s), reconnect: { minMs: 1, maxMs: 1, tryMs: 100 } });
    await client.start();
    expect(m.at()).toBe('b');
    client.close();
  });

  it('gives up a direct door that never opens at directMs, before the relay is tried', async () => {
    const { open } = machines({ relay: M });
    const hung: AbortSignal[] = [];
    const m = masterConnect({
      url: 'a',
      kept: () => ({ urls: ['a'], last: null, master: null }),
      open: (u, signal) => (u === 'a' ? new Promise(() => void hung.push(signal!)) : open(u)),
      token: 't',
      relay: () => 'relay',
      directMs: 5,
    });
    await m.connect();
    expect(m.at()).toBeNull();
    expect(hung.map((s) => s.aborted)).toEqual([true]);
  });

  it('does not take the relay door, kept from when this Mac was the master, for a master door', async () => {
    const net = machines({ relay: M, b: M });
    const kept: Kept = { urls: ['relay', 'b'], last: 'relay', master: null };
    const m = masterConnect({ url: 'b', kept: () => kept, open: net.open, token: 't', relay: () => 'relay' });
    await m.connect();
    expect(m.at()).toBe('b');
    expect(net.opened).not.toContain('relay');
  });

  it('keeps no relay door: a hello over it names the master, and the one last joined stays', () => {
    const s = memory();
    const k = new Machines(s, 'ws://a/rpc');
    k.joined('ws://a/rpc', M);
    k.joined(null, { node: 'n-b', number: 3 });
    expect(k.get()).toMatchObject({ urls: ['ws://a/rpc'], last: 'ws://a/rpc', master: { node: 'n-b', number: 3 } });
  });

  it('keeps the cluster name a hello said, across a restart, and ignores an empty one', () => {
    const s = memory();
    const k = new Machines(s, 'ws://a/rpc');
    k.named('Amber Lake');
    k.named('');
    expect(new Machines(s, 'ws://a/rpc').get().cluster).toBe('Amber Lake');
  });
});
