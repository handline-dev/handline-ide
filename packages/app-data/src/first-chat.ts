// The first run's pick of a chat ("Build a team from this chat"), kept on the device until chats.continue is accepted. The daemon refuses
// chats.continue while the lead has no account to start on, so the call waits for the lead's login.
import { useEffect, useRef, useSyncExternalStore } from 'react';
import { port } from '#src/port.ts';
import { useAgents, useDirectory, useRead } from '#src/read.ts';
import { useWrite } from '#src/write.ts';

/** What the person picked, and where its making has got to. */
export type FirstChatPick = { chat: string; folder: string; name: string; machine?: string; operation?: string };

/** making: the workspace is being made; waiting-login: it is made but its lead has no AI account to start on, and takes the chat once it has
 *  one; taking: chats.continue is under way; failed: the workspace was not made (`message`); take-failed: the lead did not take the chat
 *  over (`message`; `retry` asks again). */
export type FirstChatState = 'making' | 'waiting-login' | 'taking' | 'failed' | 'take-failed';

const NAME = 'first-chat';
const watchers = new Set<() => void>();
const readPick = () => port().kept.read<FirstChatPick | null>(NAME, null);
// The kept value is parsed afresh at each read, so the last parse is held until a write, which useSyncExternalStore needs to stay still.
let held: { raw: string; value: FirstChatPick | null } | null = null;
function currentPick(): FirstChatPick | null {
  const value = readPick();
  const raw = JSON.stringify(value);
  if (held?.raw !== raw) held = { raw, value };
  return held.value;
}
const setPick = (next: FirstChatPick | null) => {
  port().kept.write(NAME, next ?? undefined);
  watchers.forEach((w) => w());
};
const watch = (w: () => void) => {
  watchers.add(w);
  return () => void watchers.delete(w);
};
const PICK_KEY = (p: FirstChatPick) => `first-chat:${p.operation ?? p.chat}`.slice(0, 128);

export function useFirstChat() {
  const pick = useSyncExternalStore(watch, currentPick);
  const create = useWrite('workspace.create');
  const take = useWrite('chats.continue');
  const op = useRead('operation.get', { operation: pick?.operation ?? '' }, { enabled: !!pick?.operation });
  const dir = useDirectory();
  const agents = useAgents().data?.agents;
  const sent = useRef<string | null>(null);

  const opData = pick?.operation ? op.data : undefined;
  const registered = (opData?.result as { registered?: boolean } | null)?.registered === true;
  const madeFailed = opData?.state === 'failed' && !registered;
  const [wsName, leadName] = ((opData?.result as { agent?: string } | null)?.agent ?? '').split('/');
  const ws = dir.workspaces.find((w) => w.name === wsName)?.key;
  const lead = dir.agents.find((a) => a.key === opData?.agent || (!!ws && a.workspace === ws && a.name === leadName))?.key;
  const row = agents?.find((a) => a.key === lead);
  const made = opData?.state === 'done' || registered;
  const needsLogin = !!row?.needs_login;
  const ready = made && !!lead && !!row && !needsLogin;

  useEffect(() => {
    if (!pick || !ready || !lead || sent.current === PICK_KEY(pick)) return;
    sent.current = PICK_KEY(pick);
    take.mutate(
      { agent: lead, chat: pick.chat, ...(pick.machine ? { machine: pick.machine } : {}), request_id: PICK_KEY(pick) },
      {
        onSuccess: () => setPick(null),
      },
    );
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once per pick, when its lead can take the chat
  }, [pick?.chat, pick?.operation, ready, lead]);

  let state: FirstChatState | null = null;
  let message: string | undefined;
  if (pick) {
    if (madeFailed) [state, message] = ['failed', opData?.message ?? undefined];
    else if (take.isError) [state, message] = ['take-failed', (take.error as Error).message];
    else if (made && needsLogin) state = 'waiting-login';
    else if (made && ready) state = 'taking';
    else state = 'making';
  }

  return {
    pick,
    /** The new lead's key once the workspace is made, for opening its chat. */
    lead: made ? lead : undefined,
    state,
    message,
    /** Keeps the pick, makes the workspace in its folder, and hands the chat to its lead once the lead can start. */
    start: (next: FirstChatPick) => {
      if (pick) return;
      sent.current = null;
      take.reset();
      setPick(next);
      create.mutate(
        { name: next.name, folder: next.folder },
        {
          onSuccess: (r) => setPick({ ...next, operation: (r as { operation: string }).operation }),
          onError: () => setPick(null), // the write's own toast says why
        },
      );
    },
    /** Asks the lead to take the chat again after a take-failed. */
    retry: () => {
      sent.current = null;
      take.reset();
      setPick(pick ? { ...pick } : pick);
    },
    /** Drops the pick: the person went another way, or a failed making is read. */
    dismiss: () => {
      take.reset();
      setPick(null);
    },
  };
}
