// A story's numbered done lines: each with its state, the sub-tasks covering it, and what showed it.
import type { TaskDetail } from '@handline/client';
import { Circle, CircleAlert, CircleCheck, FlaskConical, Image, TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import { PicturesViewer } from '#src/chat/MessageImages.tsx';
import { focusIn } from '#src/layout/focus.ts';
import { codeOf, taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';

type Line = NonNullable<TaskDetail['lines']>[number];
type Answer = NonNullable<Line['answer']>;

const MARK = {
  answered: { icon: CircleCheck, tone: 'text-success', word: 'Shown' },
  open: { icon: CircleAlert, tone: 'text-warning', word: 'Open' },
  not_started: { icon: Circle, tone: 'text-muted', word: 'Not started' },
  uncovered: { icon: TriangleAlert, tone: 'text-warning', word: 'No task' },
};

/** A line's state as its mark: uncovered when no sub-task carries it. */
export const markOf = (l: Line) => MARK[l.covered_by.length === 0 ? 'uncovered' : l.state];

/** The lines still open once every sub-task is done, for the story's header. */
export const openLines = (t: TaskDetail) =>
  t.subtasks.some((s) => s.state !== 'done' && s.state !== 'discarded') ? 0 : (t.lines ?? []).filter((l) => l.state === 'open').length;

export function DoneLines({
  lines,
  titles,
  evidence = true,
}: {
  lines: Line[];
  /** The sub-tasks' titles by number. */
  titles: Map<number, string>;
  /** Off before Run: nothing is shown yet. */
  evidence?: boolean;
}) {
  const [picture, setPicture] = useState<Answer | null>(null);
  return (
    <div role="list" className="flex flex-col">
      {lines.map((l) => (
        <LineRow key={l.n} l={l} titles={titles} evidence={evidence} onPicture={setPicture} />
      ))}
      <PicturesViewer
        pictures={picture?.attachment ? [{ id: picture.attachment, name: picture.name }] : []}
        open={picture?.attachment ?? null}
        onClose={() => setPicture(null)}
      />
    </div>
  );
}

function LineRow({
  l,
  titles,
  evidence,
  onPicture,
}: {
  l: Line;
  titles: Map<number, string>;
  evidence: boolean;
  onPicture: (a: Answer) => void;
}) {
  const m = markOf(l);
  return (
    <div role="listitem" className="flex min-h-10 items-center gap-2 border-t border-border py-1.5 text-sm">
      <m.icon size={14} className={`shrink-0 ${m.tone}`} aria-label={m.word}>
        <title>{m.word}</title>
      </m.icon>
      <span className="w-5 shrink-0 text-muted tabular-nums">{l.n}</span>
      <span className="min-w-0 flex-1">{l.text}</span>
      <span className="flex w-52 shrink-0 flex-col items-start">
        {l.covered_by.length === 0 ? (
          <span className={`text-xs ${m.tone}`}>{m.word}</span>
        ) : (
          l.covered_by.map((id) => <SubRef key={id} id={id} title={titles.get(id)} />)
        )}
      </span>
      {evidence && <span className="flex w-40 shrink-0">{l.answer && <Evidence a={l.answer} onPicture={onPicture} />}</span>}
    </div>
  );
}

function SubRef({ id, title }: { id: number; title?: string }) {
  return (
    <button type="button" {...useOpenable(taskOf(id))} className="w-full truncate text-left text-xs hover:underline">
      <span className="text-muted">T{id}</span> {title}
    </button>
  );
}

/** What showed a line, opened in one click: a test at its file in the sub-task's Code, a picture in the viewer. */
function Evidence({ a, onPicture }: { a: Answer; onPicture: (a: Answer) => void }) {
  const test = a.kind === 'test';
  const opens = useOpenable(test ? codeOf(a.task) : taskOf(a.task), {
    focus: () => test && a.file && focusIn('code', String(a.task), a.file),
  });
  const Icon = test ? FlaskConical : Image;
  const props = !test && a.attachment ? { onClick: () => onPicture(a) } : opens;
  return (
    <button
      type="button"
      {...props}
      title={a.file ?? a.name}
      className="flex min-w-0 items-center gap-1 text-xs text-accent hover:underline"
    >
      <Icon size={12} className="shrink-0" />
      <span className="truncate">{a.name}</span>
    </button>
  );
}
