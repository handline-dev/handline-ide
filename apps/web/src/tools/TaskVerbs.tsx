// The task page's More menu: the verbs its state allows (Done, Later, Back to draft, Reopen, Discard).
import { useWrite } from '@handline/app-data';
import { Check, Ellipsis, FilePen, RotateCcw, Trash2 } from 'lucide-react';
import { LaterMenu } from '#src/requests/LaterMenu.tsx';
import type { TaskLater } from '#src/requests/taskLater.ts';
import { useLost } from '#src/connection/lost.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { sayRefusal } from '#src/ui/refusal.tsx';

/** The task's verbs: Done or Reopen, Discard; `later` only while the task is the person's turn. */
export function Verbs({ id, open, state, later }: { id: number; open: boolean; state: string; later: TaskLater | null }) {
  const done = useWrite('task.done');
  const reopen = useWrite('task.reopen');
  const discard = useWrite('task.discard');
  const draft = useWrite('task.draft');
  const lost = useLost();
  return (
    // Every verb in the one menu: the state is read at the title, the verbs are asked for here.
    <div className="flex shrink-0 items-center">
      <Menu
        align="end"
        trigger={
          <IconButton label="More">
            <Ellipsis size={16} />
          </IconButton>
        }
      >
        {open && (
          <MenuItem disabled={lost} icon={<Check size={14} />} onClick={() => done.mutate({ task: id }, { onError: sayRefusal })}>
            Done
          </MenuItem>
        )}
        {later && <LaterMenu isOff={!!later.state} onPick={later.put} />}
        {state === 'queued' && (
          <MenuItem disabled={lost} icon={<FilePen size={14} />} onClick={() => draft.mutate({ tasks: [id] }, { onError: sayRefusal })}>
            Back to draft
          </MenuItem>
        )}
        {state === 'done' && (
          <MenuItem disabled={lost} icon={<RotateCcw size={14} />} onClick={() => reopen.mutate({ task: id })}>
            Reopen
          </MenuItem>
        )}
        {open && (
          <MenuItem
            danger
            disabled={lost}
            icon={<Trash2 size={14} />}
            onClick={() => discard.mutate({ task: id }, { onError: sayRefusal })}
          >
            Discard
          </MenuItem>
        )}
      </Menu>
    </div>
  );
}
