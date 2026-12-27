import type { Methods } from '@handline/client';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { DiffCount } from '#src/ui/DiffCount.tsx';
import { FileDiff } from 'lucide-react';
import { count } from '@handline/app-core/shared';
// A task's code: All changes or one commit, every file in one view (DiffView), each diff read as it nears the screen; in its own tab
// (CodeTab) and a story sub-task's Code tab. Line and file comments wait as the task's drafts and go out once (CommentBar).
import { useRead } from '@handline/app-data';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { ChevronDown } from 'lucide-react';
import { DiffView, REVEAL, type ViewFile } from '#src/changes/DiffView.tsx';
import { useFocused } from '#src/layout/focus.ts';
import type { Commenting } from '#src/changes/DiffRows.tsx';
import { useKept } from '@handline/app-react';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { diffFiles, fileEstimate, noted } from '@handline/app-core/tasks';
import { BarSlot, CommentBar, useTaskSender } from '#src/changes/CommentBar.tsx';
import { Elsewhere, File } from '#src/changes/DiffFile.tsx';
import { placeSent } from '#src/changes/DiffRows.tsx';
import { taskPlace, useLineDrafts, useMovedMarked } from '#src/changes/lineDrafts.ts';
import { useMovedBoxes, useOpenBoxes } from '#src/changes/openBoxes.ts';
import { codeOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { LinesLoading } from '#src/ui/Loading.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';

/** The task's changes as a merge request shows them, "2 files +2 −1", a button that opens its Code tab. */
export function ChangesButton({ task }: { task: number }) {
  const all = useRead('task.changes', { task }).data;
  const open = useOpenable(codeOf(task));
  if (!all)
    return (
      <span aria-busy aria-label="Loading" className="inline-flex h-8 items-center gap-1.5 px-1">
        <FileDiff size={14} className="text-muted" />
        <span className="h-3.5 w-24 animate-pulse rounded-sm bg-border" />
      </span>
    );
  if (!all.commits.length) return null;
  const { added, deleted } = sum(all.files);
  return (
    <button type="button" {...open} className="inline-flex h-8 items-center gap-1.5 rounded-md px-1 text-sm text-fg hover:bg-hover/30">
      <FileDiff size={14} className="text-muted" />
      {count(all.files.length, 'file')}
      <span className="font-medium text-success tabular-nums">+{added}</span>
      <span className="font-medium text-danger tabular-nums">−{deleted}</span>
    </button>
  );
}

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
  const [slot, setSlot] = useState<HTMLDivElement | null>(null);
  // No top fade: the file index and the file headers stick there. The comment bar is under the scroller (BarSlot).
  return (
    <div data-diff-pane className="flex min-h-0 flex-1 flex-col">
      <BarSlot value={slot}>
        <ScrollFade keep={`code:${id}`} fadeTop={false} className="min-h-0 flex-1">
          <TaskCode task={id} />
        </ScrollFade>
      </BarSlot>
      <div ref={setSlot} />
    </div>
  );
}

// A commit a click elsewhere asked the task's Code tab to show: kept for a tab that mounts after it, and told to one already open.
const wanted = new Map<number, string>();
const PICK = 'handline:pick-commit';
export function pickCommit(task: number, sha: string) {
  wanted.set(task, sha);
  setTimeout(() => window.dispatchEvent(new CustomEvent(PICK, { detail: task })));
}

/** The picked commit's files, or all of the task's, as one view with the index beside it (DiffView). */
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
  if (all.isError || !all.data)
    return <LoadFailed what="Changes" retry={all.refetch} error={all.error} busy={all.isFetching} layout="page" className="m-auto" />;
  if (!all.data.commits.length) return <p className="p-4 text-sm text-muted">No commits yet</p>;
  const shown = commit ? one.data : all.data;
  return (
    <div className="flex flex-col gap-3 p-4">
      {shown ? (
        <Files key={commit ?? 'all'} task={task} changes={shown} picker={<CommitPicker all={all.data} commit={commit} pick={pick} />} />
      ) : (
        <LinesLoading label="Loading the commit" />
      )}
    </div>
  );
}

/** All changes or one commit, as a menu above the file index. */
function CommitPicker({ all, commit, pick }: { all: Changes; commit: string | null; pick: (sha: string | null) => void }) {
  const c = all.commits.find((x) => x.sha === commit);
  return (
    <Menu
      trigger={
        <button
          type="button"
          className="flex h-7 items-center gap-1.5 rounded-md border border-border px-2 text-left text-sm hover:bg-hover/30"
        >
          <span className="min-w-0 flex-1 truncate">
            {c ? (
              <>
                <span className="font-mono text-xs text-muted">{c.sha.slice(0, 7)}</span> {c.subject}
              </>
            ) : (
              <>
                <span className="font-medium text-fg">All changes</span>{' '}
                <span className="text-muted">· {count(all.commits.length, 'commit')}</span>
              </>
            )}
          </span>
          <ChevronDown size={14} className="shrink-0 text-muted" />
        </button>
      }
    >
      <MenuItem checked={!commit} onClick={() => pick(null)}>
        All changes <Lines {...sum(all.files)} />
      </MenuItem>
      {all.commits.map((x) => (
        <MenuItem key={x.sha} checked={commit === x.sha} onClick={() => pick(x.sha)}>
          <span className="font-mono text-xs text-muted">{x.sha.slice(0, 7)}</span> {x.subject.slice(0, 60)}{' '}
          {!x.landed && <span className="text-xs text-warning-text">not on {x.branch} yet</span>}
        </MenuItem>
      ))}
    </Menu>
  );
}

