// Images on a message: the upload in chunks (attachment.put) and the read back (attachment.get). The functions take the client's `call`
// so they run in a test with no React; the hook gives an address to draw it from (the app's: port.ts), kept per image.
import { saidNo } from '#src/errors.ts';
import { useRead } from '#src/read.ts';
import { useCallback, useEffect, useState } from 'react';
import { RpcError, type Attachment } from '@handline/client';
import { useStore } from '@handline/app-react';
import { port, type FileData, type Picture } from '#src/port.ts';
import { newOperationId } from '#src/send-ops.ts';
import { useWrite } from '#src/write.ts';

// These mirror the daemon's limits (contract x-attachments); the contract carries them as prose, not as constants.
export const CHUNK = 512 * 1024;
export const MAX_IMAGE = 10 * 1024 * 1024;
export const MAX_PER_MESSAGE = 20;
/** What a person is told when a message would carry more. */
export const atMost = (what: 'files' | 'images'): string => `${MAX_PER_MESSAGE} ${what} at most`;
export const IMAGE_TYPES: Attachment['mime'][] = ['image/png', 'image/jpeg', 'image/gif', 'image/webp'];

const known = new Map<string, Attachment>();
/** An uploaded image remembered by id, so the row a send shows at once can draw it before the daemon's own arrives. */
export const rememberAttachment = (a: Attachment) => void known.set(a.id, a);
export const forgetAttachment = (id: string) => void known.delete(id);
/** Taken once, by the row a send shows: the daemon's own row carries the images from then on. */
export const knownAttachments = (ids: string[] = []): Attachment[] =>
  ids.flatMap((id) => {
    const a = known.get(id);
    known.delete(id);
    return a ?? [];
  });

type Call = (method: string, params: Record<string, unknown>) => Promise<unknown>;
type Mime = Attachment['mime'];
/** What attachment.get can answer: any file's type, as sent. */
type ReadMime = string;

/** Why a file cannot be attached, before anything is sent; null when it can. */
export function whyNotImage(f: { type: string; size: number; name: string }): string | null {
  if (!IMAGE_TYPES.includes(f.type)) return `${f.name}: not PNG, JPEG, GIF, WebP`;
  if (f.size > MAX_IMAGE) return `${f.name}: over 10 MB`;
  if (f.size === 0) return `${f.name}: the file is empty`;
  return null;
}

/** Why a file of any type cannot be attached (attachment.put keeps any type as sent; images are checked by their bytes); null when it can. */
export function whyNotFile(f: { type: string; size: number; name: string }): string | null {
  if (IMAGE_TYPES.includes(f.type)) return whyNotImage(f);
  if (f.size > MAX_IMAGE) return `${f.name}: over 10 MB`;
  if (f.size === 0) return `${f.name}: the file is empty`;
  return null;
}

/** One chunk as base64. `FileReader` rather than `Blob.arrayBuffer`, which React Native's Blob does not have. */
const chunkBase64 = (part: Blob) =>
  new Promise<string>((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result).replace(/^data:[^,]*,/, ''));
    r.onerror = () => reject(r.error ?? new Error('cannot read the file'));
    r.readAsDataURL(part);
  });

export const unbase64 = (s: string) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));

/** Sends the file chunk by chunk. Every chunk has its own operation id, and a chunk that did not get an answer is sent again under the same
 * one, so a lost reply is never written twice; a daemon holding a different length (`offset` refused) is followed from what it says it
 * holds. */
export type Upload = {
  call: Call;
  file: Blob;
  name: string;
  mime: Mime;
  onProgress?: (sent: number, total: number) => void;
  signal?: { aborted: boolean };
  into?: { folder: string; rel_path: string };
  draft?: string;
};

export async function uploadImage(upload: Upload): Promise<Attachment> {
  return (await putChunks(upload, {})).attachment!;
}

/** A file dropped on a shell or command window on another machine: sent to that machine (attachment.put, destination drop) and
 * answered with its path there. */
export async function uploadDrop(upload: Omit<Upload, 'into' | 'draft'> & { terminal: string }): Promise<string> {
  const { terminal, ...rest } = upload;
  return (await putChunks(rest, { destination: 'drop', terminal })).path!;
}

