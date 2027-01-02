// An office's history, opened from its menu (RoomMenu.tsx): a panel at the right of the office, newest first: who changed what, when, what
// they said of it, and Undo, or who took it back; the changes to its workspace's groups among them.
import { useNameOf, useRead } from '@handline/app-data';
import { useHello, useMe } from '@handline/app-react';
import { History, Undo2, X } from 'lucide-react';
import { agoOrDate } from '@handline/app-core/shared';
import { historyOf, type Entry } from '#src/town/changes.ts';
import { useGroupsUndo, useUndo } from '#src/town/useUndo.ts';
import { useTownShown } from '#src/town/Windows.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Empty } from '#src/ui/Empty.tsx';
import { Mark } from '#src/ui/Face.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { ListLoading } from '#src/ui/Loading.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { useNarrow } from '#src/ui/narrow.ts';
import { useLayer } from '#src/ui/layers.tsx';

/** How much of the pane's bottom a phone's history keeps clear of: the zoom. */
const CLEAR = 56;

/** The history of `workspace`'s office; `undoes`: whoever looks may take a change of the office back, told to `onUndone`; the owner may
 *  take back a change to the groups. */
export function OfficeHistory({
  workspace,
  undoes,
  onUndone,
  onClose,
}: {
  workspace: string;
  undoes: boolean;
  onUndone: (change: number) => void;
  onClose: () => void;
}) {
  const { rightCover } = useTownShown();
  const narrow = useNarrow();
  const read = useRead('office.changes', { workspace });
  const groups = useRead('groups.changes', { workspace });
  const office = useUndo(workspace, onUndone);
  const group = useGroupsUndo(workspace);
  const owner = useHello()?.role === 'owner' && !narrow;
  useLayer({ close: onClose });
  const all = read.data?.changes && groups.data?.changes && historyOf(read.data.changes, groups.data.changes);
  const failed = read.isError ? read : groups.isError ? groups : null;
  const retry = () => Promise.all([read, groups].filter((r) => r.isError).map((r) => r.refetch()));
  return (
    <div
      className={`pointer-events-none absolute top-3 z-10 flex flex-col ${narrow ? 'left-3' : 'w-96'}`}
      style={{ right: 12 + rightCover, bottom: narrow ? CLEAR : 12 }}
    >
      <div data-no-walk className="pointer-events-auto flex min-h-0 flex-col rounded-lg border border-border bg-bg text-sm">
        <div className="flex shrink-0 items-center gap-2 py-2 pr-2 pl-3">
          <History size={14} className="text-muted" />
          <span className="font-medium">History</span>
          <span className="flex-1" />
          <IconButton label="Close" onClick={onClose}>
            <X size={14} />
          </IconButton>
        </div>
        <div className="flex min-h-0 flex-col overflow-y-auto">
          {!all && !failed && <ListLoading rows={3} />}
          {!all && failed && <LoadFailed what="History" retry={retry} error={failed.error} className="px-3" />}
          {all?.length === 0 && <Empty text="No changes" />}
          {all?.map((entry) => {
            const { busy, undo } = entry.of === 'office' ? office : group;
            const may = entry.of === 'office' ? undoes : owner;
            return (
              <ChangeRow
                key={`${entry.of}:${entry.row.change.id}`}
                workspace={workspace}
                entry={entry}
                busy={'undo' in entry.row && busy === entry.row.undo}
                onUndo={may ? (change) => void undo(change) : undefined}
              />
            );
          })}
        </div>
      </div>
    </div>
  );
}

function ChangeRow({
  workspace,
  entry: { row, what },
  busy,
  onUndo,
}: {
  workspace: string;
  entry: Entry;
  busy: boolean;
  onUndo?: (change: number) => void;
}) {
  const me = useMe();
  const nameOf = useNameOf(workspace);
  const called = (key: string) => (key === me ? 'You' : nameOf(key));
  const { by, at, said } = row.change;
  return (
    <div className="flex items-start gap-2 border-t border-border px-3 py-2">
      <Mark who={by} mine={by === me} />
      <div className="flex min-w-0 flex-1 flex-col">
        <span className="break-words">
          <span className="font-medium">{called(by)}</span> {what} <span className="whitespace-nowrap text-muted">· {agoOrDate(at)}</span>
        </span>
        {said && <span className="break-words text-muted">“{said}”</span>}
        {'undoneBy' in row && (
          <span className="flex items-center gap-1 text-muted">
            <Undo2 size={12} />
            Undone by {row.undoneBy === me ? 'you' : called(row.undoneBy)}
          </span>
        )}
      </div>
      {'undo' in row && onUndo && (
        <Button size="sm" icon={<Undo2 />} busy={busy} onClick={() => onUndo(row.undo)}>
          Undo
        </Button>
      )}
    </div>
  );
}
