// The editor's side of a plain file: the text both agree on and its etag, what it takes in and what it writes.
import { getSyncedVersion, receiveUpdates, sendableUpdates } from '@codemirror/collab';
import { diffChanges } from '#src/editor/diff.ts';
import type { Held } from '#src/editor/held.ts';
import { FAR, type FileSource } from '#src/editor/source.ts';

export function fileCopy(source: FileSource, doc: Held, me: string) {
  // The text both sides agree on, and the etag it was read or written with.
  let synced = '';
  let etag = '';
  return {
    etag: () => etag,
    loaded(r: { text: string; etag: string }) {
      synced = r.text;
      etag = r.etag;
    },
    /** A newer file, laid under the unsent edits. */
    incoming(r: { text: string; etag: string }) {
      const s = doc.state();
      if (s && r.text !== synced) {
        doc.apply(receiveUpdates(s, [{ changes: diffChanges(synced, r.text), clientID: FAR }]), { far: true });
        synced = r.text;
      }
      etag = r.etag;
    },
    /** Writes every unsent edit once. */
    async write() {
      const s = doc.state()!;
      const out = sendableUpdates(s);
      // The document now is the agreed text with every unsent edit on it, which is exactly what goes out.
      const text = s.doc.toString();
      const version = getSyncedVersion(s);
      const r = await source.write(text, etag);
      const now = doc.state()!;
      // Our own updates coming back confirm them (collab knows them by client id).
      if (getSyncedVersion(now) === version) {
        const mine = out.map((u) => ({ ...u, clientID: me }));
        doc.apply(receiveUpdates(now, mine), { far: false });
      }
      synced = text;
      etag = r.etag;
    },
  };
}
