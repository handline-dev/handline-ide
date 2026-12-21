// The fake daemon's images: attachment.put takes a file in chunks, attachment.get gives it back, a message or a task's text names the finished ones.
// Image bytes live here only; the replay store (replies, events) holds a digest or the Attachment, never the data.
import { createHash, randomBytes } from 'node:crypto';
import type { Attachment, ImagePart, CommentFile, TextPart } from '@handline/contract';
import { Failure, invalidParams, refused } from '#src/errors.ts';

// These mirror the contract's x-attachments limits (kept in prose there; app-data holds the client's copy).
export const CHUNK = 512 * 1024;
export const MAX_IMAGE = 10 * 1024 * 1024;
export const MAX_PER_MESSAGE = 20;
const MAX_OPEN = 60;
const MAX_UNSENT = 400 * 1024 * 1024;

type Mime = string;
const MAGIC: [Mime, number[]][] = [
  ['image/png', [0x89, 0x50, 0x4e, 0x47]],
  ['image/jpeg', [0xff, 0xd8, 0xff]],
  ['image/gif', [0x47, 0x49, 0x46, 0x38]],
  ['image/webp', [0x52, 0x49, 0x46, 0x46]],
];
const typeOf = (b: Buffer): Mime | undefined => MAGIC.find(([, sig]) => sig.every((x, i) => b[i] === x))?.[0];
/** A type/subtype, as Attachment.mime says. */
const MIME = /^[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]*\/[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]*$/;
const newId = () => randomBytes(8).toString('hex');

/** The ids a text names, in order: `![caption](attachment:ID)` and nothing else (x-attachments, texts). */
export const refs = (text: string): string[] =>
  [...text.matchAll(/!\[[^\]]*\]\(attachment:(?<id>[^)]*)\)/g)].map((m) => m.groups?.id ?? '');

interface Upload {
  name: string;
  mime: Mime;
  bytes: number;
  parts: Buffer[];
  received: number;
}
interface Stored extends Attachment {
  data: Buffer;
  sent: boolean;
}

export class FakeAttachments {
  /** The permitted local files a test or demo makes available by absolute path. */
  readonly localFiles = new Map<string, { mime: string; data: Buffer }>();
  private uploads = new Map<string, Upload>();
  private files = new Map<string, Stored>();
  /** A folder's files by their path in it (mime inode/directory). */
  private folders = new Map<string, Map<string, { name: string; mime: string; data: Buffer }>>();
  /** Ids the founder removed (attachment.remove): reads say gone and removed. */
  private removed = new Set<string>();
  /** Ids a test or the daemon's clock has let go of: attachment.get answers not_found. */
  expire(id: string) {
    this.files.delete(id);
  }

  /** attachment.remove's check and, unless dry, the removal: false when already removed; a malformed id is bad_request, an unknown one
   *  not_found. */
  remove(id: unknown, dry: boolean): boolean {
    if (typeof id !== 'string' || !/^[0-9a-f]{16}$/.test(id)) throw invalidParams('id is an attachment id', 'id');
    if (this.removed.has(id)) return false;
    if (!this.files.has(id)) throw new Failure('not_found', `no image ${id}`, { what: 'attachment', name: id });
    if (!dry) {
      this.files.delete(id);
      this.removed.add(id);
    }
    return true;
  }

  /** An image part or comment file of a removed id, as reads give it; anything else as it is. */
  marked<T extends ImagePart | CommentFile | TextPart>(x: T): T {
    const id = 'image' in x ? x.image.id : 'id' in x ? x.id : undefined;
    if (id === undefined || !this.removed.has(id)) return x;
    return 'image' in x ? ({ image: { id }, caption: x.caption, gone: true, removed: true } as T) : { ...x, gone: true, removed: true };
  }

  /** A file a comment carries (an image or Markdown), kept as the daemon keeps one; a test passes the returned id as task.comment.add `files`. */
  addCommentFile(name: string, mime: CommentFile['mime'], data: Buffer): CommentFile {
    const file: CommentFile = { id: newId(), kind: kindOf(mime), name, mime, bytes: data.length };
    this.files.set(file.id, { ...file, mime: mime, data, sent: true });
    return file;
  }

