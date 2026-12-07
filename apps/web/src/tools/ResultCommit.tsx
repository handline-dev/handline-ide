import type { MouseEvent } from 'react';
// A finished task's result as code hosts show a commit: the short id, the commit's own line, its lines changed and when, last. A click opens
// the task's Code tab at that commit; the full id copies from the row.
import { taskOutcome } from '@handline/app-core/tasks';
import { useRead } from '@handline/app-data';
import { GitCommitHorizontal, GitPullRequest } from 'lucide-react';
import { CopyButton } from '#src/chat/MessageActions.tsx';
import { codeOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { pickCommit } from '#src/tools/TaskCode.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { DiffCount } from '#src/ui/DiffCount.tsx';

const row = 'group mb-2 flex w-full min-w-0 items-center gap-2 rounded-md px-1 py-1 text-left text-sm';

export function ResultCommit({ task, evidence, title }: { task: number; evidence: string; title: string }) {
  const o = taskOutcome(evidence, title);
  const commits = useRead('task.changes', { task }).data?.commits;
  const open = useOpenable(codeOf(task));
  if (o.pr !== null)
    return (
      <span className={row}>
        <GitPullRequest size={14} className="shrink-0 text-muted" />
        <span className="font-mono text-xs">PR #{o.pr}</span>
      </span>
    );
  const sha = o.sha;
  if (!sha) return null;
  const c = commits?.find((x) => x.sha.startsWith(sha) || sha.startsWith(x.sha));
  const openCommit = (e: MouseEvent<HTMLButtonElement>) => {
    if (c) pickCommit(task, c.sha);
    open.onClick(e);
  };
  return (
    <div className={`${row} hover:bg-hover/30`}>
      <button
        type="button"
        {...open}
        onClick={openCommit}
        title="Open its changes"
        className="flex min-w-0 flex-1 items-center gap-2 text-left"
      >
        <GitCommitHorizontal size={14} className="shrink-0 text-muted" />
        <span className="shrink-0 font-mono text-xs text-accent">{sha.slice(0, 7)}</span>
        {c && <span className="min-w-0 flex-1 truncate">{c.subject.replace(/\s*\([^()]*\)\s*$/, '')}</span>}
        {c && <DiffCount added={c.added} deleted={c.deleted} />}
        {c && (
          <span className="shrink-0 text-xs text-muted">
            <Ago at={c.at} />
          </span>
        )}
      </button>
      <span className="opacity-0 group-hover:opacity-100 focus-within:opacity-100">
        <CopyButton text={sha} />
      </span>
    </div>
  );
}
