// What waits in a Ready task's comment box goes with its Approve: the words and files as the approval's note, back in the box when the
// approval is undone or refused.
import { toRefs, withImages } from '@handline/app-core/shared';
import type { TaskReply } from '@handline/app-core/tasks';
import type { TaskDetail } from '@handline/client';
import { keptState, knownAttachments, useDirectory, useSendBackOpen } from '@handline/app-data';
import { useState } from 'react';
import { tellTooMany, type Attachments } from '#src/chat/attachments.tsx';
import { useBakeMarked } from '#src/chat/marked.tsx';
import { useAnswer } from '#src/tools/Verdict.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

/** Every upload is named in the text by its id: `files` takes only paths on the daemon's machine, which a browser upload has none of. */
export const namedUploads = (ids: string[]) => {
  const known = knownAttachments(ids);
  return ids.map((id) => ({ id, name: known.find((a) => a.id === id)?.name ?? '' }));
};

/** The comment box of a task, as its page holds it. */
export interface TaskBox {
  draft: string;
  setDraft: (next: string | ((d: string) => string)) => void;
  attach: Attachments;
  reply: TaskReply | null;
  setReply: (next: TaskReply | null | ((r: TaskReply | null) => TaskReply | null)) => void;
}

/** Someone the next comment hands the task to; none keeps the owner. */
export interface Hand {
  to: string | null;
  setTo: (to: string | null) => void;
  /** Clears this selection and returns its undo while no newer selection replaces it. */
  take: () => (() => void) | undefined;
  /** What is in the box is going out with an Approve. */
  busy: boolean;
}

/** An Approve that takes the box along. */
export interface BoxNote {
  approve: () => void;
  /** Marked pictures are being drawn in and sent up before it goes. */
  busy: boolean;
  /** Why it cannot go yet. */
  waits?: string;
}

/** Marked pictures being drawn in for an Approve, by box: it outlasts the page. */
const useBaking = keptState(() => ({ on: false }));

/** The Approve that takes the box's words and files, while there are any. None while the box is for something else: a Send back being
 *  written, or a comment that hands the task to someone (`taken`). */
export function useBoxNote(
  t: TaskDetail | undefined,
  { draft, setDraft, attach, reply, setReply }: TaskBox,
): { note: BoxNote | null; hand: Hand; taken: boolean } {
  const { approveWith } = useAnswer({ id: t?.id ?? 0, title: t?.title ?? '', review: t?.review ?? null });
  const dir = useDirectory();
  const bake = useBakeMarked();
  const backing = useSendBackOpen(t?.id ?? 0);
  const [selection, setSelection] = useState<{ to: string | null }>({ to: null });
  const { to } = selection;
  const baking = useBaking(`task:${t?.id ?? 0}`);
  const busy = baking.state.on;
  const take = () => {
    if (to === null) return;
    const cleared = { to: null };
    setSelection((current) => (current === selection ? cleared : current));
    return () => setSelection((current) => (current === cleared ? selection : current));
  };
  const hand = { to, setTo: (next: string | null) => setSelection({ to: next }), take, busy };
  const taken = !!to || backing;
  const words = draft.trim();
  const marked = attach.marked.list;
  const empty = !words && !attach.uploads.length && !attach.folders.length && !marked.length;
  if (!t?.review?.ready) return { note: null, hand, taken };
  // The box is already empty by then: this keeps a second Approve from going first.
  if (busy) return { note: { approve: () => {}, busy }, hand, taken };
  if (empty || taken) return { note: null, hand, taken };
  const approve = () => {
    if (attach.over) return tellTooMany();
    // Out at the press, so what is written or added from here on stays in the box.
    const { ids } = attach;
    const files = attach.takeOut();
    setDraft('');
    setReply(null);
    const undone = () => {
      setDraft((since) => [words, since].filter(Boolean).join('\n'));
      setReply((since) => since ?? reply);
      files.back();
    };
    const go = (text: string, all: string[]) => {
      const note = withImages(toRefs(dir, text), namedUploads(all));
      approveWith(note, { undone, sent: files.gone });
    };
    if (!marked.length) return go(words, ids);
    baking.set({ on: true });
    bake(words, marked).then(
      (made) => {
        baking.set({ on: false });
        go(made.text.trim(), [...made.ids, ...ids]);
      },
      (e: unknown) => {
        baking.set({ on: false });
        undone();
        toastFailed('The marked pictures did not go', e);
      },
    );
  };
  return { note: { approve, busy, waits: attach.sendable ? undefined : 'Files are not up yet' }, hand, taken };
}
