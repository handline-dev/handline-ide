// The lines of one file's diff and the comments on them: a + between number and code (always shown on touch or narrow, else on hover)
// opens a box under the line, Shift-click or a drag on the numbers takes a range, and code selected with the mouse offers Comment on
// the lines it touches. Drafts and sent comments are drawn under their lines.
import {
  anchorOf,
  escapeHtml,
  lineLabel,
  markHtml,
  placedRow,
  rowRef,
  wordSpans,
  type DiffFile,
  type DiffRow,
  type LineComment,
} from '@handline/app-core/tasks';
import { sentPlace, type SentPlace } from '#src/changes/sentComments.ts';
import { MessageSquare, Plus } from 'lucide-react';
import { useMemo, useRef, useState, type PointerEvent as ReactPointerEvent, type ReactNode } from 'react';
import { Draft, Sent } from '#src/changes/CommentNotes.tsx';
import type { LineDrafts } from '#src/changes/lineDrafts.ts';
import type { OpenBoxes } from '#src/changes/openBoxes.ts';
import type { GapParts } from '#src/changes/UnchangedLines.tsx';
import { hiddenAbove, TrailingLines, UnchangedLines, type LineSource } from '#src/changes/UnchangedLines.tsx';
import { Quotable } from '#src/ui/Quotable.tsx';
import { CodeHtml, langOf, lineHtml } from '#src/ui/code.tsx';

/** Where a comment is being written: the rows `a` to `b` of the file, or the file as a whole. */
export type Picked = { a: number; b: number } | 'file';

/** How a place's comments are sent: the bar's button word, whether a send is on its way, who takes them and whether they are at it. */
export interface Sender {
  label: string;
  busy: boolean;
  send: (comments: LineComment[]) => void;
  who: string;
  working: boolean;
}

/** The drafts of the place a diff belongs to, and which of its diffs is shown (LineComment.view, LineComment.commit). */
export interface Commenting {
  drafts: LineDrafts;
  boxes: OpenBoxes;
  view: string;
  commit?: string;
  send?: Sender | null;
  /** Whether the agent's turn that took comments sent at this time (ms) is over: on a task, a newer commit is on it. */
  ended?: (sentAt: number) => boolean;
}

/** What became of each sent comment of the diff shown, in `file`; a file that left the diff is `undefined`. */
export function placeSent(commenting: Commenting, path: string, file: DiffFile | undefined): Map<string, SentPlace> {
  const out = new Map<string, SentPlace>();
  for (const c of commenting.drafts.sent)
    if (c.path === path && c.view === commenting.view)
      out.set(c.id, sentPlace(c, file, { ended: commenting.ended?.(c.sent ?? 0) ?? false }));
  return out;
}

const TONE: Record<DiffRow['kind'], string> = {
  hunk: 'bg-surface text-muted',
  add: 'bg-success/10 text-fg',
  del: 'bg-danger/10 text-fg',
  ctx: 'text-fg',
  meta: 'text-muted',
};
const SIGN: Partial<Record<DiffRow['kind'], string>> = { add: '+', del: '-', ctx: ' ' };
/** The words of an edited line that changed, a shade stronger than the line. */
const WORD: Partial<Record<DiffRow['kind'], string>> = {
  add: 'rounded-sm bg-success/25 text-inherit',
  del: 'rounded-sm bg-danger/25 text-inherit',
};
const GUTTER = 'mr-3 inline-block w-12 bg-bg pr-2 text-right text-muted tabular-nums select-none';

