// What the window is told once, as a toast: kept in the shell, so a note made just before the page loads again (a Leave, a join, a
// removal that moves this Mac to another board) reaches the page that loads, not the one that goes.
import type { Removed } from '#src/joined.ts';

export class ShellNotes {
  private kept: string[] = [];
  private say: () => void;
  /** `say` asks the page to take the notes now. */
  constructor(say: () => void) {
    this.say = say;
  }

  /** Kept until the page takes it: the page that loads next, or this one once `tell` asks it to. A page about to go is not told. */
  keep(text: string): void {
    this.kept.push(text);
  }

  /** Asks the page shown now to take the notes. */
  tell(): void {
    this.say();
  }

  /** The notes not shown yet, each once. */
  take(): string[] {
    return this.kept.splice(0);
  }
}

/** "Removed from <cluster>", with the worktrees left on disk whose work was not pushed. */
export function removedNote(r: Removed, name: string): string {
  const n = r.kept.length;
  const at = `Removed from ${r.cluster || name}`;
  return n ? `${at} · ${n} unpushed ${n === 1 ? 'worktree' : 'worktrees'} kept` : at;
}
