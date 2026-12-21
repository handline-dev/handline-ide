import { describe, expect, it, vi } from 'vitest';
import { RpcError } from '@handline/client';
import {
  CHUNK,
  folderFileId,
  forgetAttachment,
  readImage,
  holdOriginal,
  KEPT_ORIGINALS_BYTES,
  KEPT_ORIGINALS_MS,
  markRemoved,
  preloadOriginal,
  readyOf,
  type ReadAttachment,
  knownAttachments,
  rememberAttachment,
  uploadFolder,
  uploadDrop,
  uploadImage,
  urlOf,
  whyNotImage,
} from '#src/attachments.ts';
import { freed } from '#test/port.ts';

const file = (n: number) => new Blob([new Uint8Array(n)], { type: 'image/png' });
const A = { id: 'a1', name: 'x.png', mime: 'image/png' as const, bytes: 0 };

describe('uploadDrop', () => {
  it('names the drop and its window on every chunk and ends with the path the last one gives', async () => {
    const calls: Record<string, unknown>[] = [];
    const call = async (_m: string, p: Record<string, unknown>) => {
      calls.push(p);
      const received = ((p.offset as number) ?? 0) + atob(p.data as string).length;
      return { upload: 'u1', received, ...(received >= (p.bytes as number) ? { path: '/drops/x/k.p8' } : {}) };
    };
    const got = await uploadDrop({ call, terminal: 't1', file: file(CHUNK + 10), name: 'k.p8', mime: 'application/octet-stream' });
    expect(got).toBe('/drops/x/k.p8');
    expect(calls.map((c) => [c.destination, c.terminal])).toEqual([
      ['drop', 't1'],
      ['drop', 't1'],
    ]);
  });
});

describe('uploadImage', () => {
  it('sends 512 KiB chunks, each with its own operation id, and ends with the attachment', async () => {
    const calls: Record<string, unknown>[] = [];
    const call = async (_m: string, p: Record<string, unknown>) => {
      calls.push(p);
      const received = ((p.offset as number) ?? 0) + atob(p.data as string).length;
      return { upload: 'u1', received, ...(received >= (p.bytes as number) ? { attachment: A } : {}) };
    };
    const seen: number[] = [];
    const got = await uploadImage({ call, file: file(CHUNK + 10), name: 'x.png', mime: 'image/png', onProgress: (s) => seen.push(s) });
    expect(got).toBe(A);
    expect(calls.map((c) => [c.offset ?? 0, c.upload])).toEqual([
      [0, undefined],
      [CHUNK, 'u1'],
    ]);
    expect(new Set(calls.map((c) => c.request_id)).size).toBe(2);
    expect(seen).toEqual([CHUNK, CHUNK + 10]);
  });

  it("reads a Blob that has no arrayBuffer, as React Native's does", async () => {
    const blob = file(7);
    Object.defineProperty(blob, 'arrayBuffer', { value: undefined });
    const real = blob.slice.bind(blob);
    blob.slice = (...a) => {
      const part = real(...a);
      Object.defineProperty(part, 'arrayBuffer', { value: undefined });
      return part;
    };
    const lens: number[] = [];
    const call = async (_m: string, p: Record<string, unknown>) => {
      lens.push(atob(p.data as string).length);
      return { upload: 'u', received: 7, attachment: A };
    };
    await uploadImage({ call, file: blob, name: 'x.png', mime: 'image/png' });
    expect(lens).toEqual([7]);
  });

  it('sends a chunk whose reply was lost again under the same operation id, and gives up after three tries', async () => {
    const ids: unknown[] = [];
    let n = 0;
    const flaky = async (_m: string, p: Record<string, unknown>) => {
      ids.push(p.request_id);
      if (++n < 3) throw new RpcError('transport', 'lost');
      return { upload: 'u', received: 5, attachment: A };
    };
    await uploadImage({ call: flaky, file: file(5), name: 'x.png', mime: 'image/png' });
    expect(new Set(ids).size).toBe(1);
    const dead = async () => {
      throw new RpcError('transport', 'lost');
    };
    await expect(uploadImage({ call: dead, file: file(5), name: 'x.png', mime: 'image/png' })).rejects.toMatchObject({ code: 'transport' });
  });

  it('follows the daemon when it holds a different length, and stops on a refusal', async () => {
    const offsets: unknown[] = [];
    let first = true;
    const call = async (_m: string, p: Record<string, unknown>) => {
      offsets.push(p.offset ?? 0);
      if (first) {
        first = false;
        return { upload: 'u', received: 3 };
      }
      if (p.offset === 3 && offsets.length === 2) throw new RpcError('bad_request', 'offset', { field: 'offset', received: 4 });
      return { upload: 'u', received: 10, attachment: A };
    };
    await uploadImage({ call, file: file(10), name: 'x.png', mime: 'image/png' });
    expect(offsets).toEqual([0, 3, 4]);
    const limit = async () => {
      throw new RpcError('refused', 'too many', { gate: 'limit', reason: 'Too many unsent images.' });
    };
    await expect(uploadImage({ call: limit, file: file(5), name: 'x.png', mime: 'image/png' })).rejects.toMatchObject({ gate: 'limit' });
  });
});

