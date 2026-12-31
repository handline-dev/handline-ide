import { act } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { setup } from '@handline/fake-daemon/helpers';
import { RpcError } from '@handline/client';
import { Store } from '@handline/app-core/shared';
import { rememberAttachment } from '#src/attachments.ts';
import { keepData, makeQueryClient, restoreKept, useChat, useChatActions, useImageDrafts } from '#src/index.ts';
import { forgetRow, operationOf, setFileMaker } from '#src/send-ops.ts';
import { DAEMON, mount, probe, unmount, until } from '#test/harness.tsx';

afterEach(unmount);
const AUD = 'handline.auditor'; // a structured session in the fake daemon

async function connected(seed?: (s: ReturnType<typeof setup>) => void) {
  const s = setup();
  seed?.(s);
  const store = new Store(s.client);
  await store.start();
  const v = probe(() => ({ chat: useChat(AUD), act: useChatActions(AUD) }));
  await mount(store, v.node);
  await until(() => v.get().chat.status === 'ready', 'the conversation');
  const rows = (body: string) => v.get().chat.messages.filter((m) => m.body === body);
  const sends = (spy: { mock: { calls: unknown[][] } }) =>
    spy.mock.calls.filter((c) => c[0] === 'chat.send').map((c) => (c[1] as { request_id: string }).request_id);
  return { ...s, store, v, rows, sends };
}