type Put = { upload: string; received: number; attachment?: Attachment; path?: string };

/** The chunks of one file, `every` sent with each; resolves with the last reply, the one that names the attachment or the path. */
async function putChunks(
  { call, file, name, mime, onProgress = () => {}, signal, into, draft }: Upload,
  every: Record<string, string>,
): Promise<Put> {
  const bytes = file.size;
  let offset = 0;
  let upload: string | undefined;
  for (;;) {
    if (signal?.aborted) throw new Error('cancelled');
    const data = await chunkBase64(file.slice(offset, offset + CHUNK));
    const params = {
      name,
      mime,
      bytes,
      data,
      ...every,
      ...(offset ? { offset } : (into ?? {})),
      ...(!offset && !upload && !into && draft ? { draft } : {}),
      ...(upload ? { upload } : {}),
      request_id: newOperationId(),
    };
    let r: Put | undefined;
    for (let tries = 0; !r; tries++) {
      if (signal?.aborted) throw new Error('cancelled');
      try {
        r = (await call('attachment.put', params)) as typeof r;
      } catch (e) {
        if (e instanceof RpcError && e.code === 'bad_request' && e.data?.field === 'offset' && typeof e.data.received === 'number') {
          offset = e.data.received;
          break;
        }
        // `transport` is the client's only lost-connection code (the contract has no timeout code).
        if (!(e instanceof RpcError && e.code === 'transport') || tries >= 2) throw e;
      }
    }
    if (!r) continue;
    upload = r.upload;
    offset = r.received;
    onProgress(offset, bytes);
    if (r.attachment || r.path) return r;
  }
}

/** A dropped folder as one attachment: attachment.folder opens it, then each file goes in at its path inside it, one after another.
 * `onProgress` counts bytes over all its files. Resolves with the folder once its last file is in; on a failure the opened folder is removed. */
export async function uploadFolder({
  call,
  name,
  files,
  onProgress = () => {},
  signal,
  draft,
}: {
  call: Call;
  name: string;
  files: { path: string; file: Blob; mime: Mime }[];
  onProgress?: (sent: number, total: number) => void;
  signal?: { aborted: boolean };
  draft?: string;
}): Promise<Attachment> {
  const total = files.reduce((n, f) => n + f.file.size, 0);
  if (signal?.aborted) throw new Error('cancelled');
  const opened = (await call('attachment.folder', { name, ...(draft ? { draft } : {}), request_id: newOperationId() })) as {
    attachment: Attachment;
  };
  let folder = opened.attachment;
  let done = 0;
  try {
    for (const f of files) {
      // The dropped path starts with the folder's own name; inside the folder it is the rest.
      const rel = f.path.split('/').slice(1).join('/') || f.path;
      const base = done;
      folder = await uploadImage({
        call,
        file: f.file,
        name: rel.split('/').pop()!,
        mime: f.mime,
        onProgress: (sent) => onProgress(base + sent, total),
        signal,
        into: {
          folder: folder.id,
          rel_path: rel,
        },
      });
      done += f.file.size;
    }
  } catch (e) {
    // A failed folder is not kept half full: a retry opens a fresh one.
    if (!draft) await call('attachment.remove', { id: folder.id, request_id: newOperationId() }).catch(() => {});
    throw e;
  }
  return folder;
}

/** `uploadImage` through the write door: the chunks are `attachment.put` writes. */
export function useUploadImage() {
  const put = useWrite('attachment.put');
  return (upload: Omit<Upload, 'call' | 'into'>) => uploadImage({ ...upload, call: (_m, p) => put.mutateAsync(p as never) });
}

/** `uploadDrop` through the write door. */
export function useUploadDrop() {
  const put = useWrite('attachment.put');
  return (upload: Omit<Upload, 'call' | 'into' | 'draft'> & { terminal: string }) =>
    uploadDrop({ ...upload, call: (_m, p) => put.mutateAsync(p as never) });
}

