import { useNameOf, useTasks } from '@handline/app-data';
import { Hourglass } from 'lucide-react';
import { Linked } from '#src/ui/Markdown.tsx';

/** Under a waiting task's title: what it waits on as its request row says it, the first task named with its title and who holds it. */
export function WaitingLine({ first }: { first: number }) {
  const nameOf = useNameOf();
  const waited = useTasks({ ids: [first] }).data?.items[0];
  return (
    <p className="flex min-w-0 items-center gap-1.5 pb-1 text-sm whitespace-pre text-muted">
      <Hourglass size={14} className="shrink-0" aria-hidden />
      <span className="shrink-0">Waiting on</span>
      <span className="shrink-0">
        <Linked text={`T${first}`} />
      </span>
      {waited && <span className="min-w-0 truncate text-fg">{waited.title}</span>}
      {waited && <span className="shrink-0">· {nameOf(waited.acting ?? waited.to)}</span>}
    </p>
  );
}
