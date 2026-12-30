import { act } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { setup } from '@handline/fake-daemon/helpers';
import { Store } from '@handline/app-core/shared';
import { knownAttachments, useImageDrafts } from '#src/index.ts';
import { setKeptDraft, takeKept } from '#src/kept-files.ts';
import { mount, probe, unmount, until } from '#test/harness.tsx';
import { files, kept } from '#test/port.ts';

afterEach(unmount);

/** Over one chunk, so every upload is open at once. */
const PNG = new Uint8Array(600 * 1024);
PNG.set([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

describe('giving back an attachment draft', () => {
  const note = { blob: new File(['x'], 'notes.txt', { type: 'text/plain' }), name: 'notes.txt', mime: 'text/plain', preview: '' };

  it('keeps a non-image file with its type and size, so a screen can draw it as a file row', async () => {
    const { client } = setup();
    const store = new Store(client);
    await store.start();
    const box = probe(() => useImageDrafts({ box: 'file-row', anyFile: true }));
    await mount(store, box.node);
    act(() => void box.get().add([note]));
    expect(box.get().drafts[0]).toMatchObject({ name: 'notes.txt', mime: 'text/plain', size: 1 });
    await until(() => box.get().drafts[0]?.attachment, 'the upload');
    expect(box.get().drafts[0].attachment).toMatchObject({ name: 'notes.txt', mime: 'text/plain' });
  });

  it('gives back the key even if the first put has not answered', async () => {
    const { client, daemon } = setup();
    const store = new Store(client);
    await store.start();
    const release = daemon.knobs.hold('attachment.put');
    const calls = vi.spyOn(client, 'call');
    const box = probe(() => useImageDrafts({ box: 'remove', anyFile: true }));
    await mount(store, box.node);
    act(() => void box.get().add([note]));
    const put = () => calls.mock.calls.find(([method]) => method === 'attachment.put')?.[1] as { draft?: string } | undefined;
    await until(put, 'the first put');
    const draft = put()?.draft;
    expect(draft).toMatch(/^[A-Za-z0-9_-]{16,64}$/);
    expect([...kept.values()].some((value) => value.includes(draft!))).toBe(true);
    act(() => box.get().remove(box.get().drafts[0].key));
    await until(() => kept.size === 0 && files.size === 0, 'the discard and kept entry cleanup');
    expect(calls).toHaveBeenCalledWith('attachment.discard', { drafts: [draft], request_id: expect.any(String) });
    release();
    const first = calls.mock.calls.findIndex(([method]) => method === 'attachment.put');
    await expect(calls.mock.results[first].value).rejects.toMatchObject({ code: 'refused' });
    expect(daemon.uploads.count).toBe(0);
  });

  it('gives back the old upload before restoring the file with a new key', async () => {
    const { client, daemon, net } = setup();
    const store = new Store(client);
    await store.start();
    const key = 'old-upload-draft';
    await client.call('attachment.put', { name: note.name, mime: note.mime, bytes: 1, data: 'eA==', draft: key, request_id: 'old-put' });
    kept.set(
      'chat-files/restore',
      JSON.stringify([{ id: 'old-entry', kind: 'file', name: note.name, files: [{ path: note.name, name: note.name, type: note.mime }] }]),
    );
    files.set('chat:restore:old-entry:0', note.blob);
    setKeptDraft('restore', 'old-entry', { daemon: 'd1', person: store.me, key });
    net.down = true;
    daemon.dropConnections();
    await until(() => store.conn !== 'open', 'the connection lost');
    const release = daemon.knobs.hold('attachment.discard');
    const calls = vi.spyOn(client, 'call');
    const box = probe(() => useImageDrafts({ box: 'restore', anyFile: true }));
    await mount(store, box.node);
    const [restored] = await takeKept('restore');
    act(() => void box.get().add([{ ...note, blob: restored.files[0].file, entry: restored.entry }], { restored: true }));
    net.down = false;
    await until(() => store.conn === 'open', 'the connection back');
    expect(calls.mock.calls.some(([method]) => method === 'attachment.put')).toBe(false);
    release();
    await until(() => box.get().ids.length === 1, 'the restored upload');
    const attachmentCalls = calls.mock.calls.filter(([method]) => method.startsWith('attachment.'));
    expect(attachmentCalls[0]).toEqual(['attachment.discard', { drafts: [key], request_id: expect.any(String) }]);
    expect(attachmentCalls.at(-1)).toEqual([
      'attachment.put',
      expect.objectContaining({ draft: expect.not.stringMatching(new RegExp(key)) }),
    ]);
    expect(daemon.uploads.count).toBe(1);
    act(() => box.get().remove(box.get().drafts[0].key));
    await until(() => daemon.uploads.count === 0, 'the restored upload discarded');
  });

  it('keeps an offline discard until a fresh app connection can send it', async () => {
    const { client, daemon, net } = setup();
    const store = new Store(client);
    await store.start();
    const box = probe(() => useImageDrafts({ box: 'offline', anyFile: true }));
    await mount(store, box.node);
    act(() => void box.get().add([note]));
    await until(() => box.get().ids.length === 1, 'the upload');
    net.down = true;
    daemon.dropConnections();
    await until(() => store.conn !== 'open', 'the connection lost');
    act(() => box.get().remove(box.get().drafts[0].key));
    await until(() => files.size === 0, 'the local file removed');
    expect(daemon.uploads.count).toBe(1);
    await unmount();
    net.down = false;
    await until(() => store.conn === 'open', 'the connection back');
    await mount(store, box.node);
    await until(() => daemon.uploads.count === 0 && kept.size === 0, 'the queued discard acknowledged');
  });
});

describe('a refused attach', () => {
  it('is told once, by the add that caused it, and never again by a later mount for the same agent', async () => {
    const s = setup();
    const store = new Store(s.client);
    await store.start();
    const told: string[] = [];
    const first = probe(() => useImageDrafts({ agent: 'a', onRefused: (why) => told.push(why) }));
    await mount(store, first.node);
    const text = { blob: new Blob(['x']), name: 'notes.txt', mime: 'text/plain', preview: '' };
    await act(async () => void first.get().add([text]));
    expect(told).toEqual(['notes.txt: not PNG, JPEG, GIF, WebP']);
    await unmount();
    const again = probe(() => useImageDrafts({ agent: 'a', onRefused: (why) => told.push(why) }));
    await mount(store, again.node);
    expect(told).toHaveLength(1);
    expect(again.get().drafts).toEqual([]);
  });
});

describe('attaching many at once', () => {
  it('uploads twenty together and says why the next is not taken', async () => {
    const s = setup();
    const store = new Store(s.client);
    await store.start();
    const told: string[] = [];
    const box = probe(() => useImageDrafts({ agent: 'b', onRefused: (why) => told.push(why) }));
    await mount(store, box.node);
    const shot = { blob: new Blob([PNG]), name: 'shot.png', mime: 'image/png', preview: '' };
    await act(async () => void box.get().add(Array.from({ length: 21 }, () => shot)));
    await until(() => !box.get().busy, 'every upload');
    expect(box.get().ids).toHaveLength(20);
    expect(told).toEqual(['20 images at most']);
  });
});

describe('taking the files out for an answer that can be undone', () => {
  it('empties the box, and puts them back uploaded and before those added since', async () => {
    const s = setup();
    const store = new Store(s.client);
    await store.start();
    const box = probe(() => useImageDrafts({ agent: 'c' }));
    await mount(store, box.node);
    const shot = (name: string) => ({ blob: new Blob([PNG]), name, mime: 'image/png', preview: '' });
    await act(async () => void box.get().add([shot('one.png')]));
    await until(() => !box.get().busy, 'the upload');
    const [id] = box.get().ids;
    let out!: ReturnType<ReturnType<typeof useImageDrafts>['takeOut']>;
    await act(async () => void (out = box.get().takeOut()));
    expect(box.get().drafts).toEqual([]);
    knownAttachments([id]); // the text it went in took its name
    await act(async () => void box.get().add([shot('two.png')]));
    await act(async () => out.back());
    await until(() => !box.get().busy, 'the second upload');
    expect(box.get().drafts.map((d) => d.name)).toEqual(['one.png', 'two.png']);
    expect(box.get().ids[0]).toBe(id);
    expect(knownAttachments([id])).toMatchObject([{ name: 'one.png' }]);
  });
});
