// The fake daemon's images: attachment.put takes a file in chunks, attachment.folder opens a folder they go in, attachment.get gives it back, a message or a task's text names the finished ones.
// Image bytes live here only; the replay store (replies, events) holds a digest or the Attachment, never the data.
import { createHash, randomBytes } from 'node:crypto';
import type { Attachment, ImagePart, CommentFile, TextPart } from '@handline/contract';
import { Failure, invalidParams, refused } from '#src/errors.ts';
import { filePaths, pathRefs, validRel, type LocalFiles } from '#src/localfiles.ts';
import { DiscardedDrafts, draftOf } from '#src/attachment-drafts.ts';

// These mirror the contract's x-attachments limits (kept in prose there; app-data holds the client's copy).
export const CHUNK = 512 * 1024;
export const MAX_IMAGE = 10 * 1024 * 1024;
export const MAX_PER_MESSAGE = 20;
const MAX_OPEN = 60;
const MAX_UNSENT = 400 * 1024 * 1024;
const MAX_FILES = 2000;
const MAX_MEDIA = 100 * 1024 * 1024;
const FOLDER = 'inode/directory';
/** The types a folder's file has by its ending, whatever its upload said. */
const BY_ENDING: Record<string, string | undefined> = {
  '.md': 'text/markdown',
  '.markdown': 'text/markdown',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.gif': 'image/gif',
  '.webp': 'image/webp',
  '.svg': 'image/svg+xml',
  '.pdf': 'application/pdf',
  '.json': 'application/json',
  '.html': 'text/html',
  '.htm': 'text/html',
  '.css': 'text/css',
  '.mp4': 'video/mp4',
  '.mov': 'video/quicktime',
  '.m4a': 'audio/mp4',
  '.mp3': 'audio/mpeg',
  '.wav': 'audio/wav',
};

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
/** What a comment's files may be (task.comment.add files). */
const COMMENT_MIME = /^(?:image\/(?:png|jpeg|gif|webp)|text\/markdown|video\/(?:mp4|quicktime)|audio\/(?:mp4|mpeg|wav))$/;
const newId = () => randomBytes(8).toString('hex');

/** The ids a text names, in order: `![caption](attachment:ID)` and nothing else (x-attachments, texts). */
export const refs = (text: string): string[] =>
  [...text.matchAll(/!\[[^\]]*\]\(attachment:(?<id>[^)]*)\)/g)].map((m) => m.groups?.id ?? '');

interface Upload {
  draft?: string;
  name: string;
  mime: Mime;
  bytes: number;
  parts: Buffer[];
  received: number;
  /** The folder it goes in, and its path there. */
  into?: { folder: string; rel: string };
}
interface Stored extends Attachment {
  draft?: string;
  data: Buffer;
  sent: boolean;
}

/** What a message carries: its attachments, the paths sent by reference, and its body cut at its images. */
export interface Carried {
  attachments: Attachment[];
  refs?: string[];
  parts?: (TextPart | ImagePart)[];
}

export class FakeAttachments {
  /** The permitted local files a test or demo makes available by absolute path. */
  readonly localFiles: LocalFiles = new Map();
  private uploads = new Map<string, Upload>();
  private files = new Map<string, Stored>();
  private readonly discardedDrafts: DiscardedDrafts;
  /** A folder's files by their path in it (mime inode/directory). */
  private folders = new Map<string, Map<string, { name: string; mime: string; data: Buffer }>>();
  /** Ids the founder removed (attachment.remove): reads say gone and removed. */
  private removed = new Set<string>();

  constructor(now: () => Date) {
    this.discardedDrafts = new DiscardedDrafts(now);
  }