describe('an upload that is cancelled', () => {
  it('sends nothing more, not even a retry of the chunk in flight', async () => {
    const signal = { aborted: false };
    let calls = 0;
    const call = async () => {
      calls += 1;
      signal.aborted = true;
      throw new RpcError('transport', 'lost');
    };
    await expect(uploadImage({ call, file: file(5), name: 'x.png', mime: 'image/png', onProgress: undefined, signal })).rejects.toThrow(
      'cancelled',
    );
    expect(calls).toBe(1);
  });
});

describe('the images a send shows before the daemon answers', () => {
  it('are handed over once, and not at all after they were forgotten', () => {
    rememberAttachment(A);
    expect(knownAttachments(['a1'])).toEqual([A]);
    expect(knownAttachments(['a1'])).toEqual([]);
    rememberAttachment(A);
    forgetAttachment('a1');
    expect(knownAttachments(['a1'])).toEqual([]);
  });
});

describe('whyNotImage', () => {
  it('lets PNG, JPEG, GIF and WebP up to 10 MB through, and says why not otherwise', () => {
    expect(whyNotImage({ type: 'image/webp', size: 10, name: 'a' })).toBeNull();
    expect(whyNotImage({ type: 'image/svg+xml', size: 10, name: 'a.svg' })).toContain('not PNG');
    expect(whyNotImage({ type: 'image/png', size: 11 * 1024 * 1024, name: 'big.png' })).toContain('10 MB');
    expect(whyNotImage({ type: 'image/png', size: 0, name: 'e.png' })).toContain('empty');
  });
});

describe('uploadFolder', () => {
  it('opens the folder, then puts each file at its path inside it, folder and rel_path on the first chunk only', async () => {
    const calls: [string, Record<string, unknown>][] = [];
    let files = 0;
    const call = async (m: string, p: Record<string, unknown>) => {
      calls.push([m, p]);
      if (m === 'attachment.folder') return { attachment: { id: 'd1', name: 'notes', mime: 'inode/directory', bytes: 0 } };
      const received = ((p.offset as number) ?? 0) + atob(p.data as string).length;
      const last = received >= (p.bytes as number);
      if (last) files++;
      return { upload: 'u', received, ...(last ? { attachment: { id: 'd1', mime: 'inode/directory', bytes: 0, files } } : {}) };
    };
    const seen: number[] = [];
    const got = await uploadFolder({
      call,
      name: 'notes',
      draft: 'folder-draft-key',
      files: [
        { path: 'notes/a.md', file: file(CHUNK + 1), mime: 'text/plain' },
        { path: 'notes/sub/b.md', file: file(3), mime: 'text/plain' },
      ],
      onProgress: (s) => seen.push(s),
    });
    expect(got).toMatchObject({ id: 'd1', files: 2 });
    expect(calls.map(([m, p]) => [m, p.draft, p.folder, p.rel_path, p.offset ?? 0])).toEqual([
      ['attachment.folder', 'folder-draft-key', undefined, undefined, 0],
      ['attachment.put', undefined, 'd1', 'a.md', 0],
      ['attachment.put', undefined, undefined, undefined, CHUNK],
      ['attachment.put', undefined, 'd1', 'sub/b.md', 0],
    ]);
    expect(seen.at(-1)).toBe(CHUNK + 4);
  });

  it('removes the folder it opened when a file fails, and fails with the daemon reason', async () => {
    const calls: [string, Record<string, unknown>][] = [];
    const call = async (m: string, p: Record<string, unknown>) => {
      calls.push([m, p]);
      if (m === 'attachment.folder') return { attachment: { id: 'd1', name: 'n', mime: 'inode/directory', bytes: 0 } };
      if (m === 'attachment.put') throw new RpcError('bad_request', 'a.key holds a key');
      return { removed_from: 0 };
    };
    await expect(uploadFolder({ call, name: 'n', files: [{ path: 'n/a.key', file: file(3), mime: 'text/plain' }] })).rejects.toThrow(
      'a.key holds a key',
    );
    expect(calls.at(-1)).toMatchObject(['attachment.remove', { id: 'd1' }]);
  });
});