  /** The CommentFile for an id `addCommentFile` gave. */
  commentFile(id: string): CommentFile {
    const f = this.files.get(id);
    if (!f) throw new Failure('not_found', 'That file is gone.');
    const mime = f.mime as CommentFile['mime'];
    if (mime.startsWith('video/')) return { id, kind: 'video', name: f.name, mime, bytes: f.bytes, poster: null };
    return { id, kind: kindOf(mime), name: f.name, mime, bytes: f.bytes };
  }

  put(p: Record<string, unknown>): { upload: string; received: number; attachment?: Attachment } {
    const { name, mime, bytes, data } = p as { name: string; mime: Mime; bytes: number; data: string };
    const offset = typeof p.offset === 'number' ? p.offset : 0;
    if (typeof mime !== 'string' || mime.length > 100 || !MIME.test(mime))
      throw invalidParams('mime is a type such as application/pdf.', 'mime');
    if (!Number.isInteger(bytes) || bytes < 1) throw invalidParams('bytes is the whole file size', 'bytes');
    if (bytes > MAX_IMAGE) throw refused({ gate: 'limit', reason: 'A file is at most 10 MiB.' });
    const chunk = Buffer.from(data, 'base64');
    if (chunk.length > CHUNK) throw invalidParams('A chunk is at most 512 KiB of file.', 'data');
    let id = p.upload as string | undefined;
    let up: Upload | undefined;
    if (id === undefined) {
      if (offset !== 0) throw invalidParams('The first chunk starts at 0.', 'offset');
      if (this.uploads.size >= MAX_OPEN) throw refused({ gate: 'limit', reason: 'Too many uploads are open.' });
      if (this.unsent() + bytes > MAX_UNSENT) throw refused({ gate: 'limit', reason: 'Too many unsent images.' });
      id = newId();
      up = { name: String(name).split(/[\\/]/).pop() || 'image', mime, bytes, parts: [], received: 0 };
      this.uploads.set(id, up);
    } else {
      up = this.uploads.get(id);
      if (!up) throw new Failure('not_found', 'That upload is unknown or expired.');
      if (offset !== up.received)
        throw Object.assign(
          new Failure('bad_request', 'offset is not what the daemon holds.', { field: 'offset', received: up.received }),
          { rpc: -32602 },
        );
    }
    up.parts.push(chunk);
    up.received += chunk.length;
    if (up.received < up.bytes) return { upload: id, received: up.received };
    this.uploads.delete(id);
    const all = Buffer.concat(up.parts);
    if (all.length !== up.bytes || (MAGIC.some(([m]) => m === up.mime) && typeOf(all) !== up.mime))
      throw invalidParams('The file is not the type it says.', 'data');
    const attachment: Attachment = { id: newId(), name: up.name, mime: up.mime, bytes: up.bytes };
    this.files.set(attachment.id, { ...attachment, data: all, sent: false });
    return { upload: id, received: up.received, attachment };
  }

  /** An image (or, mime given, another file) the daemon already holds, as a seed needs one without an upload. */
  add(name: string, data: Buffer, mime = typeOf(data)): Attachment {
    if (!mime) throw new Error(`${name} is not an image`);
    const attachment: Attachment = { id: newId(), name, mime, bytes: data.length };
    this.files.set(attachment.id, { ...attachment, data, sent: false });
    return attachment;
  }

  /** Prepare a fixture as a kept attachment without reading from the machine or saving anything until the change fits. */
  stageLocal(path: string, picture: boolean): { attachment: Attachment; keep: () => void; matches: (id: string) => boolean } {
    const file = this.localFiles.get(path);
    if (!file) throw new Failure('not_found', `no local file ${path}`, { what: 'file' });
    if (picture && !file.mime.startsWith('image/')) throw invalidParams('a picture needs an image file', 'ops');
    const attachment = { id: newId(), name: path.split('/').pop()!, mime: file.mime, bytes: file.data.length };
    return {
      attachment,
      keep: () => this.files.set(attachment.id, { ...attachment, data: file.data, sent: true }),
      matches: (id) => this.files.get(id)?.data.equals(file.data) === true,
    };
  }

