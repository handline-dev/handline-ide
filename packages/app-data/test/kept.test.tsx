// What the cache must never lose: a message, a comment or a setting changed while a read or another write of the same entry is out.
import { act } from 'react';
import { InfiniteQueryObserver, QueryClient, QueryObserver } from '@tanstack/react-query';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import type { Event as WireEvent } from '@handline/client';
import { EVENT_REQUIRED } from '#src/generated/reads.ts';
import { applyEvent, qk, resync, useWrite, type Ctx, type Key } from '#src/index.ts';
import { DAEMON as D, mount, openStore, probe, refuse, sleep, stubClient, unmount, until } from '#test/harness.tsx';

afterEach(unmount);

function answers() {
  const out: { resolve: (v: unknown) => void; reject: (e: unknown) => void; params: Record<string, unknown> }[] = [];
  const ask = (params: Record<string, unknown> = {}) =>
    new Promise<unknown>((resolve, reject) => void out.push({ resolve, reject, params }));
  return { out, ask };
}
const nulls = (type: string) => Object.fromEntries((EVENT_REQUIRED[type] ?? []).map((f) => [f, null]));
/** An event, what the contract requires of it that the test does not name filled with null. */
const event = (type: string, topic: string, over: { data: object; agent?: string; cursor?: number }) => {
  const base = { cursor: 1, type, topic, at: 't', actor: null, agent: null, title: null, target: null };
  return { ...base, ...over, data: { ...nulls(type), ...over.data } } as WireEvent;
};
const msg = (id: number, body = `m${id}`) => ({ id, body, from: 'me', to: 'a', state: 'queued', tasks: [] });
const rows = (messages: (object | number)[]) => messages.map((m) => (typeof m === 'number' ? msg(m) : m));
const chat = (...messages: (object | number)[]) => ({
  pages: [{ messages: rows(messages), items: [], tasks: [], more: false, cursor: 1 }],
  pageParams: [undefined],
});
const CHAT = qk.chatPage(D, 'a');
const bodies = (qc: QueryClient, key: Key = CHAT) =>
  qc.getQueryData<{ pages: { messages: { body: string }[] }[] }>(key)!.pages.flatMap((p) => p.messages.map((m) => m.body));
const said = (m: object | number, cursor: number) => event('chat.line', 'chat', { agent: 'a', data: { message: rows([m])[0] }, cursor });
const TASK = { id: 7, title: 't', state: 'queued', from: 'me', to: 'a', parent: null };
const changed = event('task.changed', 'tasks', { data: TASK, cursor: 5 });

describe('an event', () => {
  let c: Ctx;
  let qc: QueryClient;
  beforeEach(() => {
    qc = new QueryClient();
    c = { qc, d: D, me: 'me', author: 'me', now: 't' };
  });
  const apply = (e: WireEvent) => applyEvent(c, e);
  const say = (m: object | number, cursor: number) => apply(said(m, cursor));
  /** The open chat, its reads waiting for the test. */
  function openChat() {
    const reads = answers();
    const obs = new InfiniteQueryObserver(qc, {
      queryKey: CHAT,
      queryFn: () => reads.ask(),
      staleTime: Infinity,
      initialPageParam: undefined as number | undefined,
      getNextPageParam: () => 1,
    });
    const off = obs.subscribe(() => {});
    return { obs, off, out: reads.out };
  }
  const page = (cursor: number, ...messages: (object | number)[]) => ({
    messages: rows(messages),
    items: [],
    tasks: [],
    more: true,
    cursor,
  });

  it('leaves a stale entry stale, so opening it reads what the gap held', () => {
    qc.setQueryData(CHAT, chat(1));
    qc.setQueryData(qk.status(D), { alive: false });
    const list = [...qk.tasks(D), { state: 'open' }];
    qc.setQueryData(list, { items: [], more: false });
    resync(qc, D);
    say(3, 9);
    apply(event('status.changed', 'status', { data: { alive: true } }));
    apply(changed);
    expect(bodies(qc)).toEqual(['m1', 'm3']);
    expect(qc.getQueryData<{ items: unknown[] }>(list)!.items).toHaveLength(1);
    for (const k of [CHAT, qk.status(D), list]) expect(qc.getQueryState(k)!.isInvalidated, JSON.stringify(k)).toBe(true);
  });

  it('newer than the answer of a read that was out is still there after the answer, and one the answer holds is not laid again', async () => {
    const { off, out } = openChat();
    out[0].resolve(page(1, 1));
    await sleep(0);
    resync(qc, D);
    say(msg(2, 'old words'), 2);
    say(3, 4);
    const older = page(3, 1, msg(2, 'new words'));
    out[1].resolve(older);
    await sleep(0);
    expect(bodies(qc)).toEqual(['m1', 'new words', 'm3']);
    off();
  });

  it('that comes while the first read, or an older page, is out is there after it', async () => {
    const { obs, off, out } = openChat();
    say(5, 2);
    out[0].resolve(page(1, 4));
    await sleep(0);
    expect(bodies(qc)).toEqual(['m4', 'm5']);
    void obs.fetchNextPage();
    say(6, 3);
    out[1].resolve(page(3, 1));
    await sleep(0);
    expect(bodies(qc)).toEqual(['m4', 'm5', 'm6', 'm1']);
    off();
  });

  it('that puts a task in a list being read leaves it there after the answer', async () => {
    const key = [...qk.tasks(D), { state: 'open' }];
    const reads = answers();
    const obs = new QueryObserver(qc, { queryKey: key, queryFn: () => reads.ask() });
    const off = obs.subscribe(() => {});
    apply(changed);
    reads.out[0].resolve({ items: [], more: false, cursor: 4 });
    await sleep(0);
    expect(qc.getQueryData<{ items: { id: number }[] }>(key)!.items.map((t) => t.id)).toEqual([7]);
    off();
  });
});

