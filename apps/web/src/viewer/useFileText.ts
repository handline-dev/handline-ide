// A file of an agent's worktree, or by its absolute path, read with file.read and read again while the tab shows, so what an agent writes appears.
import { useState } from 'react';
import { classify, useRead } from '@handline/app-data';
import { badPath } from '#src/viewer/fileTarget.ts';

export type FileText =
  | { kind: 'loading' }
  | { kind: 'shown'; text: string; size: number; truncated: boolean }
  /** `gone`: it was here and went. */
  | { kind: 'missing'; gone?: boolean }
  /** Not a text file: the daemon turns its path down. */
  | { kind: 'other' }
  /** A path the daemon opens no file at, in its words. */
  | { kind: 'refused'; reason: string }
  | { kind: 'failed'; message: string };

/** How often the file is read again while the page is in front; a file over the read's 1 MiB is not, each read would carry the MiB. */
const REREAD_MS = 3000;

/** What a failed read says, in words for the screen. */
function failure(e: unknown): FileText {
  if (badPath(e)) return { kind: 'other' };
  const f = classify(e);
  switch (f.kind) {
    case 'not_found':
      return { kind: 'missing' };
    case 'transport':
      return { kind: 'failed', message: 'Not connected' };
    case 'not_served':
      return { kind: 'failed', message: 'Files need a newer Handline' };
    case 'busy':
      return { kind: 'failed', message: 'Busy · trying again' };
    case 'refused':
      return { kind: 'refused', reason: f.reason };
    default:
      return { kind: 'failed', message: f.message };
  }
}

export function useFileText(agent: string | null, path: string): FileText {
  // A read that starts again clears its error: the last one stands until it answers. A file that is not text is not read again.
  const [failed, setFailed] = useState<unknown>(null);
  const read = useRead(
    'file.read',
    { path, ...(agent && { agent }) },
    { enabled: !badPath(failed), refetchMs: (r) => (r?.truncated ? false : REREAD_MS) },
  );
  if (read.error && read.error !== failed) setFailed(read.error);
  const error = read.error ?? (read.data ? null : failed);
  // A file on screen stays there through a passing failure; only its removal or a refusal takes it away.
  if (error) {
    const said = failure(error);
    if (said.kind === 'missing') return { ...said, gone: !!read.data };
    if (said.kind === 'refused' || !read.data) return said;
  }
  if (read.data) return { kind: 'shown', text: read.data.text, size: read.data.size, truncated: read.data.truncated };
  return { kind: 'loading' };
}
