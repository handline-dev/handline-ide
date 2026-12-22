// A task's comment box: every upload named in the text, and who the next comment hands the task to.
import type { TaskDetail } from '@handline/client';
import { knownAttachments, useSendBackOpen } from '@handline/app-data';
import { useState } from 'react';

/** Every upload is named in the text by its id: `files` takes only paths on the daemon's machine, which a browser upload has none of. */
export const namedUploads = (ids: string[]) => {
  const known = knownAttachments(ids);
  return ids.map((id) => ({ id, name: known.find((a) => a.id === id)?.name ?? '' }));
};

/** Someone the next comment hands the task to; none keeps the owner. */
export interface Hand {
  to: string | null;
  setTo: (to: string | null) => void;
  /** Clears this selection and returns its undo while no newer selection replaces it. */
  take: () => (() => void) | undefined;
}

/** Who the next comment hands the task to, and whether the box is for something else than a plain comment (a Send back, a handover). */
export function useBoxHand(t: TaskDetail | undefined): { hand: Hand; taken: boolean } {
  const backing = useSendBackOpen(t?.id ?? 0);
  const [selection, setSelection] = useState<{ to: string | null }>({ to: null });
  const { to } = selection;
  const take = () => {
    if (to === null) return;
    const cleared = { to: null };
    setSelection((current) => (current === selection ? cleared : current));
    return () => setSelection((current) => (current === cleared ? selection : current));
  };
  return { hand: { to, setTo: (next: string | null) => setSelection({ to: next }), take }, taken: !!to || backing };
}
