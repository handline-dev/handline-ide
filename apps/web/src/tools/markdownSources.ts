// What one opened editor is on: its own path and the sources that read it, so an editor on its way out still writes the file it was
// opened on. Only naming a new file changes the path.
import { classify, type useDocCalls } from '@handline/app-data';
import type { FileSource, SharedSource } from '#src/editor/source.ts';

const UNNAMED = 'Name it first ↑';

export type Opened = {
  id: number;
  path: () => string;
  name: (p: string) => void;
  /** Another editor took its place: its last writes are no longer told. */
  leave: () => void;
  file: FileSource;
  shared: SharedSource;
};

let count = 0;

/** `onWritten` hears each write that worked while this editor is the one on screen. */
export function openedOn(calls: ReturnType<typeof useDocCalls>, start: string, onWritten: (path: string) => void): Opened {
  const id = ++count;
  let path = start;
  let left = false;
  return {
    id,
    path: () => path,
    name: (p) => {
      path = p;
    },
    leave: () => {
      left = true;
    },
    file: {
      kind: 'file',
      read: async () => {
        if (!path) return { text: '', etag: '' };
        const r = await calls.read(path);
        return { text: r.text, etag: r.etag, readOnly: r.truncated };
      },
      write: async (text, etag) => {
        if (!path) throw new Error(UNNAMED);
        const r = await calls.write(path, text, etag);
        if (!left) onWritten(path);
        return { etag: r.etag };
      },
      isStale: (e) => {
        const f = classify(e);
        return f.kind === 'refused' && f.gate === 'stale';
      },
    },
    shared: {
      kind: 'shared',
      open: () => calls.open(path),
      push: (doc, version, updates) => calls.push(path, { doc, version, updates }),
      pull: (doc, version) => calls.pull(path, doc, version),
      hold: () => calls.hold(path),
      listen: (f) =>
        calls.listen(
          () => path,
          (n) =>
            f(
              n.kind === 'doc_changed'
                ? { kind: 'changed', doc: n.doc, version: n.version, updates: n.updates }
                : { kind: 'closed', doc: n.doc, reason: n.reason },
            ),
        ),
      refusal: (e) => {
        const f = classify(e);
        // Not open on this connection (a new one after a reconnect): opened again.
        if (f.kind === 'not_found') return 'reopen';
        return f.kind === 'refused' && (f.gate === 'behind' || f.gate === 'reopen') ? f.gate : null;
      },
    },
  };
}