/** A file inside a folder attachment, as one id every read here takes: the folder's id, a slash, the file's path in it. */
export const folderFileId = (folder: string, path: string) => `${folder}/${path}`;
const splitId = (id: string) => {
  const at = id.indexOf('/');
  return at < 0 ? { id } : { id: id.slice(0, at), path: id.slice(at + 1) };
};

/** The bytes of an image: its small copy in one reply, or the original read to its end. */
export async function readImage(call: Call, id: string, { thumb }: { thumb: boolean }): Promise<FileData & { size: number }> {
  const parts: Uint8Array[] = [];
  let offset = 0;
  for (;;) {
    const r = (await call('attachment.get', { ...splitId(id), ...(thumb ? { thumb: true } : { offset }) })) as {
      mime: ReadMime;
      bytes: number;
      offset: number;
      data: string;
      done: boolean;
    };
    const chunk = unbase64(r.data);
    parts.push(chunk);
    offset += chunk.length;
    if (r.done || thumb || !chunk.length) return { mime: r.mime, parts, size: r.bytes };
  }
}

/** An attachment read back: an address to draw it from, its type and the whole file's size. */
export type ReadAttachment = Picture & { mime: string; size: number };
const urls = new Map<string, Promise<ReadAttachment | null>>();
/** What has been read, by key, so a picture already here draws on the first frame. */
const ready = new Map<string, ReadAttachment>();
/** The attachment to draw, read once per attachment and size; null when the daemon no longer has it. */
export const urlOf = (call: Call, id: string, { thumb }: { thumb: boolean }): Promise<ReadAttachment | null> => {
  const key = `${id}:${thumb ? 't' : 'o'}`;
  let p = urls.get(key);
  if (!p) {
    const made: Promise<ReadAttachment | null> = readImage(call, id, { thumb }).then(
      ({ mime, parts, size }) => {
        if (urls.get(key) !== made) return null; // dropped or deleted while it was read
        const read = { ...port().picture({ mime, parts }), mime, size };
        ready.set(key, read);
        return read;
      },
      (e) => {
        if (urls.get(key) === made) urls.delete(key); // a lost connection is tried again next time; a gone image stays null
        if (e instanceof RpcError && e.code === 'not_found') return null;
        throw e;
      },
    );
    p = made;
    urls.set(key, p);
  }
  return p;
};

/** Released originals kept for stepping back to them, oldest first (Map order), up to this many bytes in all. */
export const KEPT_ORIGINALS_BYTES = 50 * 1024 * 1024;
/** A released original not used again for this long is dropped. */
export const KEPT_ORIGINALS_MS = 10 * 60 * 1000;
const kept = new Map<string, { size: number; timer: ReturnType<typeof setTimeout> }>();
const unkeep = (key: string) => {
  clearTimeout(kept.get(key)?.timer);
  kept.delete(key);
};
const dropOriginal = (key: string) => {
  unkeep(key);
  const read = ready.get(key);
  ready.delete(key);
  urls.delete(key);
  read?.free();
};
const keepOriginal = (key: string, size: number) => {
  unkeep(key);
  kept.set(key, { size, timer: setTimeout(() => dropOriginal(key), KEPT_ORIGINALS_MS) });
  let total = [...kept.values()].reduce((n, k) => n + k.size, 0);
  for (const [k, { size: b }] of kept) {
    if (total <= KEPT_ORIGINALS_BYTES) break;
    dropOriginal(k);
    total -= b;
  }
};

const removedIds = new Set<string>();
const onRemoved = new Set<(id: string) => void>();
/** The founder deleted this image: what draws it from the cache goes blank at once and says it was deleted. */
export function markRemoved(id: string): void {
  removedIds.add(id);
  for (const key of [`${id}:t`, `${id}:o`]) {
    unkeep(key);
    const read = ready.get(key);
    ready.delete(key);
    read?.free();
    urls.set(key, Promise.resolve(null));
  }
  onRemoved.forEach((f) => f(id));
}

/** The attachment as already read, or undefined: lets a hook draw it on the first frame. */
export const readyOf = (id: string, { thumb }: { thumb: boolean }): ReadAttachment | undefined => ready.get(`${id}:${thumb ? 't' : 'o'}`);

