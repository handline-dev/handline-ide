import { act } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { setup } from '@handline/fake-daemon/helpers';
import { Store } from '@handline/app-core/shared';
import { RpcError } from '@handline/client';
import { useAgentDetail, useAgents, useChat, useRead, useServes, useTasks, useWorkTranscript } from '#src/index.ts';
import { openStore, mount, probe, sleep, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);
const ARCH = 'handline.architect';

async function connected(opts: Parameters<typeof setup>[0] = {}) {
  const s = setup(opts);
  const store = new Store(s.client);
  await store.start();
  return { ...s, store };
}

describe('a read', () => {
  it('with nothing to show fails once the connection is lost, tries to connect on retry, and loads when it is back', async () => {
    const stub = Object.assign(
      stubClient(() => ({ agents: [] })),
      { retryNow: vi.fn() },
    );
    const store = openStore(stub);
    store.conn = 'reconnecting';
    const p = probe(() => useAgents());
    const off = probe(() => useRead('agent.get', { agent: ARCH }, { enabled: false }));
    await mount(
      store,
      <>
        {p.node}
        {off.node}
      </>,
    );
    expect([p.get().isPending, p.get().isError]).toEqual([true, false]);
    store.lost = true;
    await act(async () => store.setUnreachable(!store.unreachable));
    expect([p.get().isPending, p.get().isError]).toEqual([false, true]);
    expect(off.get().isError, 'a read the view did not ask for').toBe(false);
    void p.get().refetch();
    expect(stub.retryNow).toHaveBeenCalledOnce();
    store.conn = 'open';
    store.lost = false;
    await act(async () => store.setUnreachable(!store.unreachable));
    await until(() => p.get().data, 'the agents');
    expect(p.get().isError).toBe(false);
  });

  it("is loading, then has the daemon's answer", async () => {
    const { store, daemon } = await connected();
    const answer = daemon.knobs.hold('agents.list');
    const p = probe(() => useAgents());
    await mount(store, p.node);
    expect(p.get().isPending).toBe(true);
    answer();
    await until(() => p.get().data, 'the agents');
    expect(p.get().data!.agents.map((a) => a.key)).toContain(ARCH);
  });

  it('is kept current by events, with no second read', async () => {
    const { store, client, daemon } = await connected();
    const spy = vi.spyOn(client, 'call');
    const p = probe(() => useAgents());
    await mount(store, p.node);
    await until(() => p.get().data, 'the agents');
    const reads = spy.mock.calls.filter((c) => c[0] === 'agents.list').length;
    daemon.emit('agents', 'agent.changed', {
      agent: ARCH,
      data: { ...p.get().data!.agents.find((a) => a.key === ARCH)!, state: 'blocked' },
    });
    await until(() => p.get().data!.agents.find((a) => a.key === ARCH)!.state === 'blocked', 'the event in the cache');
    expect(spy.mock.calls.filter((c) => c[0] === 'agents.list').length).toBe(reads);
  });

  it('is read again after a reconnect and after a gap, while mounted', async () => {
    const stub = stubClient((m) => (m === 'agents.list' ? { agents: [] } : {}));
    const p = probe(() => useAgents());
    await mount(openStore(stub), p.node);
    await until(() => p.get().data, 'the first read');
    expect(stub.count('agents.list')).toBe(1);
    stub.reconnect();
    await until(() => stub.count('agents.list') === 2, 'the read after reconnect');
    stub.gap();
    await until(() => stub.count('agents.list') === 3, 'the read after a gap');
  });

  it('is read again on a clock while its last answer says so, and no more once that answer says stop', async () => {
    let n = 0;
    const stub = stubClient((m) => (m === 'task.pr' ? { state: ++n < 3 ? 'open' : 'merged' } : {}));
    const p = probe(() => useRead('task.pr', { task: 1 }, { refetchMs: (last) => (last?.state === 'merged' ? false : 10) }));
    await mount(openStore(stub), p.node);
    await until(() => p.get().data?.state === 'merged', 'the merged answer');
    expect(stub.count('task.pr')).toBe(3);
    await sleep(80);
    expect(stub.count('task.pr')).toBe(3);
  });

  it('after 5000 missed events reads each open screen once and applies none of them', async () => {
    const { store, client, daemon, net } = await connected();
    const spy = vi.spyOn(client, 'call');
    const applied = vi.fn();
    client.onEvent(applied);
    const p = probe(() => ({ agents: useAgents(), tasks: useTasks() }));
    await mount(store, p.node);
    await until(() => p.get().agents.data && p.get().tasks.data, 'both reads');
    const reads = () => spy.mock.calls.filter((c) => !['hello', 'subscribe'].includes(c[0])).length;
    const before = reads();
    net.down = true;
    daemon.dropConnections();
    await until(() => store.conn !== 'open', 'the connection lost');
    for (let i = 0; i < 5000; i++) daemon.emit('agents', 'agent.changed', { agent: ARCH, data: { name: ARCH, state: 'idle' } });
    net.down = false;
    await until(() => store.conn === 'open', 'the connection back');
    await until(() => reads() - before === 2, 'both screens read again');
    await sleep(50);
    expect(reads() - before).toBe(2);
    expect(applied).not.toHaveBeenCalled();
  });

  it('waits the time a busy daemon names, then asks again', async () => {
    let n = 0;
    const stub = stubClient(() => {
      if (n++ === 0) throw new RpcError('daemon_busy', 'busy', { retry_after_ms: 60 });
      return { agents: [] };
    });
    const p = probe(() => useAgents());
    const t0 = Date.now();
    await mount(openStore(stub), p.node);
    await until(() => p.get().data, 'the second try');
    expect(Date.now() - t0).toBeGreaterThanOrEqual(45);
    expect(stub.count('agents.list')).toBe(2);
  });

  it('separates two daemons by their ids', async () => {
    const stub = stubClient(() => ({ agents: [] }));
    const p = probe(() => useAgents());
    const { qc } = await mount(openStore(stub), p.node);
    await until(() => p.get().data, 'the read');
    expect(
      qc
        .getQueryCache()
        .getAll()
        .every((q) => q.queryKey[0] === 'd' && q.queryKey[1] === 'd1'),
    ).toBe(true);
  });

  it('a daemon without chat says so and is never asked for it', async () => {
    const { store, client } = await connected({ daemon: { chat: false } });
    const spy = vi.spyOn(client, 'call');
    const p = probe(() => useChat(ARCH));
    await mount(store, p.node);
    await sleep(30);
    expect(p.get().status).toBe('off');
    expect(spy.mock.calls.filter((c) => String(c[0]).startsWith('chat.'))).toEqual([]);
  });

  it('chat is read, paged, and its events reach the cache', async () => {
    const { store, daemon } = await connected();
    const answer = daemon.knobs.hold('chat.page');
    const p = probe(() => useChat(ARCH));
    await mount(store, p.node);
    expect(p.get().status).toBe('loading');
    answer();
    await until(() => p.get().status === 'ready', 'the conversation');
    const before = p.get().items.length;
    daemon.chat.seedItem(ARCH, { kind: 'reply', text: 'late' });
    daemon.emit('chat', 'chat.line', { agent: ARCH, data: { item: { id: 99, at: 't', kind: 'reply', text: 'late' } } });
    await until(() => p.get().items.length === before + 1, 'the line event');
    daemon.emit('chat', 'chat.line_removed', { agent: ARCH, data: { item: 99 } });
    await until(() => p.get().items.length === before, 'the removed line');
    daemon.emit('chat', 'chat.working', { agent: ARCH, data: { turn_running: true, line: 'Thinking', since: 't' } });
    await until(() => p.get().working.turn_running, 'the working line');
  });

  it("reads a seat's work again when a step of it is told", async () => {
    const { store, daemon } = await connected();
    const p = probe(() => useWorkTranscript(ARCH, 1));
    await mount(store, p.node);
    await until(() => p.get().isSuccess, 'the work');
    const before = p.get().data!.items.length;
    daemon.chat.addItem(ARCH, { kind: 'reply', text: 'next step' });
    await until(() => p.get().data!.items.length === before + 1, 'the step');
  });
});

