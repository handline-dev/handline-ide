// Mounted at the root while the first workspace is made from the folder pane (FolderStart.tsx): once its lead is up it opens the lead's
// chat, sending the first task first when one was given.
import { useCreateProgress, useDirectory } from '@handline/app-data';
import { useEffect, useState } from 'react';
import { askFocus } from '#src/chat/focusAsked.ts';
import { goAgent } from '#src/layout/openTab.tsx';
import { setStarting, useStarting } from '#src/onboarding/data/starting.ts';
import { toastFailed } from '#src/ui/toastFailed.ts';

export function FirstStart() {
  const s = useStarting();
  return s?.operation ? <Starting key={s.operation} operation={s.operation} task={s.task} /> : null;
}

function Starting({ operation, task }: { operation: string; task: string }) {
  const [sent, setSent] = useState(false);
  const p = useCreateProgress(operation, { task, box: '2h' }, () => setSent(true));
  const state = p.op?.state;
  const sendError = p.ask.error;
  const registered = state === 'failed' && (p.op?.result as { registered?: boolean } | null)?.registered === true;
  const dir = useDirectory();
  // The daemon's result names the new agent as workspace/name, never by its key.
  const [wsName, name] = ((p.op?.result as { agent?: string } | null)?.agent ?? '').split('/');
  const ws = dir.workspaces.find((w) => w.name === wsName)?.key;
  const key = dir.agents.find((a) => a.key === p.agent || (!!ws && a.workspace === ws && a.name === name))?.key;
  useEffect(() => {
    if (state !== 'failed' && !sendError) return;
    // A refused send is already a toast (the write's own); only the operation's failure is said here.
    // A registered workspace whose lead did not start opens at its lead's chat, where the Connect strip offers the fix.
    if (state === 'failed' && !registered) toastFailed('Not started', p.op?.message ?? '');
    if (!registered) setStarting(null);
  }, [state, sendError, p.op?.message, registered]);
  // With no first task there is nothing to send: the lead being up is enough.
  const ready = task.trim() ? sent : p.done;
  useEffect(() => {
    if (!(ready || registered) || !key) return;
    setStarting(null);
    askFocus(key);
    goAgent(key);
  }, [ready, registered, key]);
  return null;
}
