// A draft's row in the Run window: its state, and the two things a person may do to it before Run: skip it, or ask its opener to change it.
import { Linked } from '#src/ui/Markdown.tsx';
import { useAskChange, useNameOf } from '@handline/app-data';
import { isChanging, startsAfter } from '@handline/app-core/tasks';
import type { Task } from '@handline/client';
import { useKept } from '@handline/app-react';
import { CircleMinus, Pencil, Send, X } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { FaceName } from '#src/ui/Face.tsx';
import { Input } from '#src/ui/Field.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { sayRefusal } from '#src/ui/refusal.tsx';

export type RowState = { skipped: boolean; leftBehind: number[]; skip: () => void };

/** The word at the row's right: what it does in this run. */
function Status({ d, open, state }: { d: Task; open: Set<number>; state: RowState }) {
  const after = startsAfter(d, open);
  if (state.skipped)
    return (
      <button type="button" className="text-accent hover:underline" onClick={state.skip}>
        Undo
      </button>
    );
  if (isChanging(d)) return <span className="italic text-muted">Changing</span>;
  if (state.leftBehind.length) return <span className="text-warning">waits T{state.leftBehind[0]}</span>;
  if (!after.length) return <span className="text-success">Now</span>;
  return (
    <span className="text-muted">
      after <Linked text={`T${after[0]}`} />
      {after.length > 1 && ` +${after.length - 1}`}
    </span>
  );
}

export function DraftRow({ d, open, state }: { d: Task; open: Set<number>; state: RowState }) {
  const [asking, setAsking] = useState(false);
  const out = state.skipped || isChanging(d);
  return (
    <li className="group border-b border-border last:border-b-0">
      <div className="flex items-center gap-3 py-2">
        <span className="w-14 shrink-0 text-muted tabular-nums">T{d.id}</span>
        <span className={`min-w-0 flex-1 ${out ? 'text-muted line-through' : ''}`}>{d.title}</span>
        <FaceName who={d.to} className="w-36 shrink-0" />
        <span className="w-28 shrink-0 text-right">
          <Status d={d} open={open} state={state} />
        </span>
        {/* The slot is always there, so the row does not shift when the buttons show. */}
        <span className="flex w-16 shrink-0 justify-end gap-1 opacity-0 focus-within:opacity-100 group-hover:opacity-100">
          {!out && (
            <>
              <IconButton label="Skip" onClick={state.skip}>
                <CircleMinus size={16} />
              </IconButton>
              <IconButton label="Ask to change" onClick={() => setAsking(true)}>
                <Pencil size={16} />
              </IconButton>
            </>
          )}
        </span>
      </div>
      {asking && <AskChange d={d} close={() => setAsking(false)} />}
    </li>
  );
}

function AskChange({ d, close }: { d: Task; close: () => void }) {
  const nameOf = useNameOf();
  const { ask, pending } = useAskChange({ sayRefused: sayRefusal });
  const [note, setNote, dropNote] = useKept(`change-note:${d.id}`, '');
  const send = (e: FormEvent) => {
    e.preventDefault();
    if (note.trim())
      ask(d, note.trim()).then(
        () => {
          dropNote();
          close();
        },
        () => {}, // said by the write; the note stays
      );
  };
  return (
    <form className="flex items-center gap-2 pb-2 pl-14" onSubmit={send}>
      <Input autoFocus value={note} placeholder={`Change T${d.id} · to ${nameOf(d.from)}`} onChange={(e) => setNote(e.target.value)} />
      <Button type="submit" variant="primary" icon={<Send />} busy={pending} disabled={!note.trim()}>
        Send
      </Button>
      <IconButton label="Cancel" onClick={close}>
        <X size={16} />
      </IconButton>
    </form>
  );
}
