// What a prompt change does to a text, to read as text: an edited line once with its words marked, the lines that stay folded between.
import { textChange } from '@handline/app-core/requests';
import { ChevronDown } from 'lucide-react';
import { useState } from 'react';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { Unfold } from '#src/ui/Grow.tsx';

const MARK = { add: 'rounded-sm bg-success/25 text-fg', del: 'rounded-sm bg-danger/15 text-danger line-through' } as const;

type Block = ReturnType<typeof textChange>['blocks'][number];

/** `before` missing: what the text replaced is not known, so the new one is drawn plain: folded once decided, open while it `waits`. */
export function TextChange({ before, after, waits }: { before?: string; after: string; waits: boolean }) {
  const [all, setAll] = useState(false);
  const keep = useKeepPlace(all);
  if (before === undefined) return <Fold lines={after.split('\n')} shown={waits} />;
  const { blocks, first } = textChange(before, after);
  const rest = first ? blocks.slice(first.length) : [];
  return (
    <div className="flex flex-col divide-y divide-border">
      {(first ?? blocks).map(draw)}
      {first && (
        <div>
          <Unfold open={all} className="flex flex-col divide-y divide-border">
            {rest.map(draw)}
          </Unfold>
          <button
            type="button"
            aria-expanded={all}
            {...keep}
            onClick={() => setAll(!all)}
            className={`flex min-h-8 w-full items-center gap-1 text-xs text-muted hover:text-fg ${all ? 'border-t border-border' : ''}`}
          >
            <ChevronDown size={14} className={all ? 'rotate-180' : ''} />
            {all ? 'Show less' : 'Show all'}
          </button>
        </div>
      )}
    </div>
  );
}

const draw = (b: Block, k: number) =>
  'same' in b ? (
    <Fold key={k} lines={b.same} unchanged />
  ) : (
    <p key={k} className="py-2 leading-6 wrap-anywhere whitespace-pre-wrap text-fg">
      {b.line.map((part, i) =>
        part.mark === 'add' ? (
          <ins key={i} className={`no-underline ${MARK.add}`}>
            {part.text}
          </ins>
        ) : part.mark === 'del' ? (
          <del key={i} className={MARK.del}>
            {part.text}
          </del>
        ) : (
          part.text
        ),
      )}
    </p>
  );

function Fold({ lines, unchanged = false, shown = false }: { lines: string[]; unchanged?: boolean; shown?: boolean }) {
  const [open, setOpen] = useState(shown);
  const keep = useKeepPlace(open);
  return (
    <div>
      <button
        type="button"
        aria-expanded={open}
        {...keep}
        onClick={() => setOpen(!open)}
        className="flex min-h-8 w-full items-center gap-1 text-xs text-muted hover:text-fg"
      >
        <ChevronDown size={14} className={open ? 'rotate-180' : ''} />
        {lines.length} {unchanged && 'unchanged '}
        {lines.length === 1 ? 'line' : 'lines'}
      </button>
      <Unfold open={open} className="pb-2 leading-6 wrap-anywhere whitespace-pre-wrap text-muted">
        {lines.join('\n')}
      </Unfold>
    </div>
  );
}
