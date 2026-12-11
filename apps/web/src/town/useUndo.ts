// Taking back one change of an office (office.undo), from its history or an agent's bubble.
import { useState } from 'react';
import { useOfficeUndo } from '@handline/app-data';
import { whyOf } from '#src/town/useArrange.ts';
import { toast } from '#src/ui/toast.tsx';

/** Undoing changes of `workspace`'s office; `busy`, the one being taken back. A refusal is said in a toast; one taken back is told to
 *  `onUndone`. */
export function useUndo(workspace: string, onUndone?: (change: number) => void) {
  const write = useOfficeUndo(workspace);
  const [busy, setBusy] = useState<number | null>(null);
  const undo = async (change: number) => {
    if (busy !== null) return;
    setBusy(change);
    try {
      await write.mutateAsync({ workspace, change });
      onUndone?.(change);
    } catch (e) {
      toast(whyOf(e), { tone: 'warning' });
    } finally {
      setBusy(null);
    }
  };
  return { busy, undo };
}
