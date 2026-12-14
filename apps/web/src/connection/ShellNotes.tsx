// The shell's notes (a Leave, a join, a removal): taken once at load, and again when the shell says it has more.
import { useEffect } from 'react';
import { shell } from '#src/shell.ts';
import { toast } from '#src/ui/toast.tsx';

export function ShellNotes() {
  useEffect(() => {
    const s = shell();
    if (!s?.takeNotes) return;
    const take = () => void s.takeNotes?.().then((r) => r.ok && r.notes.forEach((n) => toast(n)));
    take();
    return s.onNotes?.(take);
  }, []);
  return null;
}
