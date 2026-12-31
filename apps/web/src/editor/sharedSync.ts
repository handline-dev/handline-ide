// The editor on the daemon's shared doc: opens it, pushes local updates a moment after typing rests, takes in what others pushed or
// wrote, and opens again when the doc was let go, keeping what is unsent.
import { sendableUpdates } from '@codemirror/collab';
import { held } from '#src/editor/held.ts';
import { sharedCopy } from '#src/editor/sharedCopy.ts';
import { CLOSING_SENDS, reasonOf, SETTLE_MS, type Screen, type SharedSource, type SyncStatus } from '#src/editor/source.ts';
import { uuid } from '#src/ui/uuid.ts';

/** Returns what stops it, called before the view goes. */
export function sharedSync(source: SharedSource, { make, current, status }: Screen): () => void {
  const doc = held(current);
  const release = source.hold();
  const copy = sharedCopy(source, doc);
  let gone = false;
  let busy = false;
  let flight = Promise.resolve();
  let settle: ReturnType<typeof setTimeout> | undefined;
  const say = (s: SyncStatus) => !gone && status(s);
  const unsent = () => {
    const s = doc.state();
    return s ? sendableUpdates(s) : [];
  };
  const { rejoin, catchUp, push, joining } = reopening({
    source,
    copy,
    say,
    open: () => !!doc.state(),
    left: () => unsent().length > 0,
    schedule: () => schedule(),
  });
  const attempt = async () => {
    busy = true;
    say('saving');
    const at = copy.version();
    try {
      await push();
    } catch (e) {
      const why = source.refusal(e);
      // Behind: go again only on a newer version, or the same push would be refused again; the next edit or ⌘S tries.
      const failed = () => say({ failed: reasonOf(e), unsent: true });
      if (why === 'behind') {
        copy.refused();
        try {
          await catchUp();
        } catch {
          busy = false;
          return void failed();
        }
        busy = false;
        if (gone) return;
        return copy.version() > at ? send() : void failed();
      }
      if (why === 'reopen') await rejoin();
      else say({ failed: reasonOf(e) });
      busy = false;
      return;
    }
    busy = false;
    if (unsent().length) schedule();
    else say('saved');
  };
  const send = () => {
    if (busy || joining() || gone || !doc.state()) return;
    if (!unsent().length) return void say('saved');
    flight = attempt();
  };
  const schedule = () => {
    if (gone) return;
    clearTimeout(settle);
    settle = setTimeout(send, SETTLE_MS);
  };
  const start = async () => {
    try {
      const r = await source.open();
      if (gone) return;
      copy.loaded(r);
      make({
        doc: r.text,
        version: r.version,
        me: uuid(),
        onEdit: () => {
          say('editing');
          schedule();
        },
        onSave: send,
      });
      say('saved');
    } catch (e) {
      say({ failed: reasonOf(e), unread: e });
    }
  };
  /** As the editor closes: after the push that is out, what is left goes, over anything newer. */
  const finish = async () => {
    await flight;
    await joining();
    await sendLast({
      left: () => unsent().length,
      send: push,
      refusal: source.refusal,
      behind: () => {
        copy.refused();
        return catchUp();
      },
      reopen: rejoin,
    });
  };

  const unlisten = source.listen((n) => {
    if (gone || n.doc !== copy.id()) return;
    if (n.kind === 'closed') return void rejoin();
    const s = doc.state();
    if (!s) return;
    const have = copy.version();
    // Already had (a pull or a behind came first): dropped. One that skips ahead asks for what is between.
    if (n.version <= have) return;
    const from = n.version - n.updates.length;
    if (from > have) return void catchUp().catch(() => {}); // the next change asks again
    copy.take(n.updates.slice(have - from));
  });
  say('loading');
  void start();
  return () => {
    gone = true;
    unlisten();
    clearTimeout(settle);
    doc.detach();
    void finish()
      .catch(() => {}) // the editor is gone: nowhere to say it
      .finally(release);
  };
}

type Reopening = {
  source: SharedSource;
  copy: ReturnType<typeof sharedCopy>;
  say: (s: SyncStatus) => void;
  /** There is an editor on the doc, on screen or closing. */
  open: () => boolean;
  left: () => boolean;
  schedule: () => void;
};

/** Opening the doc again, once at a time, and the calls that find it has to be. */
function reopening({ source, copy, say, open, left, schedule }: Reopening) {
  let joining: Promise<void> | null = null;
  const pulled = () =>
    copy.pull().then(
      () => true,
      (e) => {
        if (source.refusal(e) === 'reopen') return false;
        throw e;
      },
    );
  const join = async () => {
    say('loading');
    try {
      const r = await source.open();
      if (!open()) return;
      // The same copy still loaded has the updates since: a pull tells this editor's own apart. Unless it no longer keeps them all.
      const same = r.doc === copy.id() && r.version >= copy.version();
      if (!same || !(await pulled())) copy.adopt(r);
      if (left()) schedule();
      else say('saved');
    } catch (e) {
      say(left() ? { failed: reasonOf(e), unsent: true } : { failed: reasonOf(e), unread: e });
    }
  };
  const rejoin = () => (joining ??= join().finally(() => (joining = null)));
  const catchUp = () =>
    copy.pull().catch((e) => {
      if (source.refusal(e) === 'reopen') return rejoin();
      throw e;
    });
  return {
    rejoin,
    catchUp,
    joining: () => joining,
    /** Pushes, then pulls what settles it. */
    push: async () => {
      await copy.push();
      await catchUp();
    },
  };
}

type Last = {
  left: () => number;
  send: () => Promise<void>;
  refusal: SharedSource['refusal'];
  behind: () => Promise<void>;
  reopen: () => Promise<void>;
};

/** The sends of a closing editor, until nothing is left: each turned back is caught up with first, and only those count. */
async function sendLast({ left, send, refusal, behind, reopen }: Last) {
  for (let stuck = 0; stuck < CLOSING_SENDS && left();) {
    const before = left();
    try {
      await send();
      if (left() >= before) stuck++;
    } catch (e) {
      const why = refusal(e);
      if (!why) return;
      stuck++;
      await (why === 'behind' ? behind() : reopen());
    }
  }
}
