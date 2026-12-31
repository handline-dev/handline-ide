// What an editor is on: the file itself (read and written by etag) or the daemon's shared doc for it. Each names one file.
import type { EditorView } from '@codemirror/view';
import type { ChangeSet as WireChangeSet } from '@handline/client';

/** Where the text lives: read it with its etag, write it against one. A stale etag rejects the write (`stale` true). */
export type FileSource = {
  kind: 'file';
  read: () => Promise<{ text: string; etag: string; readOnly?: boolean }>;
  write: (text: string, etag: string) => Promise<{ etag: string }>;
  isStale: (e: unknown) => boolean;
};
/** The daemon's shared document for the file: open it, push updates made on its version, pull what came after one, hear what others
 * pushed or wrote to the file. `refusal` names a push or pull turned back: behind (pull, then push again) or reopen (open again). */
export type SharedSource = {
  kind: 'shared';
  open: () => Promise<{ doc: string; version: number; text: string }>;
  push: (doc: string, version: number, updates: SharedUpdate[]) => Promise<number>;
  pull: (doc: string, version: number) => Promise<{ version: number; updates: SharedUpdate[] }>;
  /** Taken for as long as an editor is on the doc; what it returns lets go, and the last one closes the doc. */
  hold: () => () => void;
  listen: (
    f: (
      n: { kind: 'changed'; doc: string; version: number; updates: SharedUpdate[] } | { kind: 'closed'; doc: string; reason: string },
    ) => void,
  ) => () => void;
  refusal: (e: unknown) => 'behind' | 'reopen' | null;
};
export type SharedUpdate = { client: string; changes: WireChangeSet; by?: string };
export type DocSource = FileSource | SharedSource;
export type SyncStatus =
  | 'loading'
  | 'saved'
  | 'editing'
  | 'saving'
  | {
      failed: string;
      /** The file could not be opened, so there is no editor: why. */
      unread?: unknown;
      /** Nothing sends the text again until the next edit or ⌘S. */
      unsent?: true;
    };

/** A new editor on `doc`: `onEdit` on each change, `onSave` on Cmd-S. */
export type Make = { doc: string; version: number; me: string; onEdit: () => void; onSave: () => void; readOnly?: boolean };

/** What a sync needs of the editor it keeps. */
export type Screen = { make: (m: Make) => void; current: () => EditorView | null; status: (s: SyncStatus) => void };

export const FAR = 'far';
/** How long typing rests before the edit is written. */
export const SETTLE_MS = 700;
/** The sends an editor that is closing makes for what is left, before it gives up. */
export const CLOSING_SENDS = 3;

export const reasonOf = (e: unknown) => (e instanceof Error ? e.message : String(e));
