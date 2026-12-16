// A file's bytes by its path (file.get): read in chunks for drawing a picture or a video, or for saving any file.
import { useCallback, useEffect, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useStore } from '@handline/app-react';
import type { DaemonClient } from '@handline/client';
import { unbase64 } from '#src/attachments.ts';
import { port, type FileData } from '#src/port.ts';
import { useData, useServes } from '#src/provider.ts';

/** A file by its path: `agent` is whose worktree a relative path is in, null for an absolute or ~/ one opened from nowhere of an agent's. */
export type FileRef = { agent: string | null; path: string };
/** What a file is, and its bytes: null for one read only to learn its type and size. */
export type FileBytes = { mime: string; size: number; file: FileData | null };

/** A file an app draws: its whole bytes are worth reading. */
const drawn = (mime: string) => /^(image|video)\//.test(mime);

/** Reads a file to its end; with `drawnOnly`, one that is neither a picture nor a video stops at its first chunk, with no bytes. */
export async function readFile(
  client: Pick<DaemonClient, 'call'>,
  { agent, path }: FileRef,
  opts: { thumb?: boolean; drawnOnly?: boolean; signal?: AbortSignal; onProgress?: (read: number, size: number) => void } = {},
): Promise<FileBytes> {
  const parts: Uint8Array[] = [];
  let offset = 0;
  for (;;) {
    const r = await client.call('file.get', { path, offset, ...(agent && { agent }), ...(opts.thumb && { thumb: true }) });
    opts.signal?.throwIfAborted();
    if (opts.drawnOnly && !drawn(r.mime)) return { mime: r.mime, size: r.bytes, file: null };
    const part = unbase64(r.data);
    parts.push(part);
    offset += part.length;
    opts.onProgress?.(offset, r.bytes);
    if (r.done || !part.length) return { mime: r.mime, size: r.bytes, file: { mime: r.mime, parts } };
  }
}

/** A file's address to draw it from, while it shows; null until then. */
function usePicture(file: FileData | null): string | null {
  const [made, setMade] = useState<{ file: FileData; url: string } | null>(null);
  useEffect(() => {
    if (!file) return;
    const { url, free } = port().picture(file);
    // The address is made here, so that the effect's end lets it go.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setMade({ file, url });
    return free;
  }, [file]);
  return made && made.file === file ? made.url : null;
}

export type FileView =
  | { kind: 'loading'; read: number; size: number | null }
  /** A picture or a video, as an address to draw it from. */
  | { kind: 'drawn'; url: string; mime: string; size: number }
  /** Any other file: only its type and size are read. */
  | { kind: 'other'; mime: string; size: number }
  | { kind: 'failed'; error: unknown };

/** A file as a screen draws it, read anew each time it is opened (`thumb`: an attachment's small copy). Its key does not start with the
 * daemon, so a reconnect does not read it again under a playing video. */
export function useFile(
  { agent, path }: FileRef,
  { thumb = false }: { thumb?: boolean } = {},
): FileView & { retry: () => void; retrying: boolean } {
  const { client } = useStore();
  const { daemon } = useData();
  const { open } = useServes('file.get');
  const [got, setGot] = useState({ path, read: 0, size: null as number | null });
  // The client is the daemon's, which the key names.
  // eslint-disable-next-line @tanstack/query/exhaustive-deps
  const q = useQuery({
    queryKey: ['file.get', daemon, agent, path, thumb],
    queryFn: ({ signal }) =>
      readFile(client, { agent, path }, { thumb, drawnOnly: true, signal, onProgress: (read, size) => setGot({ path, read, size }) }),
    enabled: open,
    staleTime: Infinity,
    gcTime: 0,
    structuralSharing: false,
  });
  const url = usePicture(q.data?.file ?? null);
  const again = { retry: () => void q.refetch(), retrying: q.isFetching };
  if (q.data && !q.data.file) return { kind: 'other', mime: q.data.mime, size: q.data.size, ...again };
  if (q.data && url) return { kind: 'drawn', url, mime: q.data.mime, size: q.data.size, ...again };
  if (q.error) return { kind: 'failed', error: q.error, ...again };
  return { kind: 'loading', ...(got.path === path ? { read: got.read, size: got.size } : { read: 0, size: null }), ...again };
}

/** Reads a whole file, for saving it. */
export function useReadFile(agent: string | null): (path: string) => Promise<FileData> {
  const { client } = useStore();
  return useCallback(async (path: string) => (await readFile(client, { agent, path })).file!, [client, agent]);
}