/** A line's number; where lines can be commented on it is the button that starts one, with the + beside it. */
function Gutter({ row, at, onPick, onDown }: { row: DiffRow; at: number; onPick?: (i: number, more: boolean) => void; onDown?: Down }) {
  const no = row.kind === 'del' ? row.oldNo : row.newNo;
  if (!onPick || !rowRef(row)) return <span className={GUTTER}>{no ?? ''}</span>;
  return (
    <button
      type="button"
      aria-label={`Comment on line ${no}`}
      title="Comment · Shift-click or drag: lines"
      onClick={(e) => onPick(at, e.shiftKey)}
      onPointerDown={(e) => onDown?.(at, e)}
      className={`${GUTTER} relative cursor-pointer align-top outline-none hover:text-accent focus-visible:text-accent`}
    >
      {no}
      <span className="absolute top-0.5 -right-2.5 grid size-4 place-items-center rounded-sm bg-accent text-accent-fg opacity-0 group-hover/row:opacity-100 group-focus-within/row:opacity-100">
        <Plus size={12} strokeWidth={3} />
      </span>
    </button>
  );
}

type Down = (i: number, e: ReactPointerEvent) => void;

/** The row a draft is drawn under in the diff shown; -1 when it is not on a line of this one (a comment on the file, one written on
 *  another of the place's diffs, one whose line moved or reads otherwise now), and it is listed above the rows. */
export const rowUnder = ({ file, lines, view, c }: { file: DiffFile; lines: boolean; view: string; c: LineComment }): number => {
  const here = c.path === file.path && c.view === view;
  return lines && !c.moved && here && c.at ? placedRow(file.rows, c.at) : -1;
};

/** The rows `a` to `b` are taken while the mouse, pressed on row `from`'s number, moves over other rows of `box`. `during` is told
 *  while it lasts: the box that opens under the last row waits for the release, or it would push the rows from under the mouse. */
function useDragRange(box: React.RefObject<HTMLElement | null>, take: (p: Picked) => void, during: (on: boolean) => void): Down {
  return (from, e) => {
    window.getSelection()?.removeAllRanges(); // a press on a number is not the code's selection, which would offer Comment again
    if (e.pointerType !== 'mouse' || e.button !== 0 || e.shiftKey) return;
    e.preventDefault(); // no text is selected by the drag; the click that ends it still comes
    if (document.activeElement instanceof HTMLElement) document.activeElement.blur(); // which the prevented press leaves: the box takes it
    let moved = false;
    const move = (m: PointerEvent) => {
      const el = document.elementFromPoint(m.clientX, m.clientY)?.closest('[data-row]');
      if (!el || !box.current?.contains(el)) return;
      const to = Number(el.getAttribute('data-row'));
      if (to === from && !moved) return;
      if (!moved) during(true);
      moved = true;
      take({ a: from, b: to });
    };
    const up = () => {
      removeEventListener('pointermove', move);
      removeEventListener('pointerup', up);
      during(false);
    };
    addEventListener('pointermove', move);
    addEventListener('pointerup', up);
  };
}

