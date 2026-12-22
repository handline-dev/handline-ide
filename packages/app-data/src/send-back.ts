// Which task's comment box is in a verdict mode: the Ready's Send back opens it to write the send-back note, its Approve's chevron to
// write the approval's note; the box sends the words as that note.
import { sharedValue } from '#src/shared-value.ts';

const open = sharedValue<{ task: number; mode: 'back' | 'approve' } | null>(null);

export const openSendBack = (task: number) => open.set({ task, mode: 'back' });
export const openApproveNote = (task: number) => open.set({ task, mode: 'approve' });
export const closeSendBack = () => open.set(null);
export const useSendBackOpen = (task: number) => {
  const now = open.useValue();
  return now?.task === task && now.mode === 'back';
};
export const useApproveNoteOpen = (task: number) => {
  const now = open.useValue();
  return now?.task === task && now.mode === 'approve';
};
