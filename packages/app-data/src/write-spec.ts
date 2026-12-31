import type { Ctx } from '#src/cache.ts';
import type { WriteKind } from '@handline/client';
import type { Key } from '#src/reads.ts';

/** What a write's edits need to know: `row` is the id of the row this write adds, its own, until the daemon numbers it. */
export type WriteCtx = Ctx & { row: number };

/** What a method's writes are found by in the mutation cache. */
export const writeKey = (daemon: string, method: string) => ['w', daemon, method] as const;

/** What a write does to the cache besides its kind and label, which the spec holds. */
export interface Patch {
  /** A mark the app makes on its own: its success leaves the error line alone, so it cannot wipe a refusal before it is read. */
  quiet?: boolean;
  /** The entries `patch` edits: snapshotted first, and read again after if no topic keeps them current. */
  touches?: (d: string, p: never) => Key[];
  /** The cache as the write leaves it, assuming the daemon accepts. */
  patch?: (c: WriteCtx, p: never) => void;
  /** The params as they go out, once the writes before it on the same target are answered: what those changed is in them. */
  send?: (c: Ctx, p: never) => object;
  /** What must be made before the call goes, while the entry already shows the write: resolves with the params to send, and a failure is
   *  the write's own. */
  ready?: (c: Ctx, p: never) => Promise<object>;
  /** After the daemon accepted: swap what the cache guessed for what the daemon said. */
  reconcile?: (c: WriteCtx, p: never, result: never) => void;
  /** Read again once the daemon accepted, before the write ends: its pending mark stays until these entries show what it did. */
  confirm?: (d: string, p: never) => Key[];
  /** The answer is kept as long as the app runs (`useAnswered`), where the screen that asked may be left and come back to,
   *  or where a later write reads it. */
  kept?: boolean;
  /** A refusal the screen itself handles, not a failure to try again: a question it asks the person (a worktree that holds work), or an
   *  ask that has ended already, or a failure the screen shows in its own place. It raises no error line. */
  asks?: (e: unknown, c: WriteCtx) => boolean;
  /** After a refusal: true if this write handled its own failure (and the snapshot is not put back). */
  fail?: (c: WriteCtx, p: never, e: unknown) => boolean;
  /** What the error line's Try again sends in place of the refused params; null when there is nothing left to send. */
  /** The error line has no Try again: this call is one step of a longer action, and the person does the action again. */
  noRetry?: boolean;
  again?: (c: WriteCtx, p: never) => object | null;
}

/** A write as the hooks use it: its kind and label (x-app-write) and patch. authored: the person's own data, edited at once and put
 *  back on refusal; decided: only the daemon decides, the view shows a pending mark; uncached: a stream write, the stream answers. */
export interface WriteSpec extends Patch {
  kind: WriteKind;
  label: string;
}
