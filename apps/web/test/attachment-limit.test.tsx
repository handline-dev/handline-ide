import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { Store } from '@handline/app-core/shared';
import { DaemonProvider } from '@handline/app-react';
import { DataProvider, MAX_PER_MESSAGE, type Dropped } from '@handline/app-data';
import { givePort, port } from '@handline/app-data/port';
import { setup } from '@handline/fake-daemon/helpers';
import { useAttachments, type Attachments } from '#src/chat/attachments.tsx';
import type { MarkedPicture } from '#src/viewer/ImageViewer.tsx';

const told = vi.hoisted(() => vi.fn());
vi.mock('#src/ui/toast.tsx', () => ({ toast: told }));
const testPort = port();
const kept = new Map<string, string>();

const off = () => () => {};
/** Its uploads stay on their way: only what the box takes is asked here. */
const client = { call: () => new Promise(() => {}), onEvent: off, onGap: off, onResume: off, onState: off, hello: null, state: 'open' };

const dropped = (kind: Dropped['kind'], name: string): Dropped => ({
  kind,
  name,
  files: [{ path: kind === 'folder' ? `${name}/a.txt` : name, file: new File(['x'], name, { type: 'text/plain' }) }],
});
const files = (n: number) => Array.from({ length: n }, (_, i) => dropped('file', `f${i}.txt`));

function waitingStore() {
  const store = new Store(client as never);
  store.conn = 'open';
  store.served = new Set(['attachment.folder', 'attachment.put']);
  return store;
}

async function box(agent: string, store = waitingStore()) {
  const now = {} as { box: Attachments };
  const Probe = () => {
    Object.assign(now, { box: useAttachments(agent) });
    return null;
  };
  const root = createRoot(document.createElement('div'));
  await act(async () =>
    root.render(
      <DaemonProvider store={store} connect={false}>
        <DataProvider daemonId="d1">
          <Probe />
        </DataProvider>
      </DaemonProvider>,
    ),
  );
  const add = (d: Dropped[]) => act(async () => now.box.add(d));
  const mark = () =>
    act(async () =>
      now.box.marked.add([{ picture: { name: 'shot.png' }, source: new Blob(['x']), marks: [] } as unknown as MarkedPicture]),
    );
  const size = () => now.box.uploads.length + now.box.folders.length + now.box.marked.list.length;
  return { now, add, mark, size, unmount: () => act(async () => root.unmount()) };
}

beforeEach(() => {
  told.mockClear();
  URL.createObjectURL = () => 'blob:x';
  kept.clear();
  givePort({
    ...testPort,
    kept: {
      read: (key, fallback) => (kept.has(key) ? JSON.parse(kept.get(key)!) : fallback),
      write: (key, value) => void (value === undefined ? kept.delete(key) : kept.set(key, JSON.stringify(value))),
    },
    files: { ...testPort.files, get: async () => new Blob(['x']) },
  });
});
afterEach(() => givePort(testPort));

it('files, folders and marked pictures fill one message together, and one add tells once what did not fit', async () => {
  const { now, add, mark, size } = await box('fill');
  await add(files(MAX_PER_MESSAGE - 2));
  await mark();
  await add([dropped('folder', 'one'), dropped('folder', 'two')]);
  expect(size()).toBe(MAX_PER_MESSAGE);
  expect(now.box.folders.map((f) => f.name)).toEqual(['one']);
  expect(told.mock.calls.map(([said]) => said)).toEqual(['20 files at most']);
  await add([...files(3), dropped('folder', 'three')]);
  expect(size()).toBe(MAX_PER_MESSAGE);
  expect(told).toHaveBeenCalledTimes(2);
  expect(now.box.over).toBe(false);
});

it('a marked picture is taken over the limit, which the box then says it is', async () => {
  const { now, add, mark, size } = await box('marked');
  await add(files(MAX_PER_MESSAGE));
  await mark();
  expect(size()).toBe(MAX_PER_MESSAGE + 1);
  expect(now.box.over).toBe(true);
  expect(told).not.toHaveBeenCalled();
});

it('a draft kept over the limit comes back whole', async () => {
  const n = MAX_PER_MESSAGE + 2;
  const list = Array.from({ length: n }, (_, i) => ({
    id: `e${i}`,
    kind: i < n - 1 ? 'file' : 'folder',
    name: `k${i}`,
    files: [{ path: `k${i}/a`, name: 'a', type: 'text/plain' }],
  }));
  kept.set('chat-files/kept', JSON.stringify(list));
  const { now, size } = await box('kept');
  await act(async () => void (await new Promise((r) => setTimeout(r, 50))));
  expect(size()).toBe(n);
  expect(now.box.over).toBe(true);
  expect(told).not.toHaveBeenCalled();
});

it('a refused note can restore its uploaded file and folder, and success releases only the sent entries', async (t) => {
  const { client: fake } = setup();
  const calls = vi.spyOn(fake, 'call');
  const store = new Store(fake);
  await store.start();
  const { now, add, size, unmount } = await box('note', store);
  t.onTestFinished(async () => {
    await unmount();
    fake.close();
  });
  const draftKeys = () => Array.from(kept.keys()).filter((key) => key.startsWith('chat-file-draft/'));
  const waitForFiles = async (shown: number, keptCount = shown) => {
    const ready = () => now.box.ids.length === shown && draftKeys().length === keptCount;
    for (let attempt = 0; attempt < 100 && !ready(); attempt++) {
      await act(async () => void (await new Promise((resolve) => setTimeout(resolve, 10))));
    }
    expect(now.box.ids).toHaveLength(shown);
    expect(draftKeys()).toHaveLength(keptCount);
  };
  await add([dropped('file', 'note.txt'), dropped('folder', 'docs')]);
  await waitForFiles(2);
  const ids = now.box.ids;
  const entries = Array.from(kept.entries());

  const takeOut = async () => {
    let note!: ReturnType<Attachments['takeOut']>;
    await act(async () => void (note = now.box.takeOut()));
    return note;
  };
  const refused = await takeOut();
  expect(size()).toBe(0);
  expect(Array.from(kept.entries())).toEqual(entries);
  await add([dropped('file', 'later.txt')]);
  await waitForFiles(1, 3);
  const [later] = now.box.ids;
  await act(async () => refused.back());
  expect(now.box.uploads.map(({ name }) => name)).toEqual(['note.txt', 'later.txt']);
  expect(now.box.ids).toEqual([ids[0], later, ids[1]]);

  const sent = await takeOut();
  await add([dropped('file', 'next.txt')]);
  await act(async () => sent.gone());
  await waitForFiles(1);
  expect(now.box.uploads.map(({ name }) => name)).toEqual(['next.txt']);
  expect(calls.mock.calls.filter(([method]) => method === 'attachment.put')).toHaveLength(4);
  expect(calls.mock.calls.some(([method]) => method === 'attachment.discard')).toBe(false);
});
