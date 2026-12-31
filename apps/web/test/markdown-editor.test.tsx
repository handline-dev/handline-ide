import { act, createRef } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { MarkdownEditor, type DocSource, type EditorHandle, type SyncStatus } from '#src/editor/MarkdownEditor.tsx';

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
    close: () => {},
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
