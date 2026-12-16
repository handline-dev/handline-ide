import { describe, expect, it } from 'vitest';
import { RpcError, type DaemonClient } from '@handline/client';
import { firstFile, readFile } from '#src/file-bytes.ts';
import type { FileData } from '#src/port.ts';

/** A daemon that holds one file and answers `chunk` bytes a call. */
const holds = (mime: string, bytes: string, chunk: number) => {
  const asked: Record<string, unknown>[] = [];
  const call = async (_m: string, p: Record<string, unknown>) => {
    asked.push(p);
    const at = p.offset as number;
    const part = bytes.slice(at, at + chunk);
    return { mime, bytes: bytes.length, offset: at, data: btoa(part), done: at + part.length >= bytes.length };
  };
  return { asked, client: { call } as unknown as Pick<DaemonClient, 'call'> };
};

const text = (f: FileData | null) => f?.parts.map((p) => String.fromCharCode(...p)).join('');

describe('readFile', () => {
  it('reads a picture to its end, a chunk at a time, and says how far it is', async () => {
    const d = holds('image/png', 'abcde', 2);
    const seen: number[] = [];
    const got = await readFile(d.client, { agent: 'a1', path: 'x.png' }, { drawnOnly: true, onProgress: (n) => seen.push(n) });
    expect(got).toMatchObject({ mime: 'image/png', size: 5 });
    expect(got.file?.mime).toBe('image/png');
    expect(text(got.file)).toBe('abcde');
    expect(seen).toEqual([2, 4, 5]);
    expect(d.asked).toEqual([0, 2, 4].map((offset) => ({ agent: 'a1', path: 'x.png', offset })));
  });

  it('an absolute path names no agent', async () => {
    const d = holds('image/png', 'a', 2);
    await readFile(d.client, { agent: null, path: '/w/x.png' }, { thumb: true });
    expect(d.asked).toEqual([{ path: '/w/x.png', offset: 0, thumb: true }]);
  });

  it('a file nothing draws stops at its first chunk, and is whole when it is saved', async () => {
    const d = holds('application/zip', 'abcde', 2);
    expect(await readFile(d.client, { agent: null, path: '/w/x.zip' }, { drawnOnly: true })).toEqual({
      mime: 'application/zip',
      size: 5,
      file: null,
    });
    expect(d.asked).toHaveLength(1);
    expect(text((await readFile(d.client, { agent: null, path: '/w/x.zip' })).file)).toBe('abcde');
  });

  it('stops between chunks once nobody waits', async () => {
    const d = holds('video/mp4', 'abcde', 2);
    const stop = new AbortController();
    const read = readFile(d.client, { agent: null, path: '/w/x.mp4' }, { signal: stop.signal, onProgress: () => stop.abort() });
    await expect(read).rejects.toThrow();
    expect(d.asked).toHaveLength(2);
  });
});

describe('firstFile', () => {
  const asked = (says: Record<string, 'here' | RpcError>) => {
    const call = async (_m: string, p: { path: string; agent?: string }) => {
      const r = says[`${p.agent ?? ''}:${p.path}`] ?? new RpcError('not_found', 'not there', { what: 'file' });
      if (r !== 'here') throw r;
      return {};
    };
    return { call } as unknown as Pick<DaemonClient, 'call'>;
  };
  const [own, one, two] = [
    { agent: 'a1', path: 'x.png' },
    { agent: null, path: '/a/x.png' },
    { agent: null, path: '/b/x.png' },
  ];
  const refused = new RpcError('refused', 'no', { gate: 'machine', reason: 'the machine does not answer' });

  it('is the first place a file is at, past one without it or not read', async () => {
    expect(await firstFile(asked({ 'a1:x.png': 'here', ':/a/x.png': 'here' }), [own, one, two])).toEqual(own);
    expect(await firstFile(asked({ ':/b/x.png': 'here' }), [own, one, two])).toEqual(two);
    expect(await firstFile(asked({ ':/a/x.png': refused, ':/b/x.png': 'here' }), [one, two])).toEqual(two);
  });

  it('is the one not read when no other has it, and null for none', async () => {
    expect(await firstFile(asked({ ':/b/x.png': refused }), [own, one, two])).toEqual(two);
    expect(await firstFile(asked({}), [own, one])).toBeNull();
  });

  it('settles on none while the daemon is busy', async () => {
    const busy = new RpcError('daemon_busy', 'busy', { retry_after_ms: 1 });
    await expect(firstFile(asked({ 'a1:x.png': busy, ':/b/x.png': 'here' }), [own, two])).rejects.toBe(busy);
  });
});
