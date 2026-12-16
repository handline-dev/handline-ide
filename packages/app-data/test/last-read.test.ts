import { describe, expect, it, vi } from 'vitest';
import { Store } from '@handline/app-core/shared';
import type { DaemonClient } from '@handline/client';
import { keepData, makeQueryClient, qk, restoreKept } from '#src/index.ts';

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
    expect(qc2.getQueryData(['ws://m', 'agents'])).toEqual([{ name: 'lead' }]);
    expect(restoreKept({ kv: k, daemon: 'ws://other', store: store(), qc: makeQueryClient() })).toBe(false);
    vi.useRealTimers();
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
    expect(kept).not.toContain('137');
  });
});