describe('older chat pages', () => {
  const longChat = async () => {
    const c = await connected();
    for (let n = 0; n < 40; n++) c.daemon.chat.seed(ARCH, { from: 'human', to: ARCH, body: `m${n}` });
    return c;
  };
  it('asks the older page with the word the newest page gave', async () => {
    const { store, client } = await longChat();
    const spy = vi.spyOn(client, 'call');
    const p = probe(() => useChat(ARCH));
    await mount(store, p.node);
    await until(() => p.get().status === 'ready', 'the conversation');
    const first = (await spy.mock.results.find((_, i) => spy.mock.calls[i][0] === 'chat.page')!.value) as { before: string | null };
    expect(first.before).toBeTruthy();
    p.get().loadOlder();
    await until(
      () => spy.mock.calls.some((c) => c[0] === 'chat.page' && (c[1] as { before?: string }).before !== undefined),
      'the older page',
    );
    const older = spy.mock.calls.find((c) => c[0] === 'chat.page' && (c[1] as { before?: string }).before !== undefined)!;
    expect((older[1] as { before?: string }).before).toBe(first.before);
  });

  it('a failed older page is not asked again by itself', async () => {
    const { store, client } = await longChat();
    const call = client.call.bind(client);
    vi.spyOn(client, 'call').mockImplementation(async (method: string, params: Record<string, unknown>) => {
      if (method === 'chat.page' && params.before !== undefined) throw new RpcError('bad_request', 'no');
      return call(method as never, params as never);
    });
    const p = probe(() => useChat(ARCH));
    await mount(store, p.node);
    await until(() => p.get().status === 'ready', 'the conversation');
    expect(p.get().olderFailed).toBe(false);
    p.get().loadOlder();
    await until(() => p.get().olderFailed, 'the failed older page');
    expect(p.get().loadingOlder).toBe(false);
  });
});

describe('a read the daemon refuses or does not serve', () => {
  it('keeps the last data under an error, and is not retried when refused', async () => {
    let n = 0;
    const stub = stubClient(() => {
      if (n++ === 0) return { agents: [{ name: 'a' }] };
      throw new RpcError('refused', 'refused', { reason: 'the daemon is sealed', gate: 'role' });
    });
    const p = probe(() => useAgents());
    await mount(openStore(stub), p.node);
    await until(() => p.get().data, 'the first read');
    stub.gap();
    await until(() => p.get().isError, 'the refusal');
    expect(p.get().data).toEqual({ agents: [{ name: 'a' }] });
    expect(stub.count('agents.list')).toBe(2);
  });

  it('does not run for a method the daemon does not list, or while the connection is not open', async () => {
    const stub = stubClient();
    const off = openStore(stub, ['agents.list']);
    const p = probe(() => ({ detail: useAgentDetail('a'), serves: useServes('agent.get') }));
    await mount(off, p.node);
    await sleep(30);
    expect(stub.count('agent.get')).toBe(0);
    expect(p.get().serves.served).toBe(false);
    await unmount();
    const closed = openStore(stub);
    closed.conn = 'reconnecting';
    const q = probe(() => useAgents());
    await mount(closed, q.node);
    await sleep(30);
    expect(stub.count('agents.list')).toBe(0);
  });
});
