import type { Methods } from '@handline/client';
import { DiffCount } from '#src/ui/DiffCount.tsx';
import { count } from '#src/format/count.ts';
// A task's code: its commits with All changes first, and the files of what is picked, each opening its diff in the look of the agent's
// Changes. The diff is read apart, of the files listed. In a tab of its own (code:<id>, CodeTab) and in a story sub-task's Code tab; the task's change size opens the tab (ChangeSize).
// A line or a file takes a comment; the comments wait as drafts of the task, on every view of its code, and go out once (CommentBar).
import { useRead } from '@handline/app-data';
import { useEffect, useState } from 'react';
import { diffFiles } from '@handline/app-core';
import { TaskCommentBar } from '#src/changes/CommentBar.tsx';
import { Elsewhere, File, noted } from '#src/changes/DiffFile.tsx';
import { taskPlace, useLineDrafts, useMovedMarked } from '#src/changes/lineDrafts.ts';
import { codeOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { Name } from '#src/ui/Face.tsx';
import { LinesLoading } from '#src/ui/Loading.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';

/** Files listed before the rest fold into "Show N more files". */
const FIRST = 20;

type Changes = Methods['task.changes']['result'];

const sum = (rows: { added: number; deleted: number }[]) => ({
  added: rows.reduce((n, r) => n + r.added, 0),
  deleted: rows.reduce((n, r) => n + r.deleted, 0),
});

function Lines({ added, deleted }: { added: number; deleted: number }) {
  return <DiffCount added={added} deleted={deleted} />;
}

/** The task's change size, "+280 −72 · 26 files", which opens its Code tab by the app's one scheme; nothing while it has no commits. */
export function ChangeSize({ task }: { task: number }) {
  const all = useRead('task.changes', { task }).data;
  const open = useOpenable(codeOf(task));
  if (!all?.commits.length) return null;
  const { added, deleted } = sum(all.files);
  return (
    <button
      type="button"
      {...open}
      title="Open its code"
      className="self-start rounded-sm text-sm text-muted hover:bg-hover/30 hover:text-fg"
    >
      <DiffCount added={added} deleted={deleted} /> {count(all.files.length, 'file')}
    </button>
  );
}

/** The Code tab of its own, "T<n> Code". */
export function CodeTab({ id }: { id: number }) {
  // The bar of waiting comments stays at the top of the scroll area: no fade over it.
  const waiting = useLineDrafts(taskPlace(id)).list.length > 0;
  return (
    <ScrollFade keep={`code:${id}`} fadeTop={!waiting} className="min-h-0 flex-1">
      <TaskCode task={id} />
    </ScrollFade>
  );
}

// A commit a click elsewhere asked the task's Code tab to show: kept for a tab that mounts after it, and told to one already open.
const wanted = new Map<number, string>();
const PICK = 'handline:pick-commit';
export function pickCommit(task: number, sha: string) {
  wanted.set(task, sha);
  setTimeout(() => window.dispatchEvent(new CustomEvent(PICK, { detail: task })));
}

/** Commits on top, the picked one's files under them. */
export function TaskCode({ task }: { task: number }) {
  const [commit, pick] = useState<string | null>(null);
  useEffect(() => {
    const take = () => {
      const w = wanted.get(task);
      wanted.delete(task);
      if (w) pick(w);
    };
    take();
    const on = (e: Event) => (e as CustomEvent<number>).detail === task && take();
    window.addEventListener(PICK, on);
    return () => window.removeEventListener(PICK, on);
  }, [task]);
  const all = useRead('task.changes', { task });
  const one = useRead('task.changes', { task, commit: commit ?? undefined }, { enabled: !!commit });
  if (all.isPending) return <LinesLoading label="Loading the changes" />;
  if (all.isError || !all.data) return <p className="p-4 text-sm text-danger">The changes did not load.</p>;
  const commits = all.data.commits;
  if (!commits.length) return <p className="p-4 text-sm text-muted">No commits on this task yet.</p>;
  const shown = commit ? one.data : all.data;
  const whole = sum(all.data.files);
  const row = (on: boolean) => `flex w-full items-center gap-3 px-2 py-1.5 text-left text-sm ${on ? 'bg-selected' : 'hover:bg-hover/30'}`;
  return (
    <div className="flex flex-col gap-4 p-4">
      <TaskCommentBar task={task} />
      <section className="flex flex-col">
        <h3 className="px-2 pb-1 text-xs font-medium text-muted">Commits</h3>
        <button type="button" aria-pressed={!commit} onClick={() => pick(null)} className={`${row(!commit)} rounded-md`}>
          <span className="font-medium text-fg">All changes</span>
          <span className="min-w-0 flex-1 truncate text-muted">
            {count(commits.length, 'commit')} · {count(all.data.files.length, 'file')}
          </span>
          <Lines {...whole} />
        </button>
        {commits.map((c) => (
          <button
            key={c.sha}
            type="button"
            aria-pressed={commit === c.sha}
            onClick={() => pick(c.sha)}
            className={`${row(commit === c.sha)} border-t border-border`}
          >
            <span className="shrink-0 font-mono text-xs text-muted">{c.sha.slice(0, 7)}</span>
            <span className="min-w-0 flex-1 truncate text-fg">{c.subject}</span>
            {c.agent && <Name who={c.agent} className="shrink-0 text-muted" />}
            <span className={`shrink-0 text-xs ${c.landed ? 'text-muted' : 'text-warning'}`}>
              {c.landed ? `on ${c.branch}` : `not on ${c.branch} yet`}
            </span>
            <Lines added={c.added} deleted={c.deleted} />
            <span className="w-14 shrink-0 text-right text-xs text-muted">
              <Ago at={c.at} />
            </span>
          </button>
        ))}
      </section>
      {shown ? <Files key={commit ?? 'all'} task={task} changes={shown} /> : <LinesLoading label="Loading the commit" />}
    </div>
  );
}

/** The files of what is picked, each folded until clicked; past the first ones, "Show N more files". A path the diff has several
 * sections of (commits that do not follow each other) is one file with every section, its lines not numbered. */
function Files({ task, changes }: { task: number; changes: Changes }) {
  const [opened, setOpened] = useState<string[]>([]);
  const [every, setEvery] = useState(false);
  const drafts = useLineDrafts(taskPlace(task));
  // The commit the diff says it is of, not the one picked: while a pick loads, the diff before it is still the one on screen.
  const commenting = { drafts, view: changes.commit ?? 'all', commit: changes.commit ?? undefined };
  const files = every ? changes.files : changes.files.slice(0, FIRST);
  // The diff of the files listed and of those a draft is on, which the check for moved drafts reads.
  const drafted = new Set(drafts.list.filter((c) => c.view === commenting.view).map((c) => c.path));
  const asked = changes.files.filter((f) => files.includes(f) || drafted.has(f.path)).map(({ repo, path }) => ({ repo, path }));
  const read = useRead('task.changes', { task, commit: changes.commit ?? undefined, files: asked });
  // A diff kept from before the files asked for changed lacks the new ones: it is no proof a draft's line is gone.
  const diff = read.isPlaceholderData ? undefined : read.data?.diff;
  const diffs = diff === undefined ? null : new Map(diffFiles(diff).map((f) => [f.path, f]));
  // All of a task's changes grow with each commit: a draft whose line is not there as written any more is marked, and sent on its file.
  useMovedMarked(drafts, commenting.view, diffs && [...diffs.values()]);
  if (read.isError) return <p className="p-4 text-sm text-danger">Not loaded</p>;
  if (!diffs) return <LinesLoading label="Loading the changes" />;
  return (
    <section className="flex flex-col gap-2">
      <h3 className="px-2 text-xs font-medium text-muted">Files</h3>
      <Elsewhere commenting={commenting} paths={files.map((f) => f.path)} />
      {files.map((f) => (
        <File
          key={`${f.repo}/${f.path}`}
          file={diffs.get(f.path) ?? noted(f.path, f.binary ? 'A binary file.' : 'Left out: the diff is too long to show.')}
          commenting={commenting}
          added={f.added}
          deleted={f.deleted}
          open={opened.includes(f.path)}
          setOpen={(o) => setOpened((s) => (o ? [...s, f.path] : s.filter((p) => p !== f.path)))}
        />
      ))}
      {changes.files.length > FIRST && !every && (
        <button type="button" onClick={() => setEvery(true)} className="self-start px-2 text-xs text-muted hover:text-fg">
          Show {count(changes.files.length - FIRST, 'more file')}
        </button>
      )}
    </section>
  );
}
