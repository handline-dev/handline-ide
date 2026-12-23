// What the window is told once: kept in the shell, so a note made just before the page loads again (a Leave, a join, a
// removal that moves this Mac to another board) reaches the page that loads, not the one that goes.
import type { ShellApi } from '@handline/app-core/shared';
import type { Removed } from '#src/joined.ts';

/** What the page is told once (app-core's shell.ts). */
export type ShellNote = Extract<Awaited<ReturnType<NonNullable<ShellApi['takeNotes']>>>, { ok: true }>['notes'][number];

export class ShellNotes {
  private kept: ShellNote[] = [];
  private say: () => void;
  /** `say` asks the page to take the notes now. */
  constructor(say: () => void) {
    this.say = say;
  }

  /** Kept until the page takes it: the page that loads next, or this one once `tell` asks it to. A page about to go is not told. */
  keep(note: ShellNote): void {
    this.kept.push(note);
  }

  /** Asks the page shown now to take the notes. */
  tell(): void {
    this.say();
  }

  /** The notes not shown yet, each once; a window that is not the one told gets none and leaves them kept. */
  take(forThisWindow = true): ShellNote[] {
    return forThisWindow ? this.kept.splice(0) : [];
  }
}

/** The one window that takes the notes, so an alert shows once and where the person looks: the main window, else the focused one, else any. */
export function noteWindowOf<W extends { isDestroyed(): boolean; isFocused(): boolean }>(main: W | null, others: W[]): W | null {
  if (main && !main.isDestroyed()) return main;
  const open = others.filter((w) => !w.isDestroyed());
  return open.find((w) => w.isFocused()) ?? open[0] ?? null;
}

/** The note of a removal; `name` is what this Mac called the cluster, for one that never said its own. */
export const removedNote = (r: Removed, name: string, { own = false } = {}): ShellNote => ({
  removed: r.cluster || name,
  ...(r.by ? { by: r.by, at: r.at } : {}),
  kept: r.kept.length,
  own,
});
