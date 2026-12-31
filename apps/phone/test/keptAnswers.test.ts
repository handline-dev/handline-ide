import { describe, expect, it } from 'vitest';
import { RpcError } from '@handline/client';
import { KeptAnswers, type Call, type KeptAnswer } from '#src/keptAnswers.ts';

function storage() {
  let list: KeptAnswer[] = [];
  return { read: () => list, write: (l: KeptAnswer[]) => void (list = l) };
}
let n = 0;
const newId = () => `op-${++n}`;
const taken: Call = () => Promise.resolve({} as never);
const failing =
  (e: Error): Call =>
  () =>
    Promise.reject(e);
const lost = new RpcError('transport', 'client closed');
const refusal = new RpcError('refused', 'a newer result came');

describe('an answer kept until the daemon answered it', () => {
  it('is in storage with its operation id before it goes, and gone once taken', async () => {
    const store = storage();
    const seen: KeptAnswer[][] = [];
    const call: Call = (_, p) => {
      seen.push(store.read());
      expect((p as { request_id: string }).request_id).toBe(store.read()[0].params.request_id);
      return Promise.resolve({} as never);
    };
    await new KeptAnswers(store, newId).call(call, 'task.ok', { task: 1, ready: 2 });
    expect(seen[0]).toHaveLength(1);
    expect(store.read()).toEqual([]);
  });

  it('is dropped when refused, kept when the connection ended', async () => {
    const store = storage();
    const kept = new KeptAnswers(store, newId);
    await expect(kept.call(failing(refusal), 'task.ok', { task: 1, ready: 2 })).rejects.toBe(refusal);
    expect(store.read()).toEqual([]);
    await expect(kept.call(failing(lost), 'task.ok', { task: 1, ready: 2 })).rejects.toBe(lost);
    expect(store.read()).toHaveLength(1);
  });

  it('is kept from its press, before its call, and once', async () => {
    const store = storage();
    const kept = new KeptAnswers(store, newId);
    const p = kept.pressed('task.comment.add', { task: 1, text: 'yes' });
    expect(store.read().map((x) => x.params)).toEqual([p]);
    await kept
      .call(
        (_, sent) => {
          expect(sent).toEqual(p);
          expect(store.read()).toHaveLength(1);
          return taken('task.comment.add', sent as never);
        },
        'task.comment.add',
        p,
      )
      .catch(() => {});
    expect(store.read()).toEqual([]);
  });

  it('is kept as it went when its params changed since its press', async () => {
    const store = storage();
    const kept = new KeptAnswers(store, newId);
    const p = kept.pressed('chat.send', { agent: 'a', body: 'look', attachments: ['plain'], request_id: 'm' });
    await kept.call(failing(lost), 'chat.send', { ...p, attachments: ['drawn'] }).catch(() => {});
    expect(store.read().map((x) => x.params.attachments)).toEqual([['drawn']]);
  });

  it('is kept when the daemon is of another version', async () => {
    const store = storage();
    const old = new RpcError('protocol', 'newer');
    await expect(new KeptAnswers(store, newId).call(failing(old), 'task.ok', { task: 1, ready: 2 })).rejects.toBe(old);
    expect(store.read()).toHaveLength(1);
  });

  it('leaves every other call alone', async () => {
    const store = storage();
    await expect(new KeptAnswers(store, newId).call(failing(lost), 'task.seen', { task: 1 })).rejects.toBe(lost);
    expect(store.read()).toEqual([]);
  });

  it('goes again at the next start, in order, once, with the id it was pressed with; a refusal is said', async () => {
    const store = storage();
    const before = new KeptAnswers(store, newId);
    await before.call(failing(lost), 'task.ok', { task: 1, ready: 2 }).catch(() => {});
    await before.call(failing(lost), 'task.redo', { task: 3, ready: 4, note: 'again' }).catch(() => {});
    const ids = store.read().map((x) => x.params.request_id);
    const next = new KeptAnswers(store, newId);
    const sent: string[] = [];
    const said: unknown[] = [];
    const call: Call = (method, p) => {
      sent.push(`${method} ${(p as { request_id: string }).request_id}`);
      return method === 'task.redo' ? Promise.reject(refusal) : taken(method, p);
    };
    await next.resend(call, (e) => said.push(e));
    await next.resend(call, (e) => said.push(e));
    expect(sent).toEqual([`task.ok ${ids[0]}`, `task.redo ${ids[1]}`]);
    expect(said).toEqual([refusal]);
    expect(store.read()).toEqual([]);
  });

  it('stays for the start after, when the connection ends again', async () => {
    const store = storage();
    await new KeptAnswers(store, newId).call(failing(lost), 'task.ok', { task: 1, ready: 2 }).catch(() => {});
    await new KeptAnswers(store, newId).resend(failing(lost), () => expect.unreachable());
    expect(store.read()).toHaveLength(1);
  });

  it('skips a discarded message even when it was already loaded for replay', async () => {
    const store = storage();
    const before = new KeptAnswers(store, newId);
    await before.call(failing(lost), 'chat.send', { agent: 'a', body: 'discard me', request_id: 'message' }).catch(() => {});
    const next = new KeptAnswers(store, newId);
    next.abandon('message');
    await next.resend(
      () => expect.unreachable('discarded message was replayed'),
      () => expect.unreachable(),
    );
    expect(store.read()).toEqual([]);
  });
});