describe('holdOriginal', () => {
  const reader = (bytes = 1) => {
    const ids: string[] = [];
    const call = async (_m: string, p: Record<string, unknown>) => {
      ids.push(String(p.id));
      return { mime: 'image/png', bytes, offset: 0, data: btoa('x'), done: true };
    };
    return { call, ids };
  };
  const settle = () => new Promise((r) => setTimeout(r, 0));

  it('keeps a released original, so the next use reads nothing again', async () => {
    const { call, ids } = reader();
    const a = holdOriginal('k1');
    const b = holdOriginal('k1');
    const first = await urlOf(call, 'k1', { thumb: false });
    a();
    b();
    await settle();
    expect(freed).not.toContain(first!.url);
    expect(readyOf('k1', { thumb: false })).toBe(first);
    expect(await urlOf(call, 'k1', { thumb: false })).toBe(first);
    expect(ids).toEqual(['k1']);
  });

  it('drops the oldest released original past the size cap, and never a held one', async () => {
    const { call, ids } = reader(KEPT_ORIGINALS_BYTES / 2);
    const held = holdOriginal('e0');
    const kept = await urlOf(call, 'e0', { thumb: false });
    const got: (ReadAttachment | null)[] = [];
    for (const id of ['e1', 'e2', 'e3']) {
      const letGo = holdOriginal(id);
      got.push(await urlOf(call, id, { thumb: false }));
      letGo();
      await settle();
    }
    expect(freed).toContain(got[0]!.url);
    expect(freed).not.toContain(got[1]!.url);
    expect(freed).not.toContain(kept!.url);
    await urlOf(call, 'e1', { thumb: false });
    expect(ids.filter((i) => i === 'e1')).toHaveLength(2);
    held();
  });

  it('drops a released original not used again for KEPT_ORIGINALS_MS', async () => {
    const { call } = reader();
    const letGo = holdOriginal('t1');
    const read = await urlOf(call, 't1', { thumb: false });
    vi.useFakeTimers();
    letGo();
    await vi.advanceTimersByTimeAsync(KEPT_ORIGINALS_MS - 1);
    expect(readyOf('t1', { thumb: false })).toBe(read);
    await vi.advanceTimersByTimeAsync(1);
    expect(freed).toContain(read!.url);
    expect(readyOf('t1', { thumb: false })).toBeUndefined();
    vi.useRealTimers();
  });

  it('a deleted original goes blank at once, kept or not', async () => {
    const { call } = reader();
    preloadOriginal(call, 'r1');
    await settle();
    const read = readyOf('r1', { thumb: false });
    markRemoved('r1');
    expect(freed).toContain(read!.url);
    expect(readyOf('r1', { thumb: false })).toBeUndefined();
    expect(await urlOf(call, 'r1', { thumb: false })).toBeNull();
  });
});

describe('readImage', () => {
  it('reads a file of a folder by its path, and a plain attachment with no path', async () => {
    const calls: Record<string, unknown>[] = [];
    const call = async (_m: string, p: Record<string, unknown>) => {
      calls.push(p);
      return { mime: 'image/png', bytes: 1, offset: 0, data: btoa('x'), done: true };
    };
    await readImage(call, folderFileId('0123456789abcdef', 'shots/a b.png'), { thumb: true });
    await readImage(call, '0123456789abcdef', { thumb: true });
    expect(calls).toEqual([
      { id: '0123456789abcdef', path: 'shots/a b.png', thumb: true },
      { id: '0123456789abcdef', thumb: true },
    ]);
  });
});
