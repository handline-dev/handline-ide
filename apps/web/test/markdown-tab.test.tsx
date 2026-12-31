// Each opened editor writes its own file, and a shared doc is closed when the last editor of its file goes.
import { DaemonProvider } from '@handline/app-react';
import { Store } from '@handline/app-core/shared';
import { DataProvider, makeQueryClient } from '@handline/app-data';
import { METHODS, RpcError, type DaemonClient } from '@handline/client';
import { ChangeSet, EditorState } from '@codemirror/state';
import { EditorView } from '@codemirror/view';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { MarkdownTab } from '#src/tools/MarkdownTab.tsx';

let root: Root;
const el = document.createElement('div');
beforeEach(() => {
  vi.useFakeTimers();
  localStorage.clear();
  document.body.append(el);
  root = createRoot(el);
});
afterEach(async () => {
  await act(async () => root.unmount());
  el.remove();
  vi.useRealTimers();
});
const wait = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

function daemon(shared: boolean) {
  const disk: Record<string, string> = { 'a.md': 'a', 'b.md': 'b' };
  const open = new Set<string>();
  const versions: Record<string, number> = {};
  const closed: string[] = [];
  const reply = (method: string, p: Record<string, string> & { updates: { changes: unknown[] }[] }) => {
    const path = p.path;
    if (method === 'files.list') return { files: [] };
    if (method === 'file.read') return { text: disk[path], etag: disk[path], truncated: false };
    if (method === 'file.write') {
      if (p.etag !== disk[path]) throw new RpcError('refused', 'stale', { gate: 'stale', reason: 'stale' });
      disk[path] = p.text!;
      return { etag: p.text };
    }
    if (method === 'doc.open') {
      open.add(path);
      return { doc: path, version: versions[path] ?? 0, text: disk[path] };
    }
    if (method === 'doc.close') {
      open.delete(path);
      closed.push(path);
      return {};
    }
    if (!open.has(path)) throw new RpcError('not_found', 'not open', { what: 'doc' });
    if (method === 'doc.pull') return { version: versions[path] ?? 0, updates: [] };
    throw new Error(method);
  };
  const pushed: { path: string; text: string }[] = [];
  const push = (p: { path: string; updates: unknown[] }) => {
    if (!open.has(p.path)) throw new RpcError('not_found', 'not open', { what: 'doc' });
    for (const u of p.updates as { changes: unknown[] }[]) {
      disk[p.path] = ChangeSet.fromJSON(u.changes)
        .apply(EditorState.create({ doc: disk[p.path] }).doc)
        .toString();
      pushed.push({ path: p.path, text: disk[p.path] });
    }
    versions[p.path] = (versions[p.path] ?? 0) + p.updates.length;
    return { version: versions[p.path] };
  };
  const client = {
    state: 'open',
    hello: null,
    call: async (method: string, p: never) => (method === 'doc.push' ? push(p) : reply(method, p)),
    subscribe: async () => {},
    onEvent: () => () => {},
    onGap: () => () => {},
    onResume: () => () => {},
    onState: () => () => {},
    onDoc: () => () => {},
    webTab: { add: () => () => {} },
    close() {},
  } as unknown as DaemonClient;
  const store = new Store(client);
  store.conn = 'open';
  store.me = 'me';
  store.served = new Set(Object.keys(METHODS).filter((m) => shared || !m.startsWith('doc.')));
  return { disk, closed, store, client };
}

async function mount(d: ReturnType<typeof daemon>, tabs: string[]) {
  const qc = makeQueryClient();
  const render = (shown: string[]) =>
    act(async () =>
      root.render(
        <DaemonProvider store={d.store} connect={false}>
          <DataProvider daemonId="d1" client={qc}>
            {shown.map((t) => (
              <div key={t} data-tab={t}>
                <MarkdownTab agent="ann" tab={t} start="a.md" />
              </div>
            ))}
          </DataProvider>
        </DaemonProvider>,
      ),
    );
  await render(tabs);
  await wait(10);
  const view = (t = tabs[0]) => EditorView.findFromDOM(el.querySelector<HTMLElement>(`[data-tab="${t}"] .cm-editor`)!)!;
  const type = (text: string, t?: string) =>
    act(() => view(t).dispatch({ changes: { from: view(t).state.doc.length, insert: text }, userEvent: 'input.type' }));
  const openFile = async (path: string) => {
    const input = el.querySelector('input')!;
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, path);
      input.dispatchEvent(new Event('input', { bubbles: true }));
    });
    await act(async () => input.form!.requestSubmit());
    await wait(10);
  };
  return { render, view, type, openFile };
}

describe.each([
  ['plain file', false],
  ['shared doc', true],
])('%s', (_name, shared) => {
  it('gives unsent text to the file it was typed in when the tab switches', async () => {
    const d = daemon(shared);
    const t = await mount(d, ['one']);
    await t.type('1');
    await t.openFile('b.md');
    await wait(2000);
    expect(d.disk).toEqual({ 'a.md': 'a1', 'b.md': 'b' });
    await t.type('2');
    await wait(2000);
    expect(d.disk).toEqual({ 'a.md': 'a1', 'b.md': 'b2' });
  });
});

it('keeps a doc open for the other pane when one of two on a file closes', async () => {
  const d = daemon(true);
  const t = await mount(d, ['one', 'two']);
  await t.render(['two']);
  await wait(100);
  expect(d.closed).toEqual([]);
  await t.type('1', 'two');
  await wait(2000);
  expect(d.disk['a.md']).toBe('a1');
  await t.render([]);
  await wait(100);
  expect(d.closed).toEqual(['a.md']);
});
