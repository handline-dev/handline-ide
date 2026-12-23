// The shell's notes (a Leave or a join as a toast, a removal as an alert): taken once at load, and again when the shell says it has more.
import { useEffect } from 'react';
import { shell } from '#src/shell.ts';
import { removedLine, removedTitle, type ShellNote } from '#src/connection/removed.ts';
import { alert } from '#src/ui/modal.tsx';
import { toast } from '#src/ui/toast.tsx';

const say = (n: ShellNote) =>
  typeof n === 'string' ? void toast(n) : void alert({ title: removedTitle(n.removed), message: removedLine(n) });

export function ShellNotes() {
  useEffect(() => {
    const s = shell();
    if (!s?.takeNotes) return;
    const take = () => void s.takeNotes?.().then((r) => r.ok && r.notes.forEach(say));
    take();
    return s.onNotes?.(take);
  }, []);
  return null;
}
