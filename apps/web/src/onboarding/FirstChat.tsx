// Mounted at the root: the first chat picked on the first run (ChatStart.tsx) is kept past a restart, handed to its lead once the lead can
// start, and the lead's chat opens as soon as the workspace is made.
import { useFirstChat } from '@handline/app-data';
import { useEffect, useRef } from 'react';
import { askFocus } from '#src/chat/focusAsked.ts';
import { goAgent } from '#src/layout/openTab.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

export function FirstChat() {
  const { pick, state, message, lead, dismiss } = useFirstChat();
  const opened = useRef<string | null>(null);
  const key = pick ? (pick.operation ?? pick.chat) : null;
  useEffect(() => {
    if (!lead || !key || opened.current === key) return;
    opened.current = key;
    askFocus(lead);
    goAgent(lead);
  }, [lead, key]);
  useEffect(() => {
    if (state === 'failed') toastFailed('Not started', message ?? '');
    if (state === 'take-failed') toastFailed('The chat was not taken over', message ?? '');
    if (state === 'failed' || state === 'take-failed') dismiss();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once per failure
  }, [state]);
  return null;
}
