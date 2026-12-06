// A workspace page's header: its name, renamed in place (click it, a pencil on hover; Enter or a click away keeps, Escape leaves it), and
// its … actions.
import { useWrite } from '@handline/app-data';
import { Pencil } from 'lucide-react';
import { useState, type KeyboardEvent } from 'react';
import { asName, checkName } from '#src/newTeam.ts';
import { useTakenNames } from '#src/workspace/NameStep.tsx';
import { toast } from '#src/ui/toast.tsx';
import { useSelectWhen } from '#src/ui/guard.ts';
import { WorkspaceMark } from '#src/workspace/WorkspaceMark.tsx';
import { IconPicker } from '#src/workspace/IconPicker.tsx';
import { WorkspaceMore } from '#src/workspace/WorkspaceMenu.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

export function WorkspaceTitle({ ws, name }: { ws: string; name: string }) {
  const taken = useTakenNames(ws);
  const set = useWrite('workspace.set');
  const [typed, setTyped] = useState<string | null>(null);
  const box = useSelectWhen<HTMLInputElement>(typed !== null);
  const keep = () => {
    if (typed === null) return;
    setTyped(null);
    const check = checkName(typed, taken);
    if (check.error) return toast(check.error, { tone: 'warning' });
    if (check.name !== name) set.mutate({ workspace: ws, name: check.name }, { onError: (e) => toastFailed('Not renamed', e) });
  };
  const keys = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter' && !e.nativeEvent.isComposing) keep();
    if (e.key === 'Escape') {
      e.stopPropagation();
      setTyped(null);
    }
  };
  const text = 'h-9 min-w-0 rounded-md px-2 text-xl font-semibold';
  return (
    <div className="flex items-center gap-3">
      <IconPicker
        ws={ws}
        trigger={
          <button
            type="button"
            aria-label="Change icon"
            title="Change icon"
            className="rounded-lg outline-none focus-visible:ring-2 focus-visible:ring-accent"
          >
            <WorkspaceMark ws={ws} name={name} size={32} />
          </button>
        }
      />
      <div className="flex min-w-0 flex-1">
        {typed === null ? (
          <button
            type="button"
            title="Rename"
            onClick={() => setTyped(name)}
            className={`${text} group -ml-2 flex cursor-pointer items-center gap-2 text-left hover:bg-hover/40`}
          >
            <span className="truncate">{set.isPending ? set.variables?.name : name}</span>
            <Pencil size={14} className="shrink-0 text-muted opacity-0 group-hover:opacity-100" />
          </button>
        ) : (
          <input
            autoFocus
            aria-label="Workspace name"
            value={typed}
            ref={box}
            onChange={(e) => setTyped(asName(e.target.value))}
            onKeyDown={keys}
            onBlur={keep}
            className={`${text} -ml-2 w-full max-w-sm border border-accent bg-bg outline-none`}
          />
        )}
      </div>
      <WorkspaceMore ws={ws} />
    </div>
  );
}
