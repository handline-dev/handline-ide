// Taking back one change of an office (office.undo), from its history or an agent's bubble, or of its workspace's groups (groups.undo).
import { usePending, useOfficeUndo, useGroupUndo, wasSaid } from '@handline/app-data';
import { whyOf } from '#src/town/useArrange.ts';
import { toast } from '#src/ui/toast.tsx';

/** Undoing changes of `workspace`'s office; `busy`, the one being taken back. A refusal is said in a toast; one taken back is told to
 *  `onUndone`. */
export function useUndo(workspace: string, onUndone?: (change: number) => void) {
  const write = useOfficeUndo(workspace);
  const busy = usePending('office.undo').find((w) => w.workspace === workspace)?.change ?? null;
  const undo = async (change: number) => {
    if (busy !== null) return;
    try {
      await write.mutateAsync({ workspace, change });
      onUndone?.(change);
    } catch (e) {
      toast(whyOf(e), { tone: 'warning' });
    }
  };
  return { busy, undo };
}

/** Undoing changes of `workspace`'s groups; `busy`, the one being taken back. A refusal is said in a toast. */
export function useGroupsUndo(workspace: string) {
  const write = useGroupUndo(workspace);
  const busy = usePending('groups.undo').find((w) => w.workspace === workspace)?.change ?? null;
  const undo = async (change: number) => {
    if (busy !== null) return;
    await write.mutateAsync({ workspace, change }).catch((e: unknown) => void (wasSaid(e) || toast(whyOf(e), { tone: 'warning' })));
  };
  return { busy, undo };
}