/** The file's rows. `lines`: its numbers hold, so each numbered line can take a comment; without it the rows are shown bare. */
export function Rows({
  file,
  lines,
  commenting,
  picked,
  setPicked,
  box,
  sent,
  source,
}: {
  file: DiffFile;
  lines: boolean;
  commenting?: Commenting;
  picked: Picked | null;
  setPicked: (p: Picked) => void;
  /** The box a comment is typed in, drawn under the last picked row. */
  box: ReactNode;
  /** Where each sent comment of this file is drawn, and what became of its lines. */
  sent: Map<string, SentPlace>;
  /** Where the file's unchanged lines are read from, to open the ones a hunk header hides. */
  source?: LineSource;
}) {
  // Coloured once per file, not on each drag move or keystroke; in an edited line the words that changed are marked over the colours.
  const coloured = useMemo(() => {
    const lang = langOf(file.path);
    const words = wordSpans(file.rows);
    return file.rows.map((r, i) => {
      if (!SIGN[r.kind]) return null;
      const html = lineHtml(r.text, lang);
      const spans = words[i];
      return spans?.length ? markHtml(html ?? escapeHtml(r.text), spans, WORD[r.kind] ?? '') : html;
    });
  }, [file]);
  const area = useRef<HTMLDivElement>(null);
  // The last line of the new file the diff shows: what follows it is read from the file, when it goes on.
  const lastLine = file.rows.filter((r) => r.newNo !== undefined).at(-1)?.newNo ?? 0;
  const [dragging, setDragging] = useState(false);
  const onDown = useDragRange(area, setPicked, setDragging);
  const range = picked && picked !== 'file' ? [Math.min(picked.a, picked.b), Math.max(picked.a, picked.b)] : null;
  const onPick = (i: number, more: boolean) => setPicked(more && picked && picked !== 'file' ? { a: picked.a, b: i } : { a: i, b: i });
  const under = new Map<number, LineComment[]>();
  for (const c of commenting?.drafts.list ?? []) {
    const at = rowUnder({ file, lines, view: commenting!.view, c });
    if (at >= 0) under.set(at, [...(under.get(at) ?? []), c]);
  }
  const sentUnder = new Map<number, LineComment[]>();
  for (const c of commenting?.drafts.sent ?? []) {
    const at = sent.get(c.id)?.row ?? -1;
    if (at >= 0) sentUnder.set(at, [...(sentUnder.get(at) ?? []), c]);
  }
  // Code selected with the mouse: the whole lines it touches.
  const rowAt = (n: Node) => Number((n instanceof Element ? n : n.parentElement)?.closest('[data-row]')?.getAttribute('data-row') ?? NaN);
  const commentOnSelection = (r: Range) => {
    const a = rowAt(r.startContainer);
    const b = rowAt(r.endContainer);
    if (Number.isFinite(a) && Number.isFinite(b) && anchorOf(file.rows, a, b)) setPicked({ a, b });
  };
  return (
    <Quotable on={!!commenting && lines} label="Comment" icon={<MessageSquare size={12} />} onQuote={(_, r) => commentOnSelection(r)}>
      <div ref={area} className="w-max min-w-full">
        {file.rows.map((row, i) => (
          <div key={i}>
            {/* The line's text is the row's own, not an element of its own: a long line then scrolls sideways without a box wider than the window. */}
            {(() => {
              const hidden = source && lines ? hiddenAbove(file.rows, i) : null;
              const line = (parts?: GapParts) => (
                <div
                  hidden={parts?.gone}
                  data-row={i}
                  data-no={row.kind === 'del' ? undefined : (row.newNo ?? undefined)}
                  className={`group/row pr-3 whitespace-pre ${lines ? '' : 'pl-3'} ${range && i >= range[0] && i <= range[1] && rowRef(row) ? 'bg-accent/20 text-fg' : TONE[row.kind]}`}
                >
                  {parts ? (
                    <span className={GUTTER}>{parts.gutter}</span>
                  ) : (
                    lines && <Gutter row={row} at={i} onPick={commenting && onPick} onDown={commenting && onDown} />
                  )}
                  {parts?.aside}
                  {SIGN[row.kind] ?? ''}
                  <CodeHtml html={coloured[i]} text={row.text || ' '} />
                </div>
              );
              return hidden ? (
                <UnchangedLines source={source!} from={hidden.from} to={hidden.to}>
                  {(parts) => line(parts)}
                </UnchangedLines>
              ) : (
                line()
              );
            })()}
            {under.get(i)?.map((c) => (
              <Draft key={c.id} c={c} commenting={commenting!} />
            ))}
            {sentUnder.get(i)?.map((c) => (
              <Sent key={c.id} c={c} outcome={sent.get(c.id)!.outcome} drafts={commenting!.drafts} />
            ))}
            {range?.[1] === i && !dragging && box}
          </div>
        ))}
        {source && lines && lastLine > 0 && (
          <TrailingLines source={source} after={lastLine} rowClass={`group/row pr-3 whitespace-pre ${TONE.hunk}`} />
        )}
      </div>
    </Quotable>
  );
}

/** The words that say which lines a box is for: `Comment on line 42`, `Comment on lines 40-42`. */
export function boxHint(file: DiffFile, picked: Picked): string {
  if (picked === 'file') return 'Comment on this file';
  const label = lineLabel(anchorOf(file.rows, picked.a, picked.b) ?? {});
  return label === 'File' ? 'Comment' : `Comment on ${/^\d+$|^old \d+$/.test(label) ? 'line' : 'lines'} ${label}`;
}
