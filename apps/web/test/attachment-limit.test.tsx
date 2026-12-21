import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { beforeEach, expect, it, vi } from 'vitest';
import { Store } from '@handline/app-core/shared';
import { DaemonProvider } from '@handline/app-react';
import { DataProvider, MAX_PER_MESSAGE, type Dropped } from '@handline/app-data';
import { givePort, port } from '@handline/app-data/port';
import { useAttachments, type Attachments } from '#src/chat/attachments.tsx';
import type { MarkedPicture } from '#src/viewer/ImageViewer.tsx';

const told = vi.hoisted(() => vi.fn());
vi.mock('#src/ui/toast.tsx', () => ({ toast: told }));

const off = () => () => {};
/** Its uploads stay on their way: only what the box takes is asked here. */
const client = { call: () => new Promise(() => {}), onEvent: off, onGap: off, onResume: off, onState: off, hello: null, state: 'open' };

const dropped = (kind: Dropped['kind'], name: string): Dropped => ({
  kind,
  name,
  files: [{ path: kind === 'folder' ? `${name}/a.txt` : name, file: new File(['x'], name, { type: 'text/plain' }) }],
});
const files = (n: number) => Array.from({ length: n }, (_, i) => dropped('file', `f${i}.txt`));

async function box(agent: string) {
  const store = new Store(client as never);
  store.conn = 'open';
  store.served = new Set(['attachment.folder', 'attachment.put']);
  const now = {} as { box: Attachments };
  const Probe = () => {
    Object.assign(now, { box: useAttachments(agent) });
    return null;
  };
  await act(async () =>
    createRoot(document.createElement('div')).render(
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
  return { now, add, mark, size };
}

beforeEach(() => {
  told.mockClear();
  URL.createObjectURL = () => 'blob:x';
});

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
  let list: unknown = Array.from({ length: n }, (_, i) => ({
    id: `e${i}`,
    kind: i < n - 1 ? 'file' : 'folder',
    name: `k${i}`,
    files: [{ path: `k${i}/a`, name: 'a', type: 'text/plain' }],
  }));
  const before = port();
  givePort({
    ...before,
    kept: { read: ((_: string, none: unknown) => list ?? none) as never, write: (_, v) => void (list = v) },
    files: { ...before.files, get: async () => new Blob(['x']) },
  });
  const { now, size } = await box('kept');
  await act(async () => void (await new Promise((r) => setTimeout(r, 50))));
  givePort(before);
  expect(size()).toBe(n);
  expect(now.box.over).toBe(true);
  expect(told).not.toHaveBeenCalled();
});
