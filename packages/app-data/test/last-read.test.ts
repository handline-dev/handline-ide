import { describe, expect, it, vi } from 'vitest';
import { Store } from '@handline/app-core/shared';
import type { DaemonClient } from '@handline/client';
import { keepData, makeQueryClient, restoreKept } from '#src/index.ts';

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
});