  /** A folder of files the daemon already holds, as a seed needs one without an upload. */
  addFolder(name: string, files: { path: string; data: Buffer; mime: string }[]): Attachment {
    const bytes = files.reduce((n, x) => n + x.data.length, 0);
    const attachment: Attachment = { id: newId(), name, mime: 'inode/directory', bytes, files: files.length };
    this.files.set(attachment.id, { ...attachment, data: Buffer.alloc(0), sent: true });
    this.folders.set(attachment.id, new Map(files.map((x) => [x.path, { name: x.path.split('/').pop()!, mime: x.mime, data: x.data }])));
    return attachment;
  }

  /** attachment.files: a folder's files, sorted by path. */
  private list(p: Record<string, unknown>) {
    const files = this.folders.get(String(p.id));
    if (!files) throw invalidParams('id is a folder', 'id');
    return {
      files: [...files]
        .sort(([a], [b]) => a.localeCompare(b))
        .map(([path, x]) => ({ path, name: x.name, mime: x.mime, size: x.data.length })),
    };
  }

  /** What kept attachment `id` is; null when there is none. */
  info(id: string): Attachment | null {
    const f = this.files.get(id);
    if (!f) return null;
    const { data: _d, sent: _s, ...a } = f;
    return a;
  }

  /** The thumbnail is the original here (no image library): tests use images small enough for one reply. */
  get(p: Record<string, unknown>) {
    const folder = this.folders.get(String(p.id));
    if (folder && typeof p.path !== 'string') throw invalidParams('a folder has no bytes: name one of its files as path', 'id');
    const inner = folder?.get(String(p.path));
    if (folder && !inner) throw invalidParams('path is not a file of the folder', 'path');
    const f = inner ?? this.files.get(String(p.id));
    if (!f) throw new Failure('not_found', 'That image is gone.', { what: 'attachment', name: String(p.id) });
    const thumb = p.thumb === true;
    const offset = thumb ? 0 : typeof p.offset === 'number' ? p.offset : 0;
    const end = Math.min(f.data.length, offset + (thumb ? 256 * 1024 : CHUNK));
    return {
      mime: f.mime,
      bytes: f.data.length,
      offset,
      data: f.data.subarray(offset, end).toString('base64'),
      done: end >= f.data.length,
    };
  }

  /** What a message carries (x-attachments, flow): the images its body names, then the listed ids (chat.send attachments) it does not name,
   * each once and at most MAX_PER_MESSAGE in all, checked as a task's text is and claimed. Not listed with a task. An id may be sent again. */
  message = (body: string, ids: unknown, task: unknown): { attachments: Attachment[]; parts?: (TextPart | ImagePart)[] } => {
    if (ids !== undefined && (!Array.isArray(ids) || !ids.length || ids.length > MAX_PER_MESSAGE || task !== undefined))
      throw invalidParams(`attachments is 1 to ${MAX_PER_MESSAGE} attachment ids, and not with a task.`, 'attachments');
    const named = refs(body);
    const extra = [...new Set(((ids ?? []) as unknown[]).map(String))].filter((id) => !named.includes(id));
    if (extra.length && new Set([...named, ...extra]).size > MAX_PER_MESSAGE)
      throw invalidParams(`At most ${MAX_PER_MESSAGE} images to a message.`, 'attachments');
    this.check(body, { was: '', field: 'body', agent: false, shown: () => new Set() });
    for (const id of extra) this.checkId(id, 'attachments');
    for (const id of extra) this.files.get(id)!.sent = true;
    const image = (id: string): Attachment => {
      const { data: _d, sent: _s, ...a } = this.files.get(id)!;
      return a;
    };
    const attachments = [...new Set(named)]
      .filter((id) => this.files.has(id))
      .map(image)
      .concat(extra.map(image));
    let parts = this.parts(body, { agent: false });
    if (extra.length) parts = [...(parts ?? (body ? [{ text: body }] : [])), ...extra.map((id) => ({ image: image(id), caption: '' }))];
    return { attachments, ...(parts ? { parts } : {}) };
  };

