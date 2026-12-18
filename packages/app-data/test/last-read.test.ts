import { describe, expect, it, vi } from 'vitest';
import { Store } from '@handline/app-core/shared';
import type { DaemonClient } from '@handline/client';
import { forgetKept, keepData, makeQueryClient, qk, restoreKept } from '#src/index.ts';
import { waitingMessage } from '#src/chat-writes.ts';
import { forgetOperation, forgetRow, operationOf, rememberOperation } from '#src/send-ops.ts';

const kv = () => {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), m };
};
const store = () => new Store({ onState: () => () => {}, onEvent: () => () => {} } as unknown as DaemonClient);

describe('last read', () => {
  it('keeps what an open connection read and opens a later launch on it', () => {
    vi.useFakeTimers();
    const k = kv();
    const s = store();
    s.restore({ me: 'human', author: 'human', device: 'd1', name: 'Mac', served: ['agent.list'] });
    s.conn = 'open';
    s.client.heardAt = 1_000;
    const qc = makeQueryClient();
    const off = keepData({ kv: k, daemon: 'ws://m', store: s, qc });
    qc.setQueryData(['ws://m', 'agents'], [{ name: 'lead' }]);
    vi.advanceTimersByTime(31_000);
    off();

    const s2 = store();
    const qc2 = makeQueryClient();
    expect(restoreKept({ kv: k, daemon: 'ws://m', store: s2, qc: qc2 })).toBe(true);
    expect(s2.can('agent.list')).toBe(true);
    expect(s2.me).toBe('human');
    expect(s2.heardAt).toBe(1_000);
    expect(qc2.getQueryData(['ws://m', 'agents'])).toEqual([{ name: 'lead' }]);
    expect(restoreKept({ kv: k, daemon: 'ws://other', store: store(), qc: makeQueryClient() })).toBe(false);
    vi.useRealTimers();
  });

  it('a kept chat opens with the failed messages still unsent, and without one sent or discarded since', () => {
    vi.useFakeTimers();
    const k = kv();
    const s = store();
    s.restore({ me: 'human', author: 'human', device: 'd1', name: 'Mac', served: ['chat.page'] });
    s.conn = 'open';
    const qc = makeQueryClient();
    const off = keepData({ kv: k, daemon: 'ws://m', store: s, qc });
    const failed = (id: number) => ({
      ...waitingMessage({ id, me: 'human', agent: 'lead', body: `m${id}`, now: '2026-01-01T00:00:00Z' }),
      state: 'failed',
    });
    const numbered = { ...failed(5), state: 'delivered' };
    for (const id of [-1, -2]) rememberOperation({ daemon: 'ws://m', op: `op${id}`, message: failed(id) });
    const page = { messages: [numbered, failed(-1)], items: [], tasks: [] };
    qc.setQueryData(qk.chatPage('ws://m', 'lead'), { pages: [page], pageParams: [undefined] });
    vi.advanceTimersByTime(31_000);
    forgetRow(-1);
    off();
    forgetRow(-2); // the memory a restart loses
    vi.useRealTimers();

    const qc2 = makeQueryClient();
    restoreKept({ kv: k, daemon: 'ws://m', store: store(), qc: qc2 });
    const chat = qc2.getQueryData<{ pages: { messages: { id: number }[] }[] }>(qk.chatPage('ws://m', 'lead'));
    expect(chat?.pages[0].messages.map((m) => m.id)).toEqual([5, -2]);
    forgetRow(-2);
  });

  it('a retry still out is kept as not sent until it is answered, and a message fails and is kept after the device was forgotten', () => {
    const k = kv();
    const off = keepData({ kv: k, daemon: 'ws://m', store: store(), qc: makeQueryClient() });
    const kept = () => JSON.parse(k.m.get('kept:unsent:ws://m') || '[]') as { op: string; message: { id: number; state: string } }[];
    const row = (id: number, state: string) => ({
      ...waitingMessage({ id, me: 'human', agent: 'lead', body: 'hi', now: '2026-01-01T00:00:00Z' }),
      state,
    });
    forgetKept(k, 'ws://m');
    rememberOperation({ daemon: 'ws://m', op: 'a', message: row(-1, 'queued') });
    expect(kept()).toHaveLength(0);
    rememberOperation({ daemon: 'ws://m', op: 'a', message: row(-1, 'failed') });
    rememberOperation({ daemon: 'ws://m', op: 'a', message: row(-2, 'queued') });
    expect(kept().map((o) => [o.op, o.message.id, o.message.state])).toEqual([['a', -2, 'failed']]);
    expect(operationOf(-1)).toBeUndefined();
    forgetOperation('a');
    expect(kept()).toEqual([]);
    off();
  });

  it('keeps nothing while the daemon is not answering', () => {
    vi.useFakeTimers();
    const k = kv();
    const s = store();
    s.restore({ me: 'human', author: 'human', device: undefined, name: 'Mac', served: ['agent.list'] });
    const qc = makeQueryClient();
    const off = keepData({ kv: k, daemon: 'ws://m', store: s, qc });
    qc.setQueryData(['ws://m', 'agents'], []);
    vi.advanceTimersByTime(31_000);
    off();
    expect(k.m.size).toBe(0);
    vi.useRealTimers();
  });

  it('opens on kept data but reads every kept entry again from the daemon, though a fed read never goes stale by time', async () => {
    vi.useFakeTimers();
    const k = kv();
    const s = store();
    s.restore({ me: 'human', author: 'human', device: 'd1', name: 'Mac', served: ['task.get'] });
    s.conn = 'open';
    const qc = makeQueryClient();
    const off = keepData({ kv: k, daemon: 'ws://m', store: s, qc });
    const key = ['ws://m', 'task', 'task.get', { task: 7 }];
    qc.setQueryData(key, { comments: ['old'] });
    vi.advanceTimersByTime(31_000);
    off();
    vi.useRealTimers();

    const qc2 = makeQueryClient();
    restoreKept({ kv: k, daemon: 'ws://m', store: store(), qc: qc2 });
    expect(qc2.getQueryData(key)).toEqual({ comments: ['old'] });
    const daemon = vi.fn(async () => ({ comments: ['old', 'new'] }));
    expect(await qc2.fetchQuery({ queryKey: key, queryFn: daemon, staleTime: Infinity })).toEqual({ comments: ['old', 'new'] });
    expect(daemon).toHaveBeenCalledOnce();
  });

  it('keeps no accounts and no settings list and no sign-in status, whose answers hold emails and environment values', () => {
    vi.useFakeTimers();
    const k = kv();
    const s = store();
    s.restore({ me: 'human', author: 'human', device: 'd1', name: 'Mac', served: ['accounts.list'] });
    s.conn = 'open';
    const qc = makeQueryClient();
    const off = keepData({ kv: k, daemon: 'ws://m', store: s, qc });
    qc.setQueryData(qk.accounts('ws://m'), { accounts: [{ email: 'a@example.com' }] });
    qc.setQueryData(qk.resource('ws://m', 'settings.list'), { settings: [{ key: 'env.API_KEY', value: 'sk-1' }] });
    qc.setQueryData(qk.resource('ws://m', 'signin.status'), { signed_in: true, email: 'o@example.com' });
    qc.setQueryData(qk.agents('ws://m'), { agents: [{ key: 'lead' }] });
    vi.advanceTimersByTime(31_000);
    off();
    vi.useRealTimers();
    const kept = [...k.m.values()].join();
    expect(kept).toContain('lead');
    expect(kept).not.toMatch(/example|sk-1/);
  });

  it('keeps no bytes of an open picture, and the other reads beside it', () => {
    vi.useFakeTimers();
    const k = kv();
    const s = store();
    s.restore({ me: 'human', author: 'human', device: 'd1', name: 'Mac', served: ['file.get'] });
    s.conn = 'open';
    const qc = makeQueryClient();
    const off = keepData({ kv: k, daemon: 'ws://m', store: s, qc });
    const file = { mime: 'image/png', parts: [new Uint8Array(400_000).fill(137)] };
    qc.setQueryData(['file.get', 'ws://m', 'lead', 'a.png', false], { mime: 'image/png', size: 400_000, file });
    qc.setQueryData(qk.agents('ws://m'), { agents: [{ key: 'lead' }] });
    vi.advanceTimersByTime(31_000);
    off();
    vi.useRealTimers();
    const kept = [...k.m.values()].join();
    expect(kept).toContain('agents');
    expect(kept).not.toContain('"1":137');
  });
});
