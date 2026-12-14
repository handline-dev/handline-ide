// Settings > Devices: what the master put back from a machine that had been master, in one line; pressing it lists the tasks it became.
import { ArchiveRestore, ChevronDown } from 'lucide-react';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { usePutBack } from '#src/settings/data/devices.ts';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { TaskTitle } from '#src/ui/TaskCard.tsx';

export function PutBackNote() {
  const p = usePutBack();
  if (!p) return null;
  const line = (
    <>
      <ArchiveRestore size={16} className="shrink-0 text-muted" />
      <span className="min-w-0 truncate">{p.line}</span>
    </>
  );
  if (!p.ids.length)
    return (
      <p role="note" className="flex items-center gap-2 text-sm text-fg">
        {line}
      </p>
    );
  return (
    <Menu
      trigger={
        <button type="button" className="flex max-w-full items-center gap-2 self-start text-sm text-fg hover:underline">
          {line}
          <ChevronDown size={14} className="shrink-0 text-muted" />
        </button>
      }
    >
      {p.ids.map((id) => (
        <PutBackTask key={id} id={id} />
      ))}
    </Menu>
  );
}

function PutBackTask({ id }: { id: number }) {
  const { onClick } = useOpenable(taskOf(id));
  return (
    <MenuItem onClick={onClick}>
      <span className="flex max-w-96 min-w-0 items-center gap-2">
        <span className="shrink-0 text-muted">T{id}</span>
        <TaskTitle id={id} />
        <span className="shrink-0 text-muted">Draft</span>
      </span>
    </MenuItem>
  );
}
