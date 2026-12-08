// The fake daemon's shared documents (doc.open, doc.push, doc.pull, doc.close): it holds an agent's .md file's text, orders each
// connection's updates and writes the file through file.write after each push, telling every connection that has it open. Unlike
// the daemon it writes at once and takes in no change made to the file outside the doc.
import type { Conn } from '#src/conn.ts';
import { Failure, invalidParams, refused } from '#src/errors.ts';

type Update = { client: string; changes: unknown[]; by?: string };
type Doc = { id: string; text: string; crlf: boolean; version: number; updates: Update[]; open: Set<Conn> };
type Files = { call(method: string, p: Record<string, unknown>): unknown };
type Notify = (c: Conn, method: string, params: unknown) => void;

const CAP = 1 << 20;
/** The updates kept for doc.pull: an older version is told to open the doc again. */
const KEPT = 1000;

const notOpen = (path: string) => new Failure('not_found', `${path} is not open on this connection`, { what: 'doc' });

/** `changes` (CodeMirror's ChangeSet.toJSON()) applied to `text`; bad_request (field updates) when it does not fit it. */
export function applyChanges(text: string, changes: unknown): string {
  const bad = (why: string) => invalidParams(`an update does not fit the document: ${why}`, 'updates');
  if (!Array.isArray(changes)) throw bad('changes is a list');
  const cut = (at: number) => at > 0 && at < text.length && /[\uD800-\uDBFF]/.test(text[at - 1]);
  let at = 0;
  let out = '';
  for (const part of changes) {
    const [n, ...lines] = Array.isArray(part) ? part : [part];
    if (!Number.isInteger(n) || n < 0 || (Array.isArray(part) && !lines.every((l) => typeof l === 'string')))
      throw bad('each part is a length or [length, ...lines]');
    if (lines.some((l) => /[\r\0]/.test(l))) throw bad('a line holds \\r or NUL');
    if (at + n > text.length) throw bad('the lengths add up to more than the document');
    out += Array.isArray(part) ? lines.join('\n') : text.slice(at, at + n);
    at += n;
    if (cut(at)) throw bad('it cuts a character in two');
  }
  if (at !== text.length) throw bad('the lengths do not add up to the document');
  return out;
}

export class FakeDocs {
  private docs = new Map<string, Doc>();
  private loaded = 0;
  private files: () => Files;
  private notify: Notify;
  private live: (c: Conn) => boolean;

  constructor({ files, notify, live }: { files: () => Files; notify: Notify; live: (c: Conn) => boolean }) {
    this.files = files;
    this.notify = notify;
    this.live = live;
  }

  owns = (method: string) => /^doc\.(open|push|pull|close)$/.test(method);

  call(method: string, p: Record<string, unknown>, c: Conn): unknown {
    const { agent, path } = p;
    if (typeof agent !== 'string' || !agent) throw invalidParams('agent is an agent name', 'agent');
    if (typeof path !== 'string' || !/\.md$/i.test(path)) throw invalidParams('path is a .md file', 'path');
    const key = `${agent}:${path}`;
    if (method === 'doc.open') return this.open(key, p, c);
    const doc = this.docs.get(key);
    if (method === 'doc.close') {
      doc?.open.delete(c);
      if (doc && ![...doc.open].some(this.live)) this.docs.delete(key);
      return {};
    }
    if (!doc?.open.has(c)) throw notOpen(path);
    if (typeof p.doc !== 'string' || !p.doc) throw invalidParams('doc is the id doc.open gave', 'doc');
    if (p.doc !== doc.id) throw refused({ gate: 'reopen', reason: `${path} was loaded again: open it again` });
    if (!Number.isInteger(p.version) || (p.version as number) < 0) throw invalidParams('version is a count from 0', 'version');
    const version = p.version as number;
    return method === 'doc.pull' ? this.pull(doc, version) : this.push({ doc, p, c, version });
  }

  private open(key: string, p: Record<string, unknown>, c: Conn): unknown {
    const read = this.files().call('file.read', { agent: p.agent, path: p.path }) as { text: string; truncated: boolean };
    if (read.truncated) throw refused({ gate: 'too_big', reason: `${String(p.path)} is over 1 MiB` });
    let doc = this.docs.get(key);
    for (const o of doc?.open ?? []) if (!this.live(o)) doc?.open.delete(o); // a closed connection closed its docs
    if (doc && !doc.open.size) doc = undefined; // loaded again once the last one closed it
    if (!doc) {
      if (/\0/.test(read.text) || /\r(?!\n)/.test(read.text)) throw invalidParams('the file is not text a doc can hold', 'path');
      const text = read.text.replace(/\r\n/g, '\n');
      doc = { id: `doc-${++this.loaded}`, text, crlf: text !== read.text, version: 0, updates: [], open: new Set() };
      this.docs.set(key, doc);
    }
    doc.open.add(c);
    return { doc: doc.id, version: doc.version, text: doc.text };
  }

  private pull(doc: Doc, version: number): unknown {
    if (version > doc.version) throw invalidParams(`version is above the doc's ${doc.version}`, 'version');
    const behind = doc.version - version;
    if (behind > doc.updates.length)
      throw refused({ gate: 'reopen', reason: 'that version is older than the updates kept: open it again' });
    return { version: doc.version, updates: doc.updates.slice(doc.updates.length - behind) };
  }

  private push({ doc, p, c, version }: { doc: Doc; p: Record<string, unknown>; c: Conn; version: number }): unknown {
    if (version !== doc.version)
      throw refused({
        gate: 'behind',
        reason: `the doc is at version ${doc.version}: pull, then push again`,
        data: { version: doc.version },
      });
    const updates = p.updates;
    if (!Array.isArray(updates) || !updates.length || updates.length > 100) throw invalidParams('updates is 1 to 100 updates', 'updates');
    let text = doc.text;
    const taken: Update[] = [];
    for (const u of updates as { client?: unknown; changes?: unknown }[]) {
      if (typeof u?.client !== 'string' || !u.client || u.client.length > 100)
        throw invalidParams('each update names its client, in 1 to 100 characters', 'updates');
      text = applyChanges(text, u.changes);
      taken.push({ client: u.client, changes: u.changes as unknown[], by: c.caller.key });
    }
    const written = doc.crlf ? text.replace(/\n/g, '\r\n') : text;
    if (written.length > CAP) throw refused({ gate: 'too_big', reason: 'the document would be over 1 MiB' });
    const { etag } = this.files().call('file.read', { agent: p.agent, path: p.path }) as { etag: string };
    this.files().call('file.write', { agent: p.agent, path: p.path, text: written, etag });
    doc.text = text;
    doc.version += taken.length;
    doc.updates = [...doc.updates, ...taken].slice(-KEPT);
    const notice = { agent: p.agent, path: p.path, doc: doc.id, version: doc.version, updates: taken };
    for (const o of doc.open) if (this.live(o)) this.notify(o, 'doc_changed', notice);
    return { version: doc.version };
  }
}