const holders = new Map<string, number>();
/** Holds an original; the returned call lets go of it. Once nobody holds it, it is kept among the recent originals, and the
 * oldest of those is dropped past `KEPT_ORIGINALS_BYTES`; a dropped one is read again on its next use. */
export const holdOriginal = (id: string): (() => void) => {
  const key = `${id}:o`;
  holders.set(key, (holders.get(key) ?? 0) + 1);
  unkeep(key);
  return () => {
    const left = (holders.get(key) ?? 1) - 1;
    if (left > 0) return void holders.set(key, left);
    holders.delete(key);
    void urls.get(key)?.then(
      (u) => {
        if (holders.has(key) || removedIds.has(id)) return;
        if (u && ready.get(key) === u) keepOriginal(key, u.size);
      },
      () => {},
    );
  };
};

/** Reads an original ahead of its showing (the next picture in a viewer), kept as a released one is. */
export const preloadOriginal = (call: Call, id: string): void => {
  const letGo = holdOriginal(id);
  void urlOf(call, id, { thumb: false }).then(letGo, letGo);
};

/** `preloadOriginal` with this window's client. */
export function usePreloadOriginal(): (id: string) => void {
  const store = useStore();
  return useCallback((id: string) => preloadOriginal((m, p) => store.client.call(m as never, p as never), id), [store]);
}

/** An attachment as a URL once read (`attempt` up reads it again after a failure), with its type and size: `gone` when the daemon has dropped it (the name is shown without the picture), `failed` when the read itself failed. */
export function useAttachmentUrl(
  id: string,
  { thumb, attempt = 0 }: { thumb: boolean; attempt?: number },
): { url: string | null; mime: string | null; size: number | null; gone: boolean; failed: boolean; removed: boolean } {
  const store = useStore();
  const key = `${id}:${thumb ? 't' : 'o'}`;
  const [state, setState] = useState<{ key: string; read: ReadAttachment | null; gone: boolean; failed: boolean }>(() => ({
    key,
    read: readyOf(id, { thumb }) ?? null,
    gone: false,
    failed: false,
  }));
  const [removed, setRemoved] = useState(removedIds.has(id));
  useEffect(() => {
    const f = (gone: string) => {
      if (gone !== id) return;
      setRemoved(true);
      setState({ key, read: null, gone: true, failed: false });
    };
    onRemoved.add(f);
    return () => void onRemoved.delete(f);
  }, [id, key]);
  useEffect(() => {
    let live = true;
    const letGo = thumb ? undefined : holdOriginal(id);
    setState({ key, read: readyOf(id, { thumb }) ?? null, gone: false, failed: false });
    urlOf((m, p) => store.client.call(m as never, p as never), id, { thumb }).then(
      (read) => live && setState({ key, read, gone: read === null, failed: false }),
      () => live && setState({ key, read: null, gone: false, failed: true }),
    );
    return () => {
      live = false;
      letGo?.();
    };
  }, [store, id, thumb, key, attempt]); // a higher `attempt` reads it again
  // A step to another picture draws it at once when it is already here, before the effect runs.
  const now = state.key === key ? state : { read: readyOf(id, { thumb }) ?? null, gone: false, failed: false };
  const { read, gone, failed } = now;
  return { url: read?.url ?? null, mime: read?.mime ?? null, size: read?.size ?? null, gone, failed, removed: removed && gone };
}

/** Reads an attachment's whole file, for saving it. */
export function useReadAttachment(): (id: string) => Promise<FileData> {
  const store = useStore();
  return useCallback(
    async (id: string) => {
      const { mime, parts } = await readImage((m, p) => store.client.call(m as never, p as never), id, { thumb: false });
      return { mime, parts };
    },
    [store],
  );
}

/** A file of a folder attachment, as attachment.files lists it. */
export type FolderFile = { path: string; name: string; mime: string; size: number };

/** A folder's files; null until read, empty when the read fails. */
export function useFolderFiles(id: string): FolderFile[] | null {
  const r = useRead('attachment.files', { id });
  return saidNo(r) ? [] : (r.data?.files ?? null);
}
