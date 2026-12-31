// The editor's side of a shared doc: which loaded copy it is on, the text both agree on, and the pushes not heard back from.
import { getClientID, getSyncedVersion, receiveUpdates, sendableUpdates, type Update } from '@codemirror/collab';
import { ChangeSet, Text } from '@codemirror/state';
import { diffChanges } from '#src/editor/diff.ts';
import type { Held } from '#src/editor/held.ts';
import { FAR, type SharedSource, type SharedUpdate } from '#src/editor/source.ts';

/** The most updates one doc.push takes (contract). */
const PUSH_MAX = 100;
const textOf = (s: string) => Text.of(s.split('\n'));
type Loaded = { doc: string; version: number; text: string };

export function sharedCopy(source: SharedSource, doc: Held) {
  let id = '';
  // The doc's text at the version the editor has, and what the daemon's version is over the editor's own count.
  let agreed = textOf('');
  let offset = 0;
  // Pushes not heard back from, with the text each would have left: one the daemon took is not laid over itself on opening again.
  let flown: { count: number; text: string }[] = [];
  const version = () => getSyncedVersion(doc.state()!) + offset;

  // Updates after the editor's version, in order: its own confirm what it sent, the rest are laid over its unsent edits.
  const take = (us: SharedUpdate[]) => {
    const s = doc.state();
    if (!s || !us.length) return;
    const updates: Update[] = us.map((u) => ({ clientID: u.client, changes: ChangeSet.fromJSON(u.changes) }));
    for (const u of updates) agreed = u.changes.apply(agreed);
    flown = [];
    const me = getClientID(s);
    doc.apply(receiveUpdates(s, updates), { far: us.some((u) => u.client !== me) });
  };
  return {
    id: () => id,
    version,
    take,
    /** The first copy: the editor is then made on it, at its version. */
    loaded(r: Loaded) {
      id = r.doc;
      agreed = textOf(r.text);
    },
    /** Nothing sent is still on its way. */
    refused() {
      flown = [];
    },
    async pull() {
      if (!doc.state()) return;
      const asked = id;
      const r = await source.pull(asked, version());
      // A notice may have brought some of these while the pull was out.
      if (id === asked) take(r.updates.slice(version() - (r.version - r.updates.length)));
    },
    /** A copy the daemon loaded anew, under what is unsent here. */
    adopt(r: Loaded) {
      const taken = takenPush(agreed.toString(), flown, r.text);
      if (taken) {
        const s = doc.state()!;
        const mine = sendableUpdates(s)
          .slice(0, taken.count)
          .map((u) => ({ ...u, clientID: getClientID(s) }));
        doc.apply(receiveUpdates(s, mine), { far: false });
      }
      const base = taken?.text ?? agreed.toString();
      if (r.text !== base) doc.apply(receiveUpdates(doc.state()!, [{ changes: diffChanges(base, r.text), clientID: FAR }]), { far: true });
      flown = [];
      agreed = textOf(r.text);
      id = r.doc;
      offset = r.version - getSyncedVersion(doc.state()!);
    },
    /** Pushes the unsent edits once, as many as the daemon takes in one; what was taken comes back in order (a pull, or the notice). */
    async push() {
      const s = doc.state()!;
      const out = sendableUpdates(s).slice(0, PUSH_MAX);
      const client = getClientID(s);
      flown.push({ count: out.length, text: out.reduce((text, u) => u.changes.apply(text), agreed).toString() });
      await source.push(
        id,
        version(),
        out.map((u) => ({ client, changes: u.changes.toJSON() })),
      );
    },
  };
}

/** How many characters differ between two texts. */
function distance(a: string, b: string) {
  let n = 0;
  diffChanges(a, b).iterChanges((...[from, to, , , inserted]) => {
    const [x, y] = [a.slice(from, to), inserted.toString()];
    const short = Math.min(x.length, y.length);
    let head = 0;
    while (head < short && x[head] === y[head]) head++;
    let tail = 0;
    while (tail < short - head && x[x.length - 1 - tail] === y[y.length - 1 - tail]) tail++;
    n += x.length + y.length - 2 * (head + tail);
  });
  return n;
}

/** The push the daemon took though its answer was lost, if any: `now` is nearer what it would have left than what was agreed. Others
 * may have written since, so the two need not be equal. */
function takenPush(agreed: string, flown: { count: number; text: string }[], now: string) {
  let best: { count: number; text: string } | undefined;
  let near = distance(agreed, now);
  for (const f of flown) {
    const d = distance(f.text, now);
    if (d < near) [best, near] = [f, d];
  }
  return best;
}
