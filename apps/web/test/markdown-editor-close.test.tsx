// What is typed still reaches the file when the editor closes or the daemon let the doc go.
import { act, createRef } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { MarkdownEditor, type EditorHandle } from '#src/editor/MarkdownEditor.tsx';
import type { DocSource, SharedSource, SharedUpdate, SyncStatus } from '#src/editor/source.ts';
import { ChangeSet, EditorState } from '@codemirror/state';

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
const later = <T,>(ms: number, value: T) => new Promise<T>((done) => setTimeout(() => done(value), ms));

async function open(source: DocSource) {
  const ref = createRef<EditorHandle>();
  const statuses: SyncStatus[] = [];
  await act(async () => root.render(<MarkdownEditor ref={ref} source={source} rich={false} hint="" onStatus={(s) => statuses.push(s)} />));
  await wait(0);
  const view = ref.current!.view!;
  const type = (text: string) =>
    act(() => view.dispatch({ changes: { from: view.state.doc.length, insert: text }, userEvent: 'input.type' }));
  const close = () => act(async () => root.render(null));
  return { view, type, close, last: () => statuses.at(-1) };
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

const refusals = { behind: new Error('behind'), reopen: new Error('not_found') };
function shared() {
  const d = { id: 'd1', text: 'a', updates: [] as SharedUpdate[], gone: false };
  const take = (us: SharedUpdate[]) => {
    for (const u of us) d.text = ChangeSet.fromJSON(u.changes).apply(textOf(d.text)).toString();
    d.updates.push(...us);
  };
  const push = vi.fn(async (doc: string, version: number, us: SharedUpdate[]) => {
    if (doc !== d.id) throw refusals.reopen;
    if (version !== d.updates.length) throw refusals.behind;
    take(us);
    return d.updates.length;
  });
  const openDoc = vi.fn(async () => {
    if (d.gone) throw new Error('no such file');
    return { doc: d.id, version: d.updates.length, text: d.text };
  });
  const source: SharedSource = {
    kind: 'shared',
    open: openDoc,
    push,
    pull: async (doc, version) => {
      if (doc !== d.id) throw refusals.reopen;
      return { version: d.updates.length, updates: d.updates.slice(version) };
    },
    hold: () => () => {},
    listen: () => () => {},
    refusal: (e) => (e === refusals.behind ? 'behind' : e === refusals.reopen ? 'reopen' : null),
  };
  /** The daemon loads the file again, as after a reconnect. */
  const reload = (text = d.text) => Object.assign(d, { id: `${d.id}+`, text, updates: [] });
  const elsewhere = (text: string) => take([{ client: 'far', changes: ChangeSet.of({ from: 0, insert: text }, d.text.length).toJSON() }]);
  return { d, push, open: openDoc, source, reload, elsewhere };
}
const textOf = (s: string) => EditorState.create({ doc: s }).doc;

it('writes what was typed during a save that is out when the editor closes', async () => {
  const f = file();
  const { type, close } = await open(f.source);
  const write = f.write.getMockImplementation()!;
  f.write.mockImplementationOnce(async (text, etag) => later(2000, await write(text, etag)));
  await type('b');
  await wait(800);
  await type('c');
  await close();
  await wait(5000);
  expect(f.disk.text).toBe('abc');
});

it('lays what was typed over a newer file when the closing write is stale', async () => {
  const f = file();
  const { type, close } = await open(f.source);
  Object.assign(f.disk, { text: 'za', etag: '2' });
  await type('b');
  await close();
  await wait(5000);
  expect(f.disk.text).toBe('zab');
});

it.each(['nothing can be read', 'every write is stale'])('gives up closing when %s', async (how) => {
  const f = file();
  const { type, close } = await open(f.source);
  let etag = 1;
  if (how === 'nothing can be read') f.read.mockRejectedValue(new Error('offline'));
  else f.read.mockImplementation(async () => ({ text: 'a', etag: `n${etag++}` }));
  f.write.mockRejectedValue(stale);
  await type('b');
  await close();
  await wait(60_000);
  expect(f.write.mock.calls.length).toBeGreaterThan(0);
  expect(f.write.mock.calls.length).toBeLessThanOrEqual(3);
});

it('pushes what is left over newer updates when the closing push is behind', async () => {
  const s = shared();
  const { type, close } = await open(s.source);
  s.elsewhere('z');
  await type('b');
  await close();
  await wait(5000);
  expect(s.d.text).toBe('zab');
});

it('pushes what was typed during a push that is out when the editor closes', async () => {
  const s = shared();
  const { type, close } = await open(s.source);
  const push = s.push.getMockImplementation()!;
  s.push.mockImplementationOnce(async (...a) => later(2000, await push(...a)));
  await type('b');
  await wait(800);
  await type('c');
  await close();
  await wait(5000);
  expect(s.d.text).toBe('abc');
});

it('opens the doc again when a push finds it not open, and saves what was typed once', async () => {
  const s = shared();
  const { view, type, last } = await open(s.source);
  s.reload('za');
  await type('b');
  await wait(5000);
  expect(s.d.text).toBe('zab');
  expect(view.state.doc.toString()).toBe('zab');
  expect(last()).toBe('saved');
});

it('does not double a push that was taken but never answered', async () => {
  const s = shared();
  const { view, type } = await open(s.source);
  const push = s.push.getMockImplementation()!;
  s.push.mockImplementationOnce(async (...a) => {
    await push(...a);
    s.reload();
    throw new Error('connection closed');
  });
  await type('b');
  await wait(1000);
  await type('c');
  await wait(5000);
  expect(s.d.text).toBe('abc');
  expect(view.state.doc.toString()).toBe('abc');
});

it('keeps the editor and its text when the file is gone with edits unsent', async () => {
  const s = shared();
  const { view, type, last } = await open(s.source);
  s.reload();
  s.d.gone = true;
  await type('b');
  await wait(5000);
  expect(view.state.doc.toString()).toBe('ab');
  expect(last()).toEqual({ failed: 'no such file', unsent: true });
});

it('does not double an unanswered push when others wrote before the doc opened again', async () => {
  const s = shared();
  const { view, type } = await open(s.source);
  const push = s.push.getMockImplementation()!;
  s.push.mockImplementationOnce(async (...a) => {
    await push(...a);
    s.reload(`z${s.d.text}`);
    throw new Error('connection closed');
  });
  await type('b');
  await wait(1000);
  await type('c');
  await wait(5000);
  expect(s.d.text).toBe('zabc');
  expect(view.state.doc.toString()).toBe('zabc');
});

it('takes the whole text when the same doc no longer keeps the updates since', async () => {
  const s = shared();
  const { type, last } = await open({
    ...s.source,
    pull: async (doc, version) => {
      if (version < s.d.updates.length && s.d.updates[version].client === 'far') throw refusals.reopen;
      return s.source.pull(doc, version);
    },
  });
  s.elsewhere('z');
  await type('b');
  await wait(5000);
  expect(s.d.text).toBe('zab');
  expect(last()).toBe('saved');
});

it.each(['as it is typed', 'as the editor closes'])('sends more edits than one push takes %s', async (when) => {
  const s = shared();
  const { type, close } = await open(s.source);
  for (let i = 0; i < 450; i++) await type('b');
  if (when === 'as the editor closes') await close();
  await wait(10_000);
  expect(s.d.text).toBe(`a${'b'.repeat(450)}`);
  expect(Math.max(...s.push.mock.calls.map((c) => c[2].length))).toBe(100);
});
