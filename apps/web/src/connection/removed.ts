// What the app says when a cluster removed this Mac, on the page in its place and in the alert over another board.
import { day, type ShellApi } from '@handline/app-core/shared';

/** What the shell tells the page once (app-core's shell.ts). */
export type ShellNote = Extract<Awaited<ReturnType<NonNullable<ShellApi['takeNotes']>>>, { ok: true }>['notes'][number];

/** The day of a Unix-seconds time, as "Dec 22"; none for none. */
export const dayOf = (at?: number) => (at ? day(new Date(at * 1000).toISOString()) : undefined);

export const removedTitle = (cluster: string) =>
  cluster ? `This Mac was removed from ${cluster}` : 'This Mac was removed from its cluster'; // copy-ok: a removal is explained in full sentences

/** "Mina removed it on Dec 22."; '' when the cluster did not say who. */
export const removedBy = (who?: string, when?: string) => {
  if (!who) return '';
  const on = when ? ` on ${when}` : '';
  return `${who} removed it${on}. `; // copy-ok: a removal is explained in full sentences
};

/** The alert's line: what goes on as before, and the work left here. */
export function removedLine(n: Exclude<ShellNote, string>): string {
  const on = n.own ? 'This Mac is back on its own board.' : 'Your other clusters still work as before.'; // copy-ok: a removal is explained in full sentences
  const kept = n.kept ? ` ${n.kept} ${n.kept === 1 ? 'worktree' : 'worktrees'} with unpushed work stayed on this Mac.` : ''; // copy-ok: as above
  return `${removedBy(n.by, dayOf(n.at))}${on}${kept}`;
}
