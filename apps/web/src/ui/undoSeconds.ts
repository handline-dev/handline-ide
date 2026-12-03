// Keeps the undo time (ui/held) at the cluster's setting undo_s, read from settings.list.
import { useRead } from '@handline/app-data';
import { useEffect } from 'react';
import { undoSeconds } from '#src/ui/held.ts';

export function useUndoSeconds() {
  const list = useRead('settings.list', {}).data?.settings;
  const v = list?.find((s) => s.key === 'undo_s')?.value;
  useEffect(() => {
    if (typeof v !== 'number' || !Number.isFinite(v)) return;
    const n = Math.max(0, v);
    undoSeconds.set(Math.min(30, n));
  }, [v]);
}
