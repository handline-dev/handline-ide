// The task page's More menu: the verbs its state allows (Done, Later, Back to draft, Reopen, Discard).
import { useWrite } from '@handline/app-data';
import { Check, Ellipsis, FilePen, RotateCcw, Trash2 } from 'lucide-react';
import { useRef } from 'react';
import { LaterMenu } from '#src/requests/LaterMenu.tsx';
import { useDiscardAsking } from '#src/requests/discardAsking.tsx';
import type { TaskLater } from '#src/requests/taskLater.ts';
import { useLost } from '#src/connection/lost.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { sayRefusal } from '#src/ui/refusal.tsx';

/** The task's verbs: Done or Reopen, Discard; `later` only while the task is the person's turn. */
export function Verbs({
  id,
  isRequest,
  open,
  state,
  later,
}: {
  id: number;
  isRequest: boolean;
  open: boolean;
  state: string;
  later: TaskLater | null;
}) {
  const said = { sayRefused: sayRefusal };
  const done = useWrite('task.done', undefined, said);
  const reopen = useWrite('task.reopen');
  const discard = useWrite('task.discard', undefined, said);
  const draft = useWrite('task.draft', undefined, said);
  const lost = useLost();
  const asking = useDiscardAsking();
  const row = useRef<HTMLDivElement>(null);
  const discardTask = async () => {
    const more = row.current?.querySelector('button');
    const how = more && (await asking(more, isRequest ? [id] : []));
    if (how) discard.mutate({ task: id, ...how });
  };
  return (
    // Every verb in the one menu: the state is read at the title, the verbs are asked for here.
    <div ref={row} className="flex shrink-0 items-center">
      <Menu
        align="end"
        trigger={
          <IconButton label="More">
            <Ellipsis size={16} />
          </IconButton>
        }
      >
        {open && (
          <MenuItem disabled={lost} icon={<Check size={14} />} onClick={() => done.mutate({ task: id })}>
            Done
          </MenuItem>
        )}
        {later && <LaterMenu isOff={!!later.state} onPick={later.put} />}
        {state === 'queued' && (
          <MenuItem disabled={lost} icon={<FilePen size={14} />} onClick={() => draft.mutate({ tasks: [id] })}>
            Back to draft
          </MenuItem>
        )}
        {state === 'done' && (
          <MenuItem disabled={lost} icon={<RotateCcw size={14} />} onClick={() => reopen.mutate({ task: id })}>
            Reopen
          </MenuItem>
        )}
        {open && (
          <MenuItem danger disabled={lost} icon={<Trash2 size={14} />} onClick={() => void discardTask()}>
            Discard
          </MenuItem>
        )}
      </Menu>
    </div>
  );
}
