// Which task's comment box is writing a Send back: the Ready's Send back opens it, the box sends the words as the send-back note.
import { sharedValue } from '#src/shared-value.ts';

const open = sharedValue<number | null>(null);

export const openSendBack = (task: number) => open.set(task);
export const closeSendBack = () => open.set(null);
export const useSendBackOpen = (task: number) => open.useValue() === task;
