// What a diff draws among its lines for a comment: the box one is written in, a draft kept, and one sent with what became of its lines.
import { lineLabel, type LineComment } from '@handline/app-core/tasks';
import type { SentOutcome } from '#src/changes/sentComments.ts';
import { Check, Plus, X } from 'lucide-react';
import { useEffect, useRef, type KeyboardEvent } from 'react';
import type { Commenting } from '#src/changes/DiffRows.tsx';
import type { LineDrafts } from '#src/changes/lineDrafts.ts';
import { sendAll, type Active, type NewBox } from '#src/changes/openBoxes.ts';
import { Button } from '#src/ui/Button.tsx';

/** A block among the lines that is not code: a comment, its box, a note. It is as wide as the scroll area, not as its longest line, and
 *  stays in view when the code is scrolled sideways (the lines are as wide as the longest one, so their colour runs the whole row). */
export const ACROSS = 'diff-across font-sans text-sm whitespace-normal';

/** The box a comment is written in, as tall as its lines. Enter keeps it as a draft (Add), Cmd- or Ctrl-Enter adds it and
 *  sends everything pending, Shift-Enter starts a new line, Escape drops it. */
function Box({
  box,
  write,
  hint,
  onKeep,
  onDrop,
  onSendAll,
}: {
  box: { text: string; active: Active };
  write: (to: { text: string; active: Active }) => void;
  hint: string;
  onKeep: () => void;
  onDrop: () => void;
  onSendAll: () => void;
}) {
  const { text, active } = box;
  // Focused after the press that opened it is over: a press on the selection's Comment would take the focus back. Drawn again (its
  // line moved, its file scrolled back), it takes the focus it had without moving the view, unless the person types elsewhere by now.
  const field = useRef<HTMLTextAreaElement>(null);
  useEffect(() => {
    if (!active) return;
    const f = requestAnimationFrame(() => {
      const el = field.current;
      if (!el || document.activeElement?.matches('input, textarea, [contenteditable="true"]')) return;
      el.focus({ preventScroll: active === 'held' });
      el.setSelectionRange(el.value.length, el.value.length);
    });
    return () => cancelAnimationFrame(f);
  }, [active]);
  const empty = !text.trim();
  const onKey = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.nativeEvent.isComposing) return;
    if (e.key === 'Escape') onDrop();
    else if (e.key !== 'Enter' || e.shiftKey) return;
    else if (empty) return e.preventDefault();
    else if (e.metaKey || e.ctrlKey) onSendAll();
    else onKeep();
    e.preventDefault();
  };
  return (
    <div className={`${ACROSS} px-3 py-1.5`}>
      <div className="flex flex-col gap-1.5 rounded-md border border-accent bg-bg p-2">
        <textarea
          ref={field}
          rows={1}
          value={text}
          placeholder={hint}
          aria-label={hint}
          onFocus={() => write({ text, active: 'held' })}
          onBlur={() => write({ text, active: false })}
          onChange={(e) => write({ text: e.target.value, active: 'held' })}
          onKeyDown={onKey}
          className="max-h-60 min-h-6 resize-none bg-transparent px-1 text-fg outline-none [field-sizing:content] placeholder:text-muted"
        />
        <div className="flex justify-end">
          <Button size="sm" variant="primary" icon={<Plus />} disabled={empty} onClick={onKeep}>
            Add
          </Button>
        </div>
      </div>
    </div>
  );
}

/** A comment kept as a draft: an accent line at its left, its words (a press edits them), and a way to drop it. Its lines are named
 *  only where they are not under it: it moved, or `path` lists it away from its file. */
export function Draft({ c, commenting, path }: { c: LineComment; commenting: Commenting; path?: boolean }) {
  const { boxes, drafts } = commenting;
  const edited = boxes.edited(c.id);
  if (edited)
    return (
      <div data-draft={c.id}>
        <Box
          box={edited}
          write={(to) => boxes.edit(c.id, to)}
          hint="Comment"
          onKeep={() => boxes.keepEdit(c.id)}
          onDrop={() => boxes.dropEdit(c.id)}
          onSendAll={() => sendAll(commenting)}
        />
      </div>
    );
  return (
    <div className={ACROSS} data-draft={c.id}>
      <div className="mx-3 my-1 flex items-start gap-2 border-l-2 border-accent bg-surface py-1.5 pr-2 pl-3">
        {(path || c.moved) && (
          <span className="mt-0.5 max-w-full shrink-0 truncate text-xs text-muted tabular-nums">
            {path && `${c.path} · `}
            {lineLabel(c)}
          </span>
        )}
        <button
          type="button"
          title="Edit"
          onClick={() => boxes.edit(c.id, { text: c.text, active: 'opened' })}
          className="min-w-0 flex-1 text-left break-words whitespace-pre-wrap text-fg"
        >
          {c.text}
        </button>
        <button
          type="button"
          aria-label="Remove comment"
          title="Remove comment"
          onClick={() => drafts.drop([c.id])}
          className="mt-0.5 shrink-0 rounded-sm text-muted hover:text-fg"
        >
          <X size={14} />
        </button>
      </div>
    </div>
  );
}

const LOOK: Record<SentOutcome, { line: string; tag: string; word: string }> = {
  sent: { line: 'border-border', tag: 'text-muted', word: 'Sent' },
  changed: { line: 'border-success', tag: 'text-success', word: 'Changed' },
  unchanged: { line: 'border-warning', tag: 'text-warning-text', word: 'Not changed' },
};

/** A sent comment under its lines: its words, grey, and what became of the lines. One not changed opens again as a draft on a press. */
export function Sent({ c, outcome, drafts }: { c: LineComment; outcome: SentOutcome; drafts: LineDrafts }) {
  const look = LOOK[outcome];
  const again = outcome === 'unchanged';
  const body = (
    <>
      <span className="min-w-0 flex-1 text-left break-words whitespace-pre-wrap text-muted">{c.text}</span>
      <span className={`flex shrink-0 items-center gap-1 text-xs ${look.tag}`}>
        {outcome === 'changed' && <Check size={12} />}
        {look.word}
      </span>
    </>
  );
  const row = `mx-3 my-1 flex items-start gap-2 border-l-2 ${look.line} bg-surface py-1.5 pr-2 pl-3`;
  return (
    <div className={`${ACROSS} flex flex-col`} data-draft={c.id}>
      {again ? (
        <button type="button" title="Write again" onClick={() => drafts.redraft(c.id)} className={`${row} self-stretch`}>
          {body}
        </button>
      ) : (
        <div className={row}>{body}</div>
      )}
    </div>
  );
}

/** The box of a new comment. */
export function Writing({ box, hint, commenting }: { box: NewBox; hint: string; commenting: Commenting }) {
  const { boxes } = commenting;
  return (
    <Box
      box={box}
      write={(to) => boxes.write(box.on.id, to)}
      hint={hint}
      onKeep={() => boxes.keep(box)}
      onDrop={() => boxes.drop(box.on.id)}
      onSendAll={() => sendAll(commenting)}
    />
  );
}