describe('writes', () => {
  /** A hook for `method`, its calls and the open reads of `key` both waiting for the test. */
  async function writing<const M extends 'task.comment.add' | 'setting.set' | 'chat.send' | 'task.new'>(
    method: M,
    key: Key,
    seed: unknown,
  ) {
    const calls = answers();
    const reads = answers();
    const stub = stubClient((_m, params) => calls.ask(params));
    const w = probe(() => useWrite(method));
    const { qc } = await mount(openStore(stub), w.node);
    const obs = new QueryObserver(qc, { queryKey: key, queryFn: () => reads.ask(), initialData: seed, staleTime: Infinity });
    const off = obs.subscribe(() => {});
    const write = (...params: object[]) => act(() => params.forEach((p) => w.get().mutate(p as never)));
    return { qc, stub, off, write, calls: calls.out, reads: reads.out, data: <T,>() => qc.getQueryData<T>(key)! };
  }
  type Detail = { comments: { id: number; text: string }[] };
  const detail = { id: 7, comments: [{ id: 1, task: 7, author: 'me', at: 't', text: 'old' }] };
  const texts = (d: Detail) => d.comments.map((m) => m.text);

  it('a comment on its way stays while another change of its task comes: the task is read when the comment is in', async () => {
    const t = await writing('task.comment.add', qk.task(D, 7), detail);
    t.write({ task: 7, text: 'new' });
    await until(() => t.calls.length === 1, 'the call');
    act(() => t.stub.emit(changed));
    await sleep(10);
    const opened = new QueryObserver(t.qc, { queryKey: qk.task(D, 7), staleTime: Infinity });
    opened.subscribe(() => {})();
    expect(t.reads).toHaveLength(0);
    expect(texts(t.data<Detail>())).toEqual(['old', 'new']);
    t.calls[0].resolve({ comment: 2 });
    await until(() => t.reads.length === 1, 'the read after the comment');
    t.off();
  });

  it('two comments on their way each take their own number, and one that wrote none takes only its own row away', async () => {
    const t = await writing('task.comment.add', qk.task(D, 7), detail);
    t.write({ task: 7, text: 'one' }, { task: 7, text: 'two' }, { task: 7, text: 'three' });
    await until(() => t.calls.length === 3, 'the calls');
    t.calls[1].resolve({ comment: 12 });
    t.calls[2].resolve({});
    await sleep(10);
    expect(texts(t.data<Detail>())).toEqual(['old', 'one', 'two']);
    t.calls[0].resolve({ comment: 11 });
    await sleep(10);
    expect(t.data<Detail>().comments.map((m) => [m.id, m.text])).toEqual([
      [1, 'old'],
      [11, 'one'],
      [12, 'two'],
    ]);
    t.off();
  });

  it('two tasks on their way each take their own number', async () => {
    const t = await writing('task.new', [...qk.tasks(D), { state: 'open' }], { items: [], more: false });
    t.write({ owner: 'a', title: 'one', body: '' }, { owner: 'a', title: 'two', body: '' });
    await until(() => t.calls.length === 2, 'the calls');
    t.calls[1].resolve({ task: 12 });
    t.calls[0].resolve({ task: 11 });
    await sleep(10);
    const rows = t.data<{ items: { id: number; title: string }[] }>().items.map((x) => [x.title, x.id]);
    expect(rows).toEqual([
      ['two', 12],
      ['one', 11],
    ]);
    t.off();
  });

  it('of two messages with the same words, a refusal fails its own', async () => {
    const t = await writing('chat.send', CHAT, chat());
    t.write({ agent: 'a', body: 'yes' }, { agent: 'a', body: 'yes' });
    await until(() => t.calls.length === 2, 'the calls');
    t.calls[0].reject(refuse());
    await sleep(10);
    t.calls[1].resolve({ request: 12 });
    await sleep(10);
    const rows = t.data<{ pages: { messages: { id: number; state: string }[] }[] }>().pages[0].messages;
    expect(rows.map((m) => (m.state === 'failed' ? 'failed' : m.id))).toEqual(['failed', 12]);
    t.off();
  });

  it("the first of two messages with the same words, told by its event and then its reply, leaves the second's row waiting", async () => {
    const t = await writing('chat.send', CHAT, chat());
    t.write({ agent: 'a', body: 'yes' }, { agent: 'a', body: 'yes' });
    await until(() => t.calls.length === 2, 'the calls');
    const first = said(msg(11, 'yes'), 9);
    act(() => t.stub.emit(first));
    t.calls[0].resolve({ request: 11 });
    await sleep(10);
    const ids = t.data<{ pages: { messages: { id: number }[] }[] }>().pages[0].messages.map((m) => m.id);
    expect(ids).toHaveLength(2);
    expect(ids[0]).toBe(11);
    expect(ids[1]).toBeLessThan(0);
    t.off();
  });

  it("a message to one agent leaves another chat's first load going", async () => {
    const t = await writing('chat.send', CHAT, chat());
    const other = answers();
    const obs = new QueryObserver(t.qc, { queryKey: qk.chatPage(D, 'b'), queryFn: () => other.ask() });
    const off = obs.subscribe(() => {});
    t.write({ agent: 'a', body: 'hi' });
    await until(() => t.calls.length === 1, 'the call');
    other.out[0].resolve(chat(4));
    await sleep(10);
    expect(bodies(t.qc, qk.chatPage(D, 'b'))).toEqual(['m4']);
    off();
    t.off();
  });

  const SETTINGS = [...qk.resource(D, 'settings.list'), { agent: 'a' }];
  type List = { settings: { key: string; value: string }[] };
  const list = (effort: string, model: string) => ({
    scope: 'agent',
    target: 'a',
    settings: [
      { key: 'effort', value: effort, default: 'x', differs: true },
      { key: 'model', value: model, default: 'x', differs: true },
    ],
  });
  const both = [
    { key: 'effort', agent: 'a', value: 'high' },
    { key: 'model', agent: 'a', value: 'opus' },
  ];

  it('two settings changed at once are read again once, after the last', async () => {
    const t = await writing('setting.set', SETTINGS, list('low', 'sonnet'));
    t.write(...both);
    await until(() => t.calls.length === 2, 'the calls');
    t.calls[0].resolve({});
    await sleep(10);
    expect(t.reads).toHaveLength(0);
    t.calls[1].resolve({});
    await until(() => t.reads.length === 1, 'the read');
    t.reads[0].resolve(list('high', 'opus'));
    await sleep(10);
    expect(t.reads).toHaveLength(1);
    t.off();
  });

  for (const order of [
    [0, 1],
    [1, 0],
  ])
    it(`two settings both refused go back to what they were (${order[0] ? 'the second' : 'the first'} refused first)`, async () => {
      const t = await writing('setting.set', SETTINGS, list('low', 'sonnet'));
      t.write(...both);
      await until(() => t.calls.length === 2, 'the calls');
      expect(t.data<List>()).toEqual(list('high', 'opus'));
      for (const i of order) {
        t.calls[i].reject(refuse());
        await sleep(10);
      }
      expect(t.data<List>()).toEqual(list('low', 'sonnet'));
      t.off();
    });
});
