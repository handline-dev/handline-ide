// The editor on the file itself: written with its etag a moment after typing rests, read again while the tab shows, others' edits laid
// over unsent ones.
import { sendableUpdates } from '@codemirror/collab';
import { fileCopy } from '#src/editor/fileCopy.ts';
import { held } from '#src/editor/held.ts';
import { CLOSING_SENDS, reasonOf, SETTLE_MS, type FileSource, type Screen, type SyncStatus } from '#src/editor/source.ts';
import { uuid } from '#src/ui/uuid.ts';

/** How often the file is read again while the tab shows. */
const POLL_MS = 2000;
/** The longest gap between tries of a save that keeps failing. */
const RETRY_MAX_MS = 30_000;

/** Returns what stops it, called before the view goes. */
export function fileSync(source: FileSource, { make, current, status }: Screen): () => void {
  // Each editor its own id: two panes on one file are two writers.
  const ME = uuid();
  const doc = held(current);
  const copy = fileCopy(source, doc, ME);
  let gone = false;
  let busy = false;
  // Saves begun so far: only the last one clears `busy`, and a read one began during is stale.
  let writes = 0;
  let flight = Promise.resolve();
  let retry = SETTLE_MS;
  let settle: ReturnType<typeof setTimeout> | undefined;
  const say = (s: SyncStatus) => !gone && status(s);
  const unsent = () => {
    const s = doc.state();
    return !!s && sendableUpdates(s).length > 0;
  };

  const attempt = async () => {
    busy = true;
    const mine = ++writes;
    say('saving');
    const sent = copy.etag();
    try {
      await copy.write();
      retry = SETTLE_MS;
      say(unsent() ? 'editing' : 'saved');
    } catch (e) {
      if (source.isStale(e)) {
        // Changed elsewhere since: take it in, then go again with ours laid over it.
        busy = false;
        await pull();
        if (copy.etag() !== sent) return void send();
        // A newer save started while we read: how it ends is the status.
        if (writes !== mine) return;
        // Nothing newer came: the same write would be refused again, so the next edit or ⌘S tries.
        return void say({ failed: reasonOf(e), unsent: true });
      }
      say({ failed: reasonOf(e) });
      // Tried again by itself, so a dropped connection loses nothing, at a gap that doubles.
      if (!gone) schedule(retry);
      retry = Math.min(retry * 2, RETRY_MAX_MS);
      return;
    } finally {
      if (writes === mine) busy = false;
    }
    if (unsent()) schedule();
  };
  const send = () => {
    if (!busy && !gone && unsent()) flight = attempt();
  };
  const schedule = (gap = SETTLE_MS) => {
    if (gone) return;
    clearTimeout(settle);
    settle = setTimeout(send, gap);
  };
  const pull = async () => {
    if (busy || gone) return;
    const [known, begun] = [copy.etag(), writes];
    try {
      const r = await source.read();
      // Dropped when the text moved on while the read was out: it may be older than what is here.
      if (gone || copy.etag() !== known || writes !== begun || r.etag === known) return;
      if (!copy.incoming(r)) return;
      // A save whose reply was lost had landed: what failed is over.
      retry = SETTLE_MS;
      say(unsent() ? 'editing' : 'saved');
      if (unsent()) schedule();
    } catch {
      /* a missed read is retried on the next round */
    }
  };
  /** As the editor closes: after the write that is out, what is left goes, over anything newer. */
  const finish = async () => {
    await flight;
    for (let sends = 0; sends < CLOSING_SENDS && unsent(); sends++) {
      try {
        await copy.write();
      } catch (e) {
        if (!source.isStale(e)) return;
        const r = await source.read();
        if (r.etag === copy.etag()) return;
        copy.incoming(r);
      }
    }
  };

  say('loading');
  void source.read().then(
    (r) => {
      if (gone) return;
      copy.loaded(r);
      make({
        doc: r.text,
        version: 0,
        me: ME,
        onEdit: () => {
          say('editing');
          retry = SETTLE_MS;
          schedule();
        },
        onSave: () => {
          retry = SETTLE_MS;
          send();
        },
        readOnly: !!r.readOnly,
      });
      say('saved');
    },
    (e) => say({ failed: reasonOf(e), unread: e }),
  );
  const poll = setInterval(() => {
    if (document.visibilityState === 'visible') void pull();
  }, POLL_MS);
  return () => {
    gone = true;
    clearInterval(poll);
    clearTimeout(settle);
    doc.detach();
    void finish().catch(() => {}); // the editor is gone: nowhere to say it
  };
}
