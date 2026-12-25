// A file's bytes by its path (file.get): read in chunks for drawing a picture or a video, or for saving any file.
import { useCallback, useEffect, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useStore } from '@handline/app-react';
import type { DaemonClient } from '@handline/client';
import { unbase64 } from '#src/attachments.ts';
import { classify } from '#src/errors.ts';
import { port, type FileData } from '#src/port.ts';
import { useOrLost } from '#src/lost.ts';
import { useData, useServes } from '#src/data-context.ts';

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
  const read = useQuery({
    queryKey: ['file.get', daemon, agent, path, thumb],
    queryFn: ({ signal }) =>
      readFile(client, { agent, path }, { thumb, drawnOnly: true, signal, onProgress: (read, size) => setGot({ path, read, size }) }),
    enabled: open,
    staleTime: Infinity,
    gcTime: 0,
    structuralSharing: false,
  });
  const q = useOrLost(read, { wanted: true });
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

/** The first of `places` a file is at. One the daemon would not read (a path it refuses, a machine that does not answer) stands only when
 *  no other has it, so its view says why; null for none. A daemon that is busy or away is thrown: it has not said. */
export async function firstFile(client: Pick<DaemonClient, 'call'>, places: FileRef[]): Promise<FileRef | null> {
  let unread: FileRef | null = null;
  for (const at of places) {
    try {
      await client.call('file.get', { path: at.path, ...(at.agent && { agent: at.agent }) });
      return at;
    } catch (e) {
      const { kind } = classify(e);
      if (kind === 'busy' || kind === 'transport') throw e;
      if (kind !== 'not_found') unread ??= at;
    }
  }
  return unread;
}

/** How often a file found nowhere is looked for again. */
const LOOK_AGAIN_MS = 3000;

/** firstFile while a screen shows it; null places are not known yet. */
export function useFirstFile(places: FileRef[] | null): { at: FileRef | null; looking: boolean; error: unknown } {
  const { client } = useStore();
  const { daemon } = useData();
  const { open } = useServes('file.get');
  // The client is the daemon's, which the key names.
  // eslint-disable-next-line @tanstack/query/exhaustive-deps
  const read = useQuery({
    queryKey: ['file.get', daemon, 'first', places],
    queryFn: () => firstFile(client, places ?? []),
    enabled: open && !!places,
    staleTime: Infinity,
    gcTime: 0,
    refetchInterval: (r) => (r.state.data ? false : LOOK_AGAIN_MS),
  });
  const q = useOrLost(read, { wanted: !!places });
  return { at: q.data ?? null, looking: q.isPending, error: q.data === undefined ? q.error : null };
}
