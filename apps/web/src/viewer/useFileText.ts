// A file of an agent's worktree, read with file.read and read again while the tab shows, so what an agent writes appears.
import { classify, useRead } from '@handline/app-data';

export type FileText =
  | { kind: 'loading' }
  | { kind: 'shown'; text: string; size: number; truncated: boolean }
  | { kind: 'missing' }
  | { kind: 'failed'; message: string };

/** How often the file is read again while the page is in front; a file over the read's 1 MiB is not, each read would carry the MiB. */
const REREAD_MS = 3000;

/** What a failed read says, in words for the screen. */
function failure(e: unknown): FileText {
  const f = classify(e);
  switch (f.kind) {
    case 'not_found':
      return { kind: 'missing' };
    case 'transport':
      return { kind: 'failed', message: 'Not connected to the daemon' };
    case 'not_served':
      return { kind: 'failed', message: 'This daemon does not serve files' };
    case 'busy':
      return { kind: 'failed', message: 'Daemon busy · trying again' };
    case 'refused':
      return { kind: 'failed', message: f.reason };
    default:
      return { kind: 'failed', message: f.message };
  }
}

export function useFileText(agent: string, path: string): FileText {
  const read = useRead('file.read', { agent, path }, { refetchMs: (r) => (r?.truncated ? false : REREAD_MS) });
  // A file on screen stays there through a passing failure; only its removal takes it away.
  if (read.error) {
    const said = failure(read.error);
    if (said.kind === 'missing' || !read.data) return said;
  }
  if (read.data) return { kind: 'shown', text: read.data.text, size: read.data.size, truncated: read.data.truncated };
  return { kind: 'loading' };
}