/** Every file of what is picked, open until folded; each file's diff is read as it nears the screen. A path the diff has several
 * sections of (commits that do not follow each other) is one file with every section, its lines not numbered. */
function Files({ task, changes, picker }: { task: number; changes: Changes; picker: ReactNode }) {
  const drafts = useLineDrafts(taskPlace(task));
  const boxes = useOpenBoxes(drafts);
  const send = useTaskSender(task);
  // A send's turn is over once a newer commit is on the task; a commit's own diff never changes, so there it is never over.
  const ended = (sentAt: number) => !changes.commit && changes.commits.some((c) => Date.parse(c.at) > sentAt);
  // The commit the diff says it is of, not the one picked: while a pick loads, the diff before it is still the one on screen.
  const commenting = { drafts, boxes, view: changes.commit ?? 'all', commit: changes.commit ?? undefined, send, ended };
  const [shut, setShut] = useKept<string[]>(`shut:${task}:${commenting.view}`, []);
  // A file asked for from elsewhere (a story's done line shown by a test in it) comes to the top, opened.
  const box = useRef<HTMLDivElement>(null);
  const show = (file: string) => {
    setShut((s) => s.filter((p) => p !== file));
    box.current?.querySelector('[data-diff-view]')?.dispatchEvent(new CustomEvent(REVEAL, { detail: file }));
  };
  useFocused({ kind: 'code', scope: String(task), ready: changes.files.length > 0, show });
  // The diff of the files a draft is on, which the check for moved drafts reads.
  const drafted = new Set(
    [...drafts.list, ...drafts.sent, ...boxes.list(commenting.view).map((b) => b.on)]
      .filter((c) => c.view === commenting.view)
      .map((c) => c.path),
  );
  const asked = changes.files.filter((f) => drafted.has(f.path)).map(({ repo, path }) => ({ repo, path }));
  const read = useRead('task.changes', { task, commit: changes.commit ?? undefined, files: asked }, { enabled: asked.length > 0 });
  const diff = read.isPlaceholderData ? undefined : read.data?.diff;
  // All of a task's changes grow with each commit: a draft whose line is not there as written any more is marked, and sent on its file.
  const readFiles = diff === undefined ? null : diffFiles(diff);
  useMovedMarked(drafts, commenting.view, readFiles);
  useMovedBoxes(boxes, commenting.view, readFiles);
  const placed = new Map(
    readFiles
      ? [...drafted].flatMap((p) => {
          const listed = changes.files.some((f) => f.path === p);
          return [...placeSent(commenting, p, listed ? readFiles.find((f) => f.path === p) : undefined)];
        })
      : [],
  );
  const files: ViewFile[] = changes.files.map((f) => ({
    key: `${f.repo}/${f.path}`,
    path: f.path,
    added: f.added,
    deleted: f.deleted,
    comments: drafts.list.filter((c) => c.path === f.path && c.view === commenting.view).length,
  }));
  return (
    <div ref={box} data-diff-pane className="contents">
      <Elsewhere commenting={commenting} paths={changes.files.map((f) => f.path)} />
      <DiffView
        files={files}
        picker={picker}
        render={(i) => {
          const f = changes.files[i];
          return (
            <LazyFile
              task={task}
              f={f}
              commenting={commenting}
              open={!shut.includes(f.path)}
              setOpen={(o) => setShut((s) => [...s.filter((p) => p !== f.path), ...(o ? [] : [f.path])])}
            />
          );
        }}
      />
      <CommentBar commenting={commenting} paths={changes.files.map((f) => f.path)} placed={placed} />
    </div>
  );
}

/** One file, its diff read when it is drawn: until it comes, a box of about its height. */
function LazyFile({
  task,
  f,
  commenting,
  open,
  setOpen,
}: {
  task: number;
  f: Changes['files'][number];
  commenting: Commenting;
  open: boolean;
  setOpen: (o: boolean) => void;
}) {
  const read = useRead(
    'task.changes',
    { task, commit: commenting.commit, files: [{ repo: f.repo, path: f.path }] },
    { enabled: open && !f.binary },
  );
  const loaded = !read.isPlaceholderData && read.data;
  const file = f.binary
    ? noted(f.path, 'Binary file')
    : loaded
      ? (diffFiles(loaded.diff).find((d) => d.path === f.path) ?? noted(f.path, 'Left out · too long'))
      : null;
  if (open && !file)
    return (
      <section className="rounded-md border border-border" style={{ height: fileEstimate(f.added + f.deleted) }}>
        <div className="flex h-9 items-center gap-2 rounded-t-md bg-surface px-3 text-sm">
          <span className="min-w-0 flex-1 truncate font-mono text-fg">{f.path}</span>
          <DiffCount added={f.added} deleted={f.deleted} />
        </div>
        <p className="px-3 py-2 text-xs text-muted">{read.isError ? 'Did not load' : 'Loading…'}</p>
      </section>
    );
  const section = loaded && loaded.sections.find((x) => x.repo === f.repo && x.path === f.path);
  const source = section ? { task, repo: f.repo, commit: section.commit, path: f.path } : undefined;
  return (
    <File
      file={file ?? noted(f.path, '')}
      commenting={commenting}
      added={f.added}
      deleted={f.deleted}
      open={open}
      setOpen={setOpen}
      source={source}
    />
  );
}
