// One file of a diff: its path and line counts on a header that folds it, its lines under it (DiffRows), and the comments written on it.
// The header carries the + for a comment on the whole file, which is the only kind a file takes where its line numbers do not hold.
import { DiffCount } from '#src/ui/DiffCount.tsx';
import { commentCount, lineNumbersHold, type DiffFile } from '@handline/app-core/tasks';
import { ChevronDown, ChevronRight, MessageSquarePlus } from 'lucide-react';
import { Draft, Sent, Writing } from '#src/changes/CommentNotes.tsx';
import { boxHint, placeSent, Rows, rowUnder, type Commenting, type Picked } from '#src/changes/DiffRows.tsx';
import { boxOn, pickedOf } from '#src/changes/openBoxes.ts';
import type { LineSource } from '#src/changes/UnchangedLines.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';

const STATUS: Partial<Record<DiffFile['status'], { word: string; tone: string }>> = {
  added: { word: 'New', tone: 'text-success' },
  deleted: { word: 'Deleted', tone: 'text-danger' },
};

/** What happened to the file as a whole, beside its path; nothing for a file only edited. */
function Status({ file }: { file: DiffFile }) {
  const said = file.status === 'renamed' ? { word: `Renamed from ${file.oldPath ?? ''}`, tone: 'text-muted' } : STATUS[file.status];
  return (
    <>
      {said && (
        <span title={said.word} className={`max-w-64 shrink-0 truncate rounded-sm border border-border px-1.5 text-xs ${said.tone}`}>
          {said.word}
        </span>
      )}
      {file.binary && <span className="shrink-0 rounded-sm border border-border px-1.5 text-xs text-muted">Binary</span>}
    </>
  );
}

/** Why a file's lines carry no numbers, said where its first line would be. */
function unnumbered(file: DiffFile): string {
  if (file.combined) return 'Merged changes · whole-file comments';
  if (file.sections > 1) return 'Several commits · whole-file comments';
  return 'Changes cut off · whole-file comments';
}

/** The place's drafts, and the boxes open in this diff, on files that are not among `paths`, the files drawn: another commit's, or a file that left the diff. Listed
 *  with their path, so every draft the bar counts can be read, changed and removed. */
export function Elsewhere({ commenting, paths }: { commenting: Commenting; paths: string[] }) {
  const rest = commenting.drafts.list.filter((c) => !paths.includes(c.path));
  const writing = commenting.boxes.list(commenting.view).filter((b) => !paths.includes(b.on.path));
  if (!rest.length && !writing.length) return null;
  return (
    <section className="flex flex-col rounded-md border border-border py-1">
      <h3 className="px-3 pt-1 text-xs text-muted">On files not shown here</h3>
      {rest.map((c) => (
        <Draft key={c.id} c={c} commenting={commenting} path />
      ))}
      {writing.map((b) => (
        <Writing key={b.on.id} box={b} hint={`Comment on ${b.on.path}`} commenting={commenting} />
      ))}
    </section>
  );
}

export function File({
  file,
  added,
  deleted,
  open,
  setOpen,
  commenting,
  source,
}: {
  file: DiffFile;
  added?: number;
  deleted?: number;
  open: boolean;
  setOpen: (open: boolean) => void;
  /** With it, the file's lines take comments; without, it is only read. */
  commenting?: Commenting;
  /** Where the file's unchanged lines can be read from, to open the ones a hunk header hides. */
  source?: LineSource;
}) {
  const writing = commenting?.boxes.list(commenting.view).find((b) => b.on.path === file.path);
  const picked = writing ? pickedOf(file, writing) : null;
  const lines = lineNumbersHold(file);
  const mine = commenting?.drafts.list.filter((c) => c.path === file.path) ?? [];
  const loose = mine.filter((c) => rowUnder({ file, lines, view: commenting!.view, c }) < 0);
  const setPicked = (p: Picked) => {
    const box = commenting && boxOn(file, p, commenting);
    if (box) commenting.boxes.open(box);
  };
  const sent = commenting ? placeSent(commenting, file.path, file) : new Map();
  const looseSent = commenting?.drafts.sent.filter((c) => sent.get(c.id)?.row === -1) ?? [];
  const hint = writing?.rows && picked === 'file' ? 'Comment' : picked && boxHint(file, picked);
  const box = writing && commenting && <Writing box={writing} hint={hint || 'Comment'} commenting={commenting} />;
  const commentOnFile = () => {
    setOpen(true);
    setPicked('file');
  };
  return (
    <section data-path={file.path} className="rounded-md border border-border">
      {/* Stays at the top while the file's lines scroll under it. */}
      <div
        className={`sticky z-10 flex items-center bg-surface pr-1 ${open ? 'rounded-t-md border-b border-border' : 'rounded-md'}`}
        style={{ top: 'var(--diff-sticky, 0px)' }}
      >
        <button
          type="button"
          onClick={() => setOpen(!open)}
          className="flex min-w-0 flex-1 items-center gap-2 px-3 py-1.5 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-accent"
        >
          {open ? <ChevronDown size={14} className="text-muted" /> : <ChevronRight size={14} className="text-muted" />}
          <span className="flex min-w-0 flex-1 font-mono text-fg" title={file.path}>
            <span className="truncate">{file.path.slice(0, file.path.lastIndexOf('/') + 1)}</span>
            <span className="shrink-0">{file.path.slice(file.path.lastIndexOf('/') + 1)}</span>
          </span>
          <Status file={file} />
          {!open && mine.length > 0 && <span className="shrink-0 text-xs text-accent">{commentCount(mine.length)}</span>}
          <DiffCount added={added} deleted={deleted} />
        </button>
        {commenting && (
          <IconButton label="Comment on this file" onClick={commentOnFile}>
            <MessageSquarePlus size={14} />
          </IconButton>
        )}
      </div>
      {open && (
        <pre className="@container scrollbar-auto overflow-x-auto rounded-b-md font-mono text-xs leading-5">
          {commenting && !lines && <p className="px-3 py-1 font-sans text-xs whitespace-normal text-muted">{unnumbered(file)}</p>}
          {loose.map((c) => (
            <Draft key={c.id} c={c} commenting={commenting!} />
          ))}
          {looseSent.map((c) => (
            <Sent key={c.id} c={c} outcome={sent.get(c.id)!.outcome} drafts={commenting!.drafts} />
          ))}
          {picked === 'file' && box}
          <Rows
            file={file}
            lines={lines}
            commenting={commenting}
            picked={picked}
            setPicked={setPicked}
            box={box}
            sent={sent}
            source={source}
          />
        </pre>
      )}
    </section>
  );
}
