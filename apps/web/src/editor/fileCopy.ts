// The editor's side of a plain file: the text both agree on and its etag, what it takes in and what it writes.
import { getSyncedVersion, receiveUpdates, sendableUpdates, type Update } from '@codemirror/collab';
import { diffChanges } from '#src/editor/diff.ts';
import type { Held } from '#src/editor/held.ts';
import { FAR, type FileSource } from '#src/editor/source.ts';

export function fileCopy(source: FileSource, doc: Held, me: string) {
  // The text both sides agree on, and the etag it was read or written with.
  let synced = '';
  let etag = '';
  // Writes that failed without saying whether they reached the disk: a read of one's text is our own save.
  let unknown: { text: string; out: readonly Update[]; version: number }[] = [];
  /** The disk holds `text`, which carried the updates `out`, made on `version`. */
  const confirm = ({ text, out, version }: (typeof unknown)[number]) => {
    const now = doc.state()!;
    // Our own updates coming back confirm them (collab knows them by client id).
    if (getSyncedVersion(now) === version) {
      const mine = out.map((u) => ({ ...u, clientID: me }));
      doc.apply(receiveUpdates(now, mine), { far: false });
    }
    synced = text;
    unknown = [];
  };
  return {
    etag: () => etag,
    loaded(r: { text: string; etag: string }) {
      synced = r.text;
      etag = r.etag;
    },
    /** A newer file, laid under the unsent edits; true when it is one of our own writes, now confirmed. */
    incoming(r: { text: string; etag: string }) {
      const s = doc.state();
      const ours = s && [...unknown].reverse().find((w) => w.text === r.text);
      if (ours) confirm(ours);
      else if (s && r.text !== synced) {
        doc.apply(receiveUpdates(s, [{ changes: diffChanges(synced, r.text), clientID: FAR }]), { far: true });
        synced = r.text;
        unknown = [];
      }
      etag = r.etag;
      return !!ours;
    },
    /** Writes every unsent edit once. */
    async write() {
      const s = doc.state()!;
      const out = sendableUpdates(s);
      // The document now is the agreed text with every unsent edit on it, which is exactly what goes out.
      const sent = { text: s.doc.toString(), out, version: getSyncedVersion(s) };
      try {
        etag = (await source.write(sent.text, etag)).etag;
      } catch (e) {
        if (!source.isStale(e)) unknown.push(sent);
        throw e;
      }
      confirm(sent);
    },
  };
}
