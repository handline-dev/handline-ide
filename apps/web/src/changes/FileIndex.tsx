// The index of a diff's files: what is picked above it, a filter, and the files in runs by folder with their counts. The file at the
// top of the view is marked; a click goes to a file.
import { fileGroups } from '@handline/app-core/tasks';
import { MessageSquare } from 'lucide-react';
import type { ReactNode } from 'react';
import { useTabState } from '#src/persist/tabState.ts';
import type { ViewFile } from '#src/changes/DiffView.tsx';
import { DiffCount } from '#src/ui/DiffCount.tsx';
import { Empty } from '#src/ui/Empty.tsx';

export function FileIndex({
  picker,
  files,
  current,
  onPick,
}: {
  picker?: ReactNode;
  files: ViewFile[];
  current: number;
  onPick: (i: number) => void;
}) {
  const [filter, setFilter] = useTabState('file-filter', '');
  const groups = fileGroups(
    files.map((f) => f.path),
    filter,
  );
  return (
    <nav aria-label="Files" className="flex flex-col gap-2 text-sm">
      <div className="sticky top-0 z-10 flex flex-col gap-2 bg-bg pb-1">
        {picker}
        <input
          type="search"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder="Filter files"
          className="h-7 rounded-md border border-border bg-bg px-2 text-sm text-fg outline-none placeholder:text-muted focus:border-accent"
        />
      </div>
      <div className="flex flex-col gap-0.5 px-1 pb-2">
        {groups.map((g) => (
          <div key={`${g.dir}:${g.files[0].at}`} className="flex flex-col">
            {g.dir && (
              <span className="truncate px-3 pt-2 pb-1 text-xs text-muted" title={g.dir}>
                {g.dir}
              </span>
            )}
            {g.files.map((f) => {
              const file = files[f.at];
              return (
                <button
                  key={file.key}
                  type="button"
                  onClick={() => onPick(f.at)}
                  aria-current={f.at === current ? 'location' : undefined}
                  title={f.path}
                  className={`flex h-8 items-center gap-2 rounded-md border px-3 text-left ${f.at === current ? 'border-accent' : 'border-transparent hover:bg-hover/30'}`}
                >
                  <span className="min-w-0 flex-1 truncate text-fg">{f.name}</span>
                  {!!file.comments && (
                    <span className="flex shrink-0 items-center gap-0.5 text-xs text-accent">
                      <MessageSquare size={11} />
                      {file.comments}
                    </span>
                  )}
                  <DiffCount added={file.added} deleted={file.deleted} />
                </button>
              );
            })}
          </div>
        ))}
        {!groups.length && <Empty text="No file matches" onClear={() => setFilter('')} />}
      </div>
    </nav>
  );
}
