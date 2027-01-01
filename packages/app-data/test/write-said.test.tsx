import { act } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { RpcError } from '@handline/client';
import { tellFailedRows, useWrite } from '#src/index.ts';
import { mount, openStore, probe, refuse, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

describe('a write whose screen says its refusal', () => {
  it('says a refusal once, there, and leaves a busy daemon to the store, with Try again', async () => {
    let n = 0;
    const stub = stubClient(() => {
      throw n++ === 0 ? refuse('no') : new RpcError('daemon_busy', 'busy', {});
    });
    const said: unknown[] = [];
    const w = probe(() => useWrite('task.done', undefined, { sayRefused: (e) => said.push(e) }));
    const store = openStore(stub);
    const told: { retry?: () => void }[] = [];
    store.onNotice((notice) => told.push(notice));
    await mount(store, w.node);
    act(() => w.get().mutate({ task: 7 }));
    await until(() => said.length === 1, 'the refusal, on the screen');
    expect(told).toHaveLength(0);
    act(() => w.get().mutate({ task: 7 }));
    await until(() => told.length === 1, 'the busy daemon, from the store');
    expect(told[0]?.retry).toBeDefined();
    expect(said).toHaveLength(1);
  });
});

describe('several rows failing on a busy daemon', () => {
  it('are said in one notice, whose Try again sends every one of them again', () => {
    const store = openStore(stubClient());
    const told: { retry?: () => void }[] = [];
    store.onNotice((notice) => told.push(notice));
    const busy = (row: number) => ({ row, why: new RpcError('daemon_busy', 'busy', {}) });
    const again: number[] = [];
    const failed = [busy(1), { row: 2, why: refuse('no') }, busy(3), busy(4)];
    tellFailedRows(store, 'task.discard', { failed, again: (rows) => again.push(...rows.map((x) => x.row)) });
    expect(told).toHaveLength(1);
    told[0]?.retry?.();
    expect(again).toEqual([1, 3, 4]);
  });
});
