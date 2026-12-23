// Which task's comment box is in a verdict mode: the Ready's Send back opens it to write the send-back note, its Approve's chevron to
// write the approval's note; the box sends the words as that note. `presses` counts the presses, so a press on a mode already open
// can point at the box.
import { sharedValue } from '#src/shared-value.ts';

const open = sharedValue<{ task: number; mode: 'back' | 'approve'; presses: number } | null>(null);

const press = (task: number, mode: 'back' | 'approve') => {
  const now = open.get();
  open.set({ task, mode, presses: now?.task === task && now.mode === mode ? now.presses + 1 : 0 });
};
export const openSendBack = (task: number) => press(task, 'back');
export const openApproveNote = (task: number) => press(task, 'approve');
export const closeSendBack = () => open.set(null);
export const useSendBackOpen = (task: number) => {
  const now = open.useValue();
  return now?.task === task && now.mode === 'back';
};
export const useApproveNoteOpen = (task: number) => {
  const now = open.useValue();
  return now?.task === task && now.mode === 'approve';
};
/** How many times the open mode was pressed again while open (0 until then): the box lights up on each. */
export const useModeRepeats = (task: number) => {
  const now = open.useValue();
  return now?.task === task ? now.presses : 0;
};