describe('send as one operation with a receipt', () => {
  it('a refused send is retried as a new operation, since the daemon never sends a refused one again', async () => {
    const { store, daemon, v, rows, sends } = await connected();
    const spy = vi.spyOn(store.client, 'call');
    daemon.knobs.refuse({ method: 'chat.send', gate: 'state', reason: 'no' });
    act(() => v.get().act.send('again'));
    await until(() => rows('again')[0]?.state === 'failed', 'the failed row');
    daemon.knobs.clear();
    act(() => v.get().act.retry(rows('again')[0].id));
    await until(() => rows('again').length === 1 && rows('again')[0].id > 0, 'the numbered row');
    const [first, retry] = sends(spy);
    expect(retry).not.toBe(first);
  });

  it('a message the daemon numbered and then took back is there again as failed', async () => {
    const { store, daemon, v, rows } = await connected();
    const call = store.client.call.bind(store.client);
    let refuse = () => {};
    const held = new Promise<never>((_, reject) => {
      refuse = () => reject(new RpcError('refused', 'not typed in time', { gate: 'state', reason: 'not typed in time' }));
    });
    vi.spyOn(store.client, 'call').mockImplementation(((method: never, p: never) =>
      method === 'chat.send' ? call(method, p).then(() => held) : call(method, p)) as never);
    act(() => v.get().act.send('late'));
    await until(() => (rows('late')[0]?.id ?? 0) > 0, 'its number, by the event');
    const m = daemon.chat.find(rows('late')[0].id);
    act(() => daemon.chat.change(m, { landing: 'withdrawn', state: 'withdrawn' }));
    await until(() => rows('late').length === 0, 'the line taken back');
    act(() => refuse());
    await until(() => rows('late')[0]?.state === 'failed', 'the failed row');
    expect(rows('late')).toHaveLength(1);
    expect(rows('late')[0].sending_reason).toBe('not typed in time');
    expect(store.error).toBeNull();
  });

  it('a send refused to a chat that was not read says so in the error line', async () => {
    const { store, daemon } = await connected();
    const other = probe(() => useChatActions('handline.architect')); // local-ref-ok: a fake agent
    await mount(store, other.node);
    daemon.knobs.refuse({ method: 'chat.send', gate: 'state', reason: 'no' });
    act(() => other.get().send('unseen'));
    await until(() => store.error !== null, 'the error line');
    expect(store.error).toBe("Couldn't send: no");
  });

  it('Try again on the error line sends it as a new operation', async () => {
    const { store, daemon, sends } = await connected();
    const other = probe(() => useChatActions('handline.architect')); // local-ref-ok: a fake agent
    await mount(store, other.node);
    const spy = vi.spyOn(store.client, 'call');
    daemon.knobs.refuse({ method: 'chat.send', gate: 'state', reason: 'no', hint: undefined, times: 1 });
    let again: (() => void) | undefined;
    store.onNotice((n) => (again = n.retry));
    act(() => other.get().send('once more'));
    await until(() => store.error !== null, 'the error line');
    act(() => again?.());
    await until(() => sends(spy).length === 2, 'the second send');
    const [first, second] = sends(spy);
    expect(second).not.toBe(first);
  });

  it('a failed message stays through a new read of the chat, until it is discarded', async () => {
    const { daemon, v, rows } = await connected();
    daemon.knobs.latency(100);
    act(() => v.get().chat.refetch());
    daemon.knobs.refuse({ method: 'chat.send', gate: 'state', reason: 'no', hint: undefined, times: 1 });
    act(() => v.get().act.send('kept'));
    await until(() => rows('kept')[0]?.state === 'failed', 'the failed row');
    await act(() => new Promise((r) => setTimeout(r, 400)));
    expect(rows('kept')).toHaveLength(1);
    daemon.knobs.latency(0);
    act(() => v.get().act.discard(rows('kept')[0].id));
    act(() => v.get().chat.refetch());
    await act(() => new Promise((r) => setTimeout(r, 100)));
    expect(rows('kept')).toHaveLength(0);
  });

  it('a failed message is there after a restart, and its Retry sends the same operation with its task', async () => {
    const { store, v, rows } = await connected();
    const m = new Map<string, string>();
    const kv = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, x: string) => void m.set(k, x) };
    const call = store.client.call.bind(store.client);
    let lost = true;
    const spy = vi
      .spyOn(store.client, 'call')
      .mockImplementation(((method: never, p: never) =>
        method === 'chat.send' && lost ? Promise.reject(new RpcError('transport', 'closed')) : call(method, p)) as never);
    const stop = keepData({ kv, daemon: DAEMON, store, qc: makeQueryClient() });
    act(() => v.get().act.send('brief', { task: { title: 'Fix' } }));
    act(() => v.get().act.send('dropped'));
    await until(() => rows('brief')[0]?.state === 'failed' && rows('dropped')[0]?.state === 'failed', 'the failed rows');
    act(() => v.get().act.discard(rows('dropped')[0].id));
    stop();
    forgetRow(rows('brief')[0].id); // the memory a restart loses
    await unmount();

    const qc = makeQueryClient();
    restoreKept({ kv, daemon: DAEMON, store, qc });
    await mount(store, v.node, qc);
    await until(() => v.get().chat.status === 'ready' && rows('brief').length === 1, 'the failed row again');
    expect(rows('dropped')).toHaveLength(0);
    lost = false;
    act(() => v.get().act.retry(rows('brief')[0].id));
    const sent = () =>
      spy.mock.calls.filter((c) => c[0] === 'chat.send').map((c) => c[1] as { body: string; request_id: string; task?: { title: string } });
    await until(() => sent().length === 3, 'the retry');
    expect(sent()[2]).toEqual(sent()[0]);
    expect(sent()[2].task).toEqual({ title: 'Fix' });
  });

  it('a message keeps its picture through one failed retry after another', async () => {
    const { daemon, v, rows } = await connected();
    rememberAttachment({ id: 'a1', name: 'a.png', mime: 'image/png', bytes: 3 });
    daemon.knobs.refuse({ method: 'chat.send', gate: 'state', reason: 'no' });
    act(() => v.get().act.send('look', { attachments: ['a1'] }));
    for (let n = 0; n < 2; n++) {
      await until(() => rows('look')[0]?.state === 'failed', 'the failed row');
      expect(rows('look')[0].attachments?.map((a) => a.id)).toEqual(['a1']);
      const id = rows('look')[0].id;
      act(() => v.get().act.retry(id));
      await until(() => rows('look').length === 1 && rows('look')[0].id !== id, 'its new row');
    }
  });

  it('a message whose files are still being made shows at once, and goes with them once they are', async () => {
    const { store, v, rows } = await connected();
    const spy = vi.spyOn(store.client, 'call');
    const sent = () => spy.mock.calls.filter((c) => c[0] === 'chat.send').map((c) => c[1] as { attachments?: string[] });
    const file = (id: string) => ({ id, name: `${id}.png`, mime: 'image/png', bytes: 3 });
    const ids = () => rows('marked')[0]?.attachments?.map((a) => a.id);
    rememberAttachment(file('plain'));
    let made: (ok: boolean) => void = () => {};
    const make = () =>
      new Promise<ReturnType<typeof file>[]>((ok, no) => (made = (x) => (x ? ok([file('drawn')]) : no(new Error('unread')))));
    const off = setFileMaker(DAEMON, make);
    act(() => v.get().act.send('marked', { attachments: ['plain'], makeFrom: { marks: 1 } }));
    await until(() => rows('marked').length === 1, 'the row before its files');
    expect(rows('marked')[0].id).toBeLessThan(0);
    expect(ids()).toEqual(['plain']);
    expect(sent()).toEqual([]);
    act(() => made(false));
    await until(() => rows('marked')[0].state === 'failed', 'the failed row');
    expect(operationOf(rows('marked')[0].id)?.makeFrom).toEqual({ marks: 1 });
    act(() => v.get().act.retry(rows('marked')[0].id));
    await until(() => rows('marked')[0]?.state === 'queued', 'the row again');
    expect(ids()).toEqual(['plain']);
    act(() => made(true));
    await until(() => ids()?.[0] === 'drawn', 'the made file on the row');
    await until(() => sent().length === 1, 'the send');
    expect(sent()[0].attachments).toEqual(['drawn']);
    off();
  });

  it('keeps a draft through a failed send and retry, then gives it back on Discard', async () => {
    const { client, daemon } = setup();
    const store = new Store(client);
    await store.start();
    const v = probe(() => ({
      chat: useChat(AUD),
      actions: useChatActions(AUD),
      box: useImageDrafts({ box: 'discard-row', anyFile: true }),
    }));
    await mount(store, v.node);
    await until(() => v.get().chat.status === 'ready', 'the conversation');
    act(() => void v.get().box.add([{ blob: new Blob(['x']), name: 'note.txt', mime: 'text/plain', preview: '' }]));
    await until(() => v.get().box.ids.length === 1, 'the uploaded file');
    daemon.knobs.refuse({ method: 'chat.send', gate: 'state', reason: 'no' });
    act(() => {
      v.get().actions.send('discard me', { attachments: v.get().box.ids });
      v.get().box.clear();
    });
    const failed = () => v.get().chat.messages.find((message) => message.body === 'discard me' && message.state === 'failed');
    await until(failed, 'the first failed send');
    const first = failed()!.id;
    act(() => v.get().actions.retry(first));
    await until(() => failed() && failed()!.id !== first, 'the failed retry');
    expect(daemon.uploads.count).toBe(1);
    act(() => v.get().actions.discard(failed()!.id));
    await until(() => !failed() && daemon.uploads.count === 0, 'the row and its upload discarded');
  });

  it('a send whose answer was lost is retried under the same operation id, so it cannot go twice', async () => {
    const { store, v, rows, sends } = await connected();
    const call = store.client.call.bind(store.client);
    let lost = false;
    const spy = vi.spyOn(store.client, 'call').mockImplementation(((method: never, p: never) => {
      if (method !== 'chat.send' || lost) return call(method, p);
      lost = true;
      return Promise.reject(new RpcError('transport', 'closed'));
    }) as never);
    act(() => v.get().act.send('again'));
    await until(() => rows('again')[0]?.state === 'failed', 'the failed row');
    expect(rows('again')[0].sending_reason).toBe('');
    act(() => v.get().act.retry(rows('again')[0].id));
    await until(() => rows('again').length === 1 && rows('again')[0].id > 0, 'the numbered row');
    const [first, retry] = sends(spy);
    expect(retry).toBe(first);
  });

  it("a send's waiting row goes only in the chat of the agent it is said to", async () => {
    const { store, daemon } = await connected();
    const other = 'handline.architect';
    const v = probe(() => ({ aud: useChat(AUD), arch: useChat(other), act: useChatActions(other) }));
    await mount(store, v.node);
    await until(() => v.get().aud.status === 'ready' && v.get().arch.status === 'ready', 'both conversations');
    daemon.knobs.latency(300);
    act(() => v.get().act.send('for the architect'));
    await until(() => v.get().arch.messages.some((m) => m.body === 'for the architect'), 'the row at once');
    expect(v.get().aud.messages.some((m) => m.body === 'for the architect')).toBe(false);
    daemon.knobs.latency(0);
  });

  it('a reply to an agent reply shows its quote at once, and a retry keeps parent_item', async () => {
    const { store, daemon, v, rows } = await connected((s) =>
      s.daemon.chat.seedItem(AUD, { kind: 'reply', text: 'I would cut the third gap.' }),
    );
    const item = v.get().chat.items.find((i) => i.kind === 'reply')!;
    const spy = vi.spyOn(store.client, 'call');
    daemon.knobs.refuse({ method: 'chat.send', gate: 'state', reason: 'no', hint: undefined, times: 1 });
    act(() => v.get().act.send('why', { parent_item: item.id }));
    await until(() => rows('why')[0]?.state === 'failed', 'the failed row');
    expect(rows('why')[0].parent_item).toEqual({ id: item.id, text: item.text });
    act(() => v.get().act.retry(rows('why')[0].id));
    await until(() => (rows('why')[0]?.id ?? 0) > 0, 'sent');
    const calls = spy.mock.calls.filter((c) => c[0] === 'chat.send').map((c) => c[1] as { parent_item?: number });
    expect(calls.map((c) => c.parent_item)).toEqual([item.id, item.id]);
    expect(rows('why')[0].parent_item?.text).toBe(item.text);
  });

  it('delivery goes into chat.send, and a retry repeats it', async () => {
    const { store, daemon, v, rows } = await connected();
    const spy = vi.spyOn(store.client, 'call');
    daemon.knobs.refuse({ method: 'chat.send', gate: 'state', reason: 'no', hint: undefined, times: 1 });
    act(() => v.get().act.send('now please', { delivery: 'now' }));
    await until(() => rows('now please')[0]?.state === 'failed', 'the failed row');
    act(() => v.get().act.retry(rows('now please')[0].id));
    await until(() => (rows('now please')[0]?.id ?? 0) > 0, 'sent');
    const calls = spy.mock.calls.filter((c) => c[0] === 'chat.send').map((c) => c[1] as { delivery?: string });
    expect(calls.map((c) => c.delivery)).toEqual(['now', 'now']);
  });

  it('a task goes into chat.send, a retry repeats it, and the sent task leaves the chat for its card', async () => {
    const { store, daemon, v, rows } = await connected();
    const spy = vi.spyOn(store.client, 'call');
    daemon.knobs.refuse({ method: 'chat.send', gate: 'state', reason: 'no', hint: undefined, times: 1 });
    act(() => v.get().act.send('Fix the gap\nthe brief', { task: { title: 'Fix the gap' } }));
    await until(() => rows('Fix the gap\nthe brief')[0]?.state === 'failed', 'the failed row');
    act(() => v.get().act.retry(rows('Fix the gap\nthe brief')[0].id));
    await until(
      () => spy.mock.calls.filter((c) => c[0] === 'chat.send').length === 2 && rows('Fix the gap\nthe brief').length === 0,
      'sent',
    );
    const calls = spy.mock.calls.filter((c) => c[0] === 'chat.send').map((c) => c[1] as { task?: { title: string } });
    expect(calls.map((c) => c.task)).toEqual([{ title: 'Fix the gap' }, { title: 'Fix the gap' }]);
  });

  it('the row is queued at once and follows the receipt to sent, then confirmed', async () => {
    const { daemon, v, rows } = await connected();
    daemon.knobs.latency(300);
    act(() => v.get().act.send('hello'));
    await until(() => rows('hello').length === 1, 'the row at once');
    expect(rows('hello')[0]).toMatchObject({ landing: 'queued' });
    await until(() => rows('hello')[0]?.receipt?.state === 'sent', 'sent');
    expect(rows('hello')[0].id).toBeGreaterThan(0);
    daemon.knobs.latency(0);
    act(() => void daemon.chat.tick());
    await until(() => rows('hello')[0]?.receipt?.state === 'confirmed', 'confirmed');
    expect(rows('hello')[0].landing).toBe('delivered');
    expect(rows('hello')).toHaveLength(1);
  });

  it('two messages with the same text are two operations, even while the first is in flight', async () => {
    const { store, daemon, v, rows, sends } = await connected();
    const spy = vi.spyOn(store.client, 'call');
    daemon.knobs.latency(200);
    act(() => v.get().act.send('yes'));
    act(() => v.get().act.send('yes'));
    await until(() => rows('yes').length === 2 && rows('yes').every((m) => m.id > 0), 'both numbered');
    expect(new Set(sends(spy)).size).toBe(2);
  });

  it('a discarded failed send leaves nothing behind: the same text sent again is a new operation', async () => {
    const { store, daemon, v, rows, sends } = await connected();
    const spy = vi.spyOn(store.client, 'call');
    daemon.knobs.refuse({ method: 'chat.send', gate: 'state', reason: 'no', hint: undefined, times: 1 });
    act(() => v.get().act.send('nope'));
    await until(() => rows('nope')[0]?.state === 'failed', 'the failed row');
    act(() => v.get().act.discard(rows('nope')[0].id));
    act(() => v.get().act.send('nope'));
    await until(() => (rows('nope')[0]?.id ?? 0) > 0, 'sent');
    const [first, second] = sends(spy);
    expect(second).not.toBe(first);
  });

  it('a message lost after it was written is unknown, is not sent again, and a new send is a new operation', async () => {
    const { store, daemon, v, rows, sends } = await connected();
    act(() => v.get().act.send('in flight'));
    await until(() => rows('in flight')[0]?.receipt?.state === 'sent', 'sent');
    const spy = vi.spyOn(store.client, 'call');
    act(() => daemon.chat.lose(AUD));
    act(() => void daemon.chat.tick());
    await until(() => rows('in flight')[0]?.receipt?.state === 'unknown', 'unknown');
    expect(rows('in flight')[0]).toMatchObject({ landing: 'typed' });
    await new Promise((r) => setTimeout(r, 50));
    expect(sends(spy)).toEqual([]);
    act(() => v.get().act.send('in flight'));
    await until(() => rows('in flight').length === 2, 'the second, new message');
    expect(new Set(sends(spy)).size).toBe(1);
  });

  it('a queued message is withdrawn without confirm and leaves the conversation', async () => {
    const { daemon, v, rows } = await connected();
    act(() => daemon.chat.setTurn(AUD, { running: true }));
    act(() => v.get().act.send('oops'));
    await until(() => rows('oops')[0]?.receipt?.state === 'queued', 'queued');
    await act(() => v.get().act.cancel(rows('oops')[0].id));
    await until(() => rows('oops').length === 0, 'withdrawn');
  });

  it('a message the daemon takes back leaves the conversation by its removal event', async () => {
    const { daemon, v, rows } = await connected();
    act(() => v.get().act.send('taken back'));
    await until(() => (rows('taken back')[0]?.id ?? 0) > 0, 'the numbered row');
    const m = daemon.chat.find(rows('taken back')[0].id);
    act(() => daemon.chat.change(m, { landing: 'withdrawn', state: 'withdrawn' }));
    await until(() => rows('taken back').length === 0, 'removed');
  });

  it('send now writes a queued message: its receipt goes to sent', async () => {
    const { daemon, v, rows } = await connected();
    act(() => daemon.chat.setTurn(AUD, { running: true }));
    act(() => v.get().act.send('hurry'));
    await until(() => rows('hurry')[0]?.receipt?.state === 'queued', 'queued');
    act(() => v.get().act.sendNow(rows('hurry')[0].id));
    await until(() => rows('hurry')[0]?.receipt?.state === 'sent', 'sent');
    await until(() => rows('hurry')[0]?.landing === 'typed', 'typed'); // its own event, which may land a frame after the receipt's
  });
});
