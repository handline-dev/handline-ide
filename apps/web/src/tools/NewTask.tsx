// New task: give an agent a task from the Tasks tab. The comment box's Composer with a To picker; the first line is the title.
import { taskText, withImages } from '@handline/app-core';
import { knownAttachments, useAgents, useNameOf, useWrite } from '@handline/app-data';
import { ChevronDown, Plus, UserRound } from 'lucide-react';
import { useState } from 'react';
import { useAttachments } from '#src/chat/attachments.tsx';
import { Composer } from '#src/chat/Composer.tsx';
import { Button } from '#src/ui/Button.tsx';
import { FileDropArea } from '#src/ui/fileDrop.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { NamePicker } from '#src/ui/NamePicker.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

const LIKELY = 6;

/** The button on the Tasks tab's filter row; `agent` is the one the tab names, picked to start with. */
export function NewTaskButton({ agent, onGiven }: { agent: string | null; onGiven: () => void }) {
  const open = () => void openModal<boolean>((close) => <NewTask agent={agent} close={close} />).then((given) => given && onGiven());
  return (
    <Button size="md" variant="ghost" icon={<Plus size={14} />} className="ml-auto" onClick={open}>
      New task
    </Button>
  );
}

function NewTask({ agent, close }: { agent: string | null; close: (given?: boolean) => void }) {
  const [to, setTo] = useState(agent);
  const [draft, setDraft] = useState('');
  const [requestId] = useState(() => `new-task:${crypto.randomUUID()}`);
  const attach = useAttachments('new-task');
  const give = useWrite('task.new');
  const send = (text: string, ids: string[]) => {
    const { title, body } = taskText(text);
    if (!to || !title) return;
    const known = knownAttachments(ids);
    const files = ids.map((id) => ({ id, name: known.find((a) => a.id === id)?.name ?? '' }));
    give.mutate(
      { owner: to, title, body: withImages(body, files), request_id: requestId },
      {
        onSuccess: () => close(true),
        onError: (e) => {
          setDraft(text);
          toastFailed(ids.length ? 'The task was not given; attach the files again' : 'The task was not given', e);
        },
      },
    );
  };
  return (
    <ModalFrame title="New task" size="lg" onClose={() => close()}>
      <FileDropArea take={attach.add} className="flex flex-col">
        <Composer
          agent="new-task"
          draft={draft}
          setDraft={setDraft}
          attach={attach}
          placeholder="Task title, details below"
          sendLabel="Give"
          locked={give.isPending || !to || !taskText(draft).title}
          leading={<ToPicker to={to} onPick={setTo} />}
          onSend={send}
        />
      </FileDropArea>
    </ModalFrame>
  );
}

function ToPicker({ to, onPick }: { to: string | null; onPick: (to: string) => void }) {
  const nameOf = useNameOf();
  const everyone = (useAgents().data?.agents ?? []).map((a) => a.key);
  return (
    <NamePicker
      trigger={
        <button type="button" className="flex h-7 items-center gap-1 rounded-md px-2 text-xs text-muted hover:bg-hover/30 hover:text-fg">
          <UserRound size={14} />
          {to ? `To ${nameOf(to)}` : 'To'}
          <ChevronDown size={12} />
        </button>
      }
      everyone={everyone}
      likely={everyone.slice(0, LIKELY)}
      label={nameOf}
      onPick={onPick}
    />
  );
}
