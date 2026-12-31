import { act, createRef } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { MarkdownEditor, type EditorHandle } from '#src/editor/MarkdownEditor.tsx';
import type { DocSource, SyncStatus } from '#src/editor/source.ts';

let root: Root;
const el = document.createElement('div');
beforeEach(() => {
  vi.useFakeTimers();
  document.body.append(el);
  root = createRoot(el);
});
afterEach(async () => {
  await act(async () => root.unmount());
  el.remove();
  vi.useRealTimers();
});

const wait = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

async function open(source: DocSource) {
  const ref = createRef<EditorHandle>();
  const statuses: SyncStatus[] = [];
  await act(async () => root.render(<MarkdownEditor ref={ref} source={source} rich={false} hint="" onStatus={(s) => statuses.push(s)} />));
  await wait(0);
  const view = ref.current!.view!;
  const type = (text: string) =>
    act(() => view.dispatch({ changes: { from: view.state.doc.length, insert: text }, userEvent: 'input.type' }));
  return { view, type, last: () => statuses.at(-1) };
}

const stale = new Error('stale');

function file() {
  const disk = { text: 'a', etag: '1' };
  const read = vi.fn(async () => ({ ...disk }));
  const write = vi.fn(async (text: string, etag: string) => {
    if (etag !== disk.etag) throw stale;
    Object.assign(disk, { text, etag: `${disk.etag}+` });
    return { etag: disk.etag };
  });
  return { disk, read, write, source: { kind: 'file', read, write, isStale: (e) => e === stale } satisfies DocSource };
}

it.each(['fails', 'brings the same version'])('stops after a stale save when the reread %s, and saves on a later edit', async (how) => {
  const f = file();
  const { view, type, last } = await open(f.source);
  if (how === 'fails') f.read.mockRejectedValue(new Error('gone'));
  else f.read.mockResolvedValue({ text: 'a', etag: '1' });
  f.disk.etag = '2';
  await type('b');
  await wait(10_000);
  expect(f.write).toHaveBeenCalledTimes(1);
  // The opening read, the one after the refusal, and the five polls of ten seconds.
  expect(f.read.mock.calls.length).toBeLessThanOrEqual(7);
  expect(last()).toEqual({ failed: 'stale', unsent: true });
  expect(view.state.doc.toString()).toBe('ab');

  f.read.mockImplementation(async () => ({ ...f.disk }));
  await type('c');
  await wait(1000);
  expect(f.disk.text).toBe('abc');
  expect(last()).toBe('saved');
});

it('merges and saves after a stale save whose reread brings a newer version', async () => {
  const f = file();
  const { type, last } = await open(f.source);
  Object.assign(f.disk, { text: 'za', etag: '2' });
  await type('b');
  await wait(1000);
  expect(f.disk.text).toBe('zab');
  expect(f.write).toHaveBeenCalledTimes(2);
  expect(last()).toBe('saved');
});

it.each(['fails', 'brings nothing'])('stops after a push is behind when the pull %s, and pushes on a later edit', async (how) => {
  const behind = new Error('behind');
  const push = vi.fn(async (): Promise<number> => Promise.reject(behind));
  const pull = vi.fn(async () => {
    if (how === 'fails') throw new Error('gone');
    return { version: 0, updates: [] };
  });
  const { view, type, last } = await open({
    kind: 'shared',
    open: async () => ({ doc: 'd', version: 0, text: 'a' }),
    push,
    pull,
    hold: () => () => {},
    listen: () => () => {},
    refusal: (e) => (e === behind ? 'behind' : null),
  });
  await type('b');
  await wait(10_000);
  expect(push).toHaveBeenCalledTimes(1);
  expect(pull).toHaveBeenCalledTimes(1);
  expect(last()).toEqual({ failed: 'behind', unsent: true });
  expect(view.state.doc.toString()).toBe('ab');

  await type('c');
  await wait(1000);
  expect(push).toHaveBeenCalledTimes(2);
});

const later = <T,>(ms: number, value: T) => new Promise<T>((done) => setTimeout(() => done(value), ms));

it('writes the text once when a poll falls during a slow resend', async () => {
  const f = file();
  const { view, type } = await open(f.source);
  Object.assign(f.disk, { text: 'za', etag: '2' });
  const write = f.write.getMockImplementation()!;
  // The first write is refused as stale; the resend reaches the disk at once and answers late.
  f.write.mockImplementationOnce(write).mockImplementationOnce(async (text, etag) => later(5000, await write(text, etag)));
  await type('b');
  await wait(20_000);
  expect(view.state.doc.toString()).toBe('zab');
  expect(f.disk.text).toBe('zab');
});

it('keeps the saved text when a read from before the save ends after it', async () => {
  const f = file();
  const { view, type } = await open(f.source);
  f.read.mockImplementationOnce(() => later(3000, { ...f.disk }));
  await wait(2000);
  await type('b');
  // Just after the late read ends, before the next poll could put the text back.
  await wait(3500);
  expect(view.state.doc.toString()).toBe('ab');
  expect(f.disk.text).toBe('ab');
});

it('spaces out the retries of a failing save, and saves without an edit once writing works', async () => {
  const f = file();
  const { view, type, last } = await open(f.source);
  const write = f.write.getMockImplementation()!;
  f.write.mockRejectedValue(new Error('offline'));
  await type('b');
  await wait(120_000);
  expect(f.write.mock.calls.length).toBeLessThanOrEqual(10);
  expect(last()).toEqual({ failed: 'offline' });
  expect(view.state.doc.toString()).toBe('ab');

  f.write.mockImplementation(write);
  await wait(30_000);
  expect(f.disk.text).toBe('ab');
  expect(last()).toBe('saved');
});

/** The next write reaches the disk and its reply is lost. */
function loseReply(f: ReturnType<typeof file>) {
  const write = f.write.getMockImplementation()!;
  f.write.mockImplementationOnce(async (text, etag) => {
    await write(text, etag);
    throw new Error('dropped');
  });
}

it('writes the text once when a save lands and its reply is lost', async () => {
  const f = file();
  const { view, type, last } = await open(f.source);
  loseReply(f);
  await type('b');
  await wait(10_000);
  expect(view.state.doc.toString()).toBe('ab');
  expect(f.disk.text).toBe('ab');
  expect(last()).toBe('saved');
});

it('writes the text once when the save after a lost reply fails before the disk', async () => {
  const f = file();
  const { view, type, last } = await open(f.source);
  f.read.mockRejectedValue(new Error('offline'));
  loseReply(f);
  await type('b');
  await wait(700);
  f.write.mockRejectedValueOnce(new Error('offline'));
  await type('c');
  await wait(700);
  f.read.mockImplementation(async () => ({ ...f.disk }));
  await wait(20_000);
  expect(view.state.doc.toString()).toBe('abc');
  expect(f.disk.text).toBe('abc');
  expect(last()).toBe('saved');
});

it("keeps both edits when a save never landed and someone else's is read", async () => {
  const f = file();
  const { view, type } = await open(f.source);
  f.write.mockRejectedValueOnce(new Error('offline'));
  await type('b');
  await wait(700);
  Object.assign(f.disk, { text: 'za', etag: '2' });
  await wait(20_000);
  expect(view.state.doc.toString()).toBe('zab');
  expect(f.disk.text).toBe('zab');
});