  /** What a task write may name in `field` (x-attachments, texts): at most MAX_PER_MESSAGE images, each finished and kept, and for an agent only one a
   * task already shows. An image the replaced text (`was`) names is not checked again. The new ones are claimed, as a message's are. */
  check(text: string, { was, field, agent, shown }: { was: string; field: string; agent: boolean; shown: () => Set<string> }): void {
    const ids = refs(text);
    if (ids.length > MAX_PER_MESSAGE) throw invalidParams(`${field} names more than ${MAX_PER_MESSAGE} images`, field);
    const kept = new Set(refs(was));
    const named = ids.filter((id) => !kept.has(id));
    for (const id of named) {
      this.checkId(id, field);
      if (agent && !shown().has(id))
        throw refused({ gate: 'role', reason: `attachment:${id} is named by no task: an agent names only an image a task shows` });
    }
    for (const id of named) this.files.get(id)!.sent = true;
  }

  /** Whether a write may name id in field: well formed, its upload finished, still kept. */
  private checkId(id: string, field: string): void {
    if (!/^[0-9a-f]{16}$/.test(id)) throw invalidParams(`attachment:${id} is not an attachment id`, field);
    if (this.uploads.has(id)) throw invalidParams(`attachment:${id} is an upload that has not finished`, field);
    if (!this.files.has(id)) throw new Failure('not_found', `no image ${id}`, { what: 'attachment', name: id });
  }

  /** text cut at the images it names (TextPart, ImagePart), or undefined when it names none; an agent gets each image's path. */
  parts(text: string, { agent }: { agent: boolean }): (TextPart | ImagePart)[] | undefined {
    const out: (TextPart | ImagePart)[] = [];
    let at = 0;
    for (const m of text.matchAll(/!\[(?<caption>[^\]]*)\]\(attachment:(?<id>[^)]*)\)/g)) {
      if (m.index > at) out.push({ text: text.slice(at, m.index) });
      at = m.index + m[0].length;
      const f = this.files.get(m.groups?.id ?? '');
      if (!f) out.push(this.marked({ image: { id: m.groups?.id ?? '' }, caption: m.groups?.caption ?? '', gone: true }));
      else {
        const { data: _d, sent: _s, ...image } = f;
        out.push({
          image,
          caption: m.groups?.caption ?? '',
          ...(agent ? { path: `/fake-daemon/attachments/${f.id}.${f.mime.startsWith('image/') ? f.mime.slice(6) : 'bin'}` } : {}),
        });
      }
    }
    if (!out.length) return undefined;
    if (at < text.length) out.push({ text: text.slice(at) });
    return out;
  }

  /** The attachment.* methods. */
  call(method: string, p: Record<string, unknown>, ok: (said: string, extra?: object) => object) {
    return method === 'attachment.put' ? ok('Received.', this.put(p)) : method === 'attachment.files' ? this.list(p) : this.get(p);
  }

  private unsent() {
    return (
      [...this.files.values()].filter((f) => !f.sent).reduce((n, f) => n + f.bytes, 0) +
      [...this.uploads.values()].reduce((n, u) => n + u.bytes, 0)
    );
  }
}

const kindOf = (mime: CommentFile['mime']): Exclude<CommentFile['kind'], 'video'> =>
  mime === 'text/markdown' ? 'markdown' : mime.startsWith('audio/') ? 'audio' : 'image';

/** A write's params with image data swapped for its digest: what the replay store keeps to tell a retry from a different call. */
export const keptParams = (p: Record<string, unknown>): Record<string, unknown> =>
  typeof p.data === 'string' ? { ...p, data: createHash('sha1').update(p.data).digest('hex') } : p;
