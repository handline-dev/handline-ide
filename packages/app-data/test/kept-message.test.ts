import { expect, it, vi } from 'vitest';
import { dropKept, keepAdded, setKeptDraft, takeKept } from '#src/kept-files.ts';
import { port } from '#src/port.ts';
import { files, kept } from '#test/port.ts';

const added = (name: string) => ({
  kind: 'file' as const,
  name,
  files: [{ path: name, file: new File(['hi'], name, { type: 'text/plain' }) }],
});

function fromPriorPage(box: string, id: string, { withFile = true } = {}) {
  kept.set(
    `chat-files/${box}`,
    JSON.stringify([{ id, kind: 'file', name: 'a.txt', files: [{ path: 'a.txt', name: 'a.txt', type: 'text/plain' }] }]),
  );
  if (withFile) files.set(`chat:${box}:${id}:0`, added('a.txt').files[0].file);
}

it('a kept file keeps its entry until sent or removed', async () => {
  fromPriorPage('ui', 'old');
  const [back, ...more] = await takeKept('ui');
  expect(more).toEqual([]);
  expect(back).toMatchObject({ entry: 'old', kind: 'file', name: 'a.txt', files: [{ path: 'a.txt' }] });
  expect([back.files[0].file.name, back.files[0].file.type, await back.files[0].file.text()]).toEqual(['a.txt', 'text/plain', 'hi']);
  expect(await takeKept('ui')).toEqual([]);
  await dropKept('ui', back.entry);
  expect([files.size, kept.size]).toEqual([0, 0]);
});

it('returns the entry for an absent file so the old upload can be discarded', async () => {
  fromPriorPage('ui', 'missing', { withFile: false });
  expect(await takeKept('ui')).toMatchObject([{ entry: 'missing', files: [] }]);
  await dropKept('ui', 'missing');
});

it('keeps a draft held by another window and restores it after that window releases its Web Lock', async () => {
  fromPriorPage('ui', 'other-window');
  let heldByOtherWindow = true;
  const request = vi.fn((_name, options, run) => (typeof options === 'function' ? options() : run(heldByOtherWindow ? null : {})));
  vi.stubGlobal('navigator', { locks: { request } });
  try {
    expect(await takeKept('ui')).toEqual([]);
    expect(files.size).toBe(1);
    heldByOtherWindow = false;
    expect(await takeKept('ui')).toMatchObject([{ entry: 'other-window', files: [{ path: 'a.txt' }] }]);
    expect(request).toHaveBeenCalledWith('chat-file-draft/["ui","other-window"]', { ifAvailable: true }, expect.any(Function));
    await dropKept('ui', 'other-window');
  } finally {
    vi.unstubAllGlobals();
  }
});

it('removing one owned entry leaves the other entry and its file', async () => {
  const first = await keepAdded('ui', added('a.txt'));
  const second = await keepAdded('ui', added('b.txt'));
  await dropKept('ui', first);
  expect(files.size).toBe(1);
  expect(kept.get('chat-files/ui')).toContain(second);
  await dropKept('ui', second);
});

it('preserves an entry made for a different daemon', async () => {
  fromPriorPage('ui', 'different-daemon');
  setKeptDraft('ui', 'different-daemon', { daemon: 'original', person: 'owner', key: 'old-upload-draft' });
  expect(await takeKept('ui', 'another')).toEqual([]);
  expect(await takeKept('ui', 'original')).toMatchObject([{ entry: 'different-daemon' }]);
  await dropKept('ui', 'different-daemon');
});

it('stops before uploading when storage silently rejects the kept entry', async () => {
  const write = vi.spyOn(port().kept, 'write').mockImplementationOnce(() => {});
  try {
    await expect(keepAdded('ui', added('a.txt'))).rejects.toThrow('Could not save the attachment list');
    expect([files.size, kept.size]).toEqual([0, 0]);
  } finally {
    write.mockRestore();
  }
});