  /** How many attachments are kept. */
  get count(): number {
    return this.files.size;
  }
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
      this.deleteFile(id);
      this.removed.add(id);
    }
    return true;
  }

  private deleteFile(id: string): void {
    this.files.delete(id);
    if (!this.folders.delete(id)) return;
    for (const [upload, up] of this.uploads) if (up.into?.folder === id) this.uploads.delete(upload);
  }

  private discard(drafts: unknown, person: string): { discarded: number; kept: number } {
    const keys = this.discardedDrafts.remember(drafts, person);
    let discarded = 0;
    let kept = 0;
    for (const [id, file] of this.files) {
      if (file.draft === undefined || !keys.has(file.draft)) continue;
      if (file.sent) kept++;
      else {
        this.deleteFile(id);
        discarded++;
      }
    }
    for (const [id, upload] of this.uploads) {
      if (upload.draft !== undefined && keys.has(upload.draft)) {
        this.uploads.delete(id);
        discarded++;
      }
    }
    return { discarded, kept };
  }

  /** An image part or comment file of a removed id, as reads give it; anything else as it is. */
  marked<T extends ImagePart | CommentFile | TextPart>(x: T): T {
    const id = 'image' in x ? x.image.id : 'id' in x ? x.id : undefined;
    if (id === undefined || !this.removed.has(id)) return x;
    return 'image' in x ? ({ image: { id }, caption: x.caption, gone: true, removed: true } as T) : { ...x, gone: true, removed: true };
  }

  /** A file a comment carries (an image or Markdown), kept as the daemon keeps one, for TaskComments.commentWithFiles. */
  addCommentFile(name: string, mime: CommentFile['mime'], data: Buffer): CommentFile {
    const file: CommentFile = { id: newId(), kind: kindOf(mime), name, mime, bytes: data.length };
    this.files.set(file.id, { ...file, mime: mime, data, sent: true });
    return file;
  }

  /** The CommentFile for an id `addCommentFile` gave. */
  commentFile(id: string): CommentFile {
    const f = this.files.get(id);
    if (!f) throw new Failure('not_found', 'That file is gone.');
    return commentFileOf(f);
  }

  /** task.comment.add's files: the fixtures at these absolute paths, checked now and kept when `keep` runs, once the comment is accepted.
   * A fixture stands for a file its caller may read: the daemon's rule on where an agent's files may be is not modelled. */
  stageCommentFiles(files: unknown): { files: CommentFile[]; keep: () => void } {
    const staged = filePaths(files, MAX_PER_MESSAGE).map((path) => {
      if (!path.startsWith('/')) throw invalidParams(`a file is named by its absolute path: ${path}`, 'files');
      const local = this.localFiles.get(path);
      if (!local) throw invalidParams(`cannot read the file ${path}`, 'files');
      if (!COMMENT_MIME.test(local.mime)) throw invalidParams(`${path} is not a type a comment carries`, 'files');
      const max = /^(?:video|audio)\//.test(local.mime) ? MAX_MEDIA : MAX_IMAGE;
      if (local.data.length > max) throw invalidParams(`${path} is over ${max / 1024 / 1024} MiB`, 'files');
      return { id: newId(), name: fileName(path), mime: local.mime, bytes: local.data.length, data: local.data, sent: true };
    });
    const stem = (name: string) => name.replace(/\.[^.]*$/, '');
    return {
      files: staged.map((f) => {
        const file = commentFileOf(f);
        if (file.kind !== 'video') return file;
        return { ...file, poster: staged.filter((x) => x.mime.startsWith('image/') && stem(x.name) === stem(f.name)).pop()?.id ?? null };
      }),
      keep: () => staged.forEach((f) => this.files.set(f.id, f)),
    };
  }

  /** attachment.put. A refusal of a folder's file names it first, by its path in the folder. */
  private put(p: Record<string, unknown>, person: string): { upload: string; received: number; attachment?: Attachment } {
    const draft = 'draft' in p ? draftOf(p.draft, person, 'draft') : undefined;
    if (draft !== undefined && ((p.offset ?? 0) !== 0 || p.upload || p.folder || p.destination === 'drop'))
      throw invalidParams('draft goes on the first chunk of a standalone attachment', 'draft');
    const rel = p.rel_path ?? this.uploads.get(String(p.upload))?.into?.rel;
    try {
      return this.putChunk(p, draft);
    } catch (e) {
      if (!(e instanceof Failure) || typeof rel !== 'string' || !validRel(rel)) throw e;
      e.message = `${rel}: ${e.message}`;
      if (e.data.reason) e.data.reason = e.message;
      throw e;
    }
  }

  private putChunk(p: Record<string, unknown>, draft?: string): { upload: string; received: number; attachment?: Attachment } {
    const { name, mime, bytes, data } = p as { name: string; mime: Mime; bytes: number; data: string };
    const offset = typeof p.offset === 'number' ? p.offset : 0;
    if (typeof mime !== 'string' || mime.length > 100 || !MIME.test(mime) || mime === FOLDER)
      throw invalidParams('mime is a type such as application/pdf.', 'mime');
    const into = intoOf(p);
    // An empty file goes only into a folder, as one empty chunk.
    if (!Number.isInteger(bytes) || bytes < (into ? 0 : 1)) throw invalidParams('bytes is the whole file size', 'bytes');
    const chunk = Buffer.from(data, 'base64');
    if (chunk.length > CHUNK) throw invalidParams('A chunk is at most 512 KiB of file.', 'data');
    let id = (p.upload === '' ? undefined : (p.upload ?? undefined)) as string | undefined;
    let up: Upload | undefined;
    if (id === undefined) {
      if (offset !== 0) throw invalidParams('The first chunk starts at 0.', 'offset');
      this.discardedDrafts.check(draft);
      if (into) this.checkInto(into);
      else if (bytes > MAX_IMAGE) throw refused({ gate: 'limit', reason: 'A file is at most 10 MiB.' });
      this.checkOpen();
      if (this.unsent() + bytes > MAX_UNSENT) throw refused({ gate: 'limit', reason: 'Too many unsent images.' });
      id = newId();
      up = { name: fileName(String(name)) || 'image', mime, bytes, parts: [], received: 0, draft, ...(into && { into }) };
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
    if (up.into && all.length === up.bytes) return { upload: id, received: up.received, attachment: this.finishInto(up, up.into, all) };
    if (all.length !== up.bytes || (MAGIC.some(([m]) => m === up.mime) && typeOf(all) !== up.mime))
      throw invalidParams('The file is not the type it says.', 'data');
    const attachment: Attachment = { id: newId(), name: up.name, mime: up.mime, bytes: up.bytes };
    this.files.set(attachment.id, { ...attachment, data: all, sent: false, draft: up.draft });
    return { upload: id, received: up.received, attachment };
  }

  /** attachment.folder: opens an empty folder, which counts as an open upload until a message names it. */
  private openFolder(p: Record<string, unknown>, person: string): Attachment {
    const draft = 'draft' in p ? draftOf(p.draft, person, 'draft') : undefined;
    const name = typeof p.name === 'string' ? fileName(p.name) : '';
    if (!name) throw invalidParams("name is the folder's name", 'name');
    this.discardedDrafts.check(draft);
    this.checkOpen();
    const attachment: Attachment = { id: newId(), name, mime: FOLDER, bytes: 0, files: 0 };
    this.files.set(attachment.id, { ...attachment, data: Buffer.alloc(0), sent: false, draft });
    this.folders.set(attachment.id, new Map());
    return attachment;
  }

  /** The open uploads and the folders no message has named yet share one limit. */
  private checkOpen(): void {
    const folders = [...this.folders.keys()].filter((id) => this.files.get(id)?.sent === false).length;
    if (this.uploads.size + folders >= MAX_OPEN) throw refused({ gate: 'limit', reason: 'Too many uploads are open.' });
  }

  /** A first chunk that goes into a folder: the folder is kept and not sent, has room, and holds nothing at that path. */
  private checkInto({ folder, rel }: { folder: string; rel: string }): void {
    if (!validRel(rel)) throw invalidParams('rel_path is a path inside the folder: no empty, . or .. part, no leading /', 'rel_path');
    if (!/^[0-9a-f]{16}$/.test(folder)) throw invalidParams('folder is an attachment id', 'folder');
    const kept = this.files.get(folder);
    if (!kept) throw new Failure('not_found', `no folder ${folder}`, { what: 'attachment', name: folder });
    const files = this.folders.get(folder);
    if (!files) throw invalidParams('folder is an id from attachment.folder', 'folder');
    if (kept.sent) throw invalidParams('the folder was sent already: open another', 'folder');
    const uploading = [...this.uploads.values()].filter((up) => up.into?.folder === folder);
    if (uploading.some((up) => up.into?.rel === rel) || taken(files, rel))
      throw invalidParams(`the folder already has a file at ${rel}`, 'rel_path');
    if (files.size + uploading.length >= MAX_FILES) throw refused({ gate: 'limit', reason: `a folder holds at most ${MAX_FILES} files` });
  }

  /** A whole upload takes its place in its folder; the answer is the folder as it is now. */
  private finishInto(up: Upload, { folder, rel }: { folder: string; rel: string }, data: Buffer): Attachment {
    const kept = this.files.get(folder);
    const files = this.folders.get(folder);
    if (!kept || !files) throw new Failure('not_found', `no folder ${folder}`, { what: 'attachment', name: folder });
    if (taken(files, rel)) throw invalidParams(`the folder already has a file at or above ${rel}`, 'rel_path');
    files.set(rel, { name: fileName(rel), mime: BY_ENDING[/\.[^.]+$/.exec(rel.toLowerCase())?.[0] ?? ''] ?? up.mime, data });
    kept.bytes += data.length;
    kept.files = files.size;
    return this.info(folder)!;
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
    const attachment: Attachment = { id: newId(), name, mime: FOLDER, bytes, files: files.length };
    this.files.set(attachment.id, { ...attachment, data: Buffer.alloc(0), sent: true });
    this.folders.set(attachment.id, new Map(files.map((x) => [x.path, { name: x.path.split('/').pop()!, mime: x.mime, data: x.data }])));
    return attachment;
  }

  /** attachment.files: a folder's files, sorted by path. */
  private list(p: Record<string, unknown>) {
    const id = String(p.id);
    const files = this.folders.get(id);
    if (!files && !this.files.has(id)) throw new Failure('not_found', `no folder ${id}`, { what: 'attachment', name: id });
    if (!files) throw invalidParams('id is a folder', 'id');
    return {
      files: [...files]
        .sort(([a], [b]) => Buffer.compare(Buffer.from(a), Buffer.from(b)))
        .map(([path, x]) => ({ path, name: x.name, mime: x.mime, size: x.data.length })),
    };
  }

  /** What kept attachment `id` is; null when there is none. */
  info(id: string): Attachment | null {
    const f = this.files.get(id);
    if (!f) return null;
    const { data: _d, sent: _s, draft: _draft, ...a } = f;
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
   * each once and at most MAX_PER_MESSAGE in all, checked as a task's text is and claimed. Not listed with a task. An id may be sent again.
   * Then the paths sent by reference (chat.send refs), which count with them and are refused first. */
  message = (body: string, p: Record<string, unknown>, owner: boolean): Carried => {
    const { attachments: ids, task } = p;
    if (ids !== undefined && (!Array.isArray(ids) || !ids.length || ids.length > MAX_PER_MESSAGE || task !== undefined))
      throw invalidParams(`attachments is 1 to ${MAX_PER_MESSAGE} attachment ids, and not with a task.`, 'attachments');
    const named = refs(body);
    const extra = [...new Set(((ids ?? []) as unknown[]).map(String))].filter((id) => !named.includes(id));
    const count = new Set([...named, ...extra]).size;
    const paths = pathRefs(this.localFiles, p, { owner, named: count, max: MAX_PER_MESSAGE });
    if (extra.length && count > MAX_PER_MESSAGE) throw invalidParams(`At most ${MAX_PER_MESSAGE} images to a message.`, 'attachments');
    for (const id of extra) this.checkId(id, 'attachments');
    // Last, since it claims: a refused message claims nothing.
    this.check(body, { was: '', field: 'body', agent: false, shown: () => new Set() });
    for (const id of extra) this.files.get(id)!.sent = true;
    const image = (id: string): Attachment => this.info(id)!;
    const attachments = [...new Set(named)]
      .filter((id) => this.files.has(id))
      .map(image)
      .concat(extra.map(image));
    let parts = this.parts(body, { agent: false });
    if (extra.length) parts = [...(parts ?? (body ? [{ text: body }] : [])), ...extra.map((id) => ({ image: image(id), caption: '' }))];
    return { attachments, ...(paths.length ? { refs: paths } : {}), ...(parts ? { parts } : {}) };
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
    if (this.folders.get(id)?.size === 0) throw invalidParams(`attachment:${id} is a folder no file has finished in`, field);
    if ([...this.uploads.values()].some((up) => up.into?.folder === id))
      throw invalidParams(`attachment:${id} is a folder a file is still uploading into`, field);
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
        out.push({
          image: this.info(f.id)!,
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
  call(method: string, p: Record<string, unknown>, { person, ok }: { person: string; ok: (said: string, extra?: object) => object }) {
    if (method === 'attachment.put') return ok('Received.', this.put(p, person));
    if (method === 'attachment.folder') return ok('Folder opened.', { attachment: this.openFolder(p, person) });
    if (method === 'attachment.discard') return ok('Draft uploads discarded.', this.discard(p.drafts, person));
    return method === 'attachment.files' ? this.list(p) : this.get(p);
  }

  private unsent() {
    return (
      [...this.files.values()].filter((f) => !f.sent).reduce((n, f) => n + f.bytes, 0) +
      [...this.uploads.values()].reduce((n, u) => n + u.bytes, 0)
    );
  }
}

/** A name without its folders, at most 128 characters. */
const fileName = (name: string): string => [...(name.split(/[\\/]/).pop() ?? '').trim()].slice(0, 128).join('');

/** Whether a file of the folder is at rel, above it or below it. */
const taken = (files: Map<string, unknown>, rel: string): boolean =>
  [...files.keys()].some((x) => x === rel || x.startsWith(`${rel}/`) || rel.startsWith(`${x}/`));

/** Where in a folder a first chunk's file goes: folder and rel_path, together and only at offset 0. */
function intoOf(p: Record<string, unknown>): { folder: string; rel: string } | undefined {
  for (const k of ['folder', 'rel_path']) {
    if (p[k] === undefined || p[k] === null) continue;
    if (typeof p[k] !== 'string' || !p[k]) throw invalidParams(`${k} is text`, k);
    if (p.upload) throw invalidParams('folder and rel_path go only on the chunk at offset 0', k);
  }
  if (p.rel_path && !p.folder) throw invalidParams('folder is an id from attachment.folder', 'folder');
  return p.folder ? { folder: p.folder as string, rel: (p.rel_path as string | undefined) ?? '' } : undefined;
}

function commentFileOf({ id, name, bytes, mime: type }: Attachment): CommentFile {
  const mime = type as CommentFile['mime'];
  if (mime.startsWith('video/')) return { id, kind: 'video', name, mime, bytes, poster: null };
  return { id, kind: kindOf(mime), name, mime, bytes };
}

const kindOf = (mime: CommentFile['mime']): Exclude<CommentFile['kind'], 'video'> =>
  mime === 'text/markdown' ? 'markdown' : mime.startsWith('audio/') ? 'audio' : 'image';

/** A write's params with image data swapped for its digest: what the replay store keeps to tell a retry from a different call. */
export const keptParams = (p: Record<string, unknown>): Record<string, unknown> =>
  typeof p.data === 'string' ? { ...p, data: createHash('sha1').update(p.data).digest('hex') } : p;
