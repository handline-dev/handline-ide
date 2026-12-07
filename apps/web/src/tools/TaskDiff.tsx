import { textDiff, type TextLine } from '@handline/app-core/shared';
import { useNameOf } from '@handline/app-data';
import { useState } from 'react';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { ago } from '#src/format/time.ts';

/** One version of a text: its words in full, when it was written and by whom. */
export interface Version {
  text: string;
  at: string;
  by: string;
}

const MARK = { same: ' ', del: '-', add: '+' } as const;
const TONE = { same: 'text-fg', del: 'bg-danger/10 text-danger', add: 'bg-success/10 text-success' } as const;

/** The words of an edited line that changed, a shade stronger than the line. */
const WORD = { same: '', del: 'rounded-sm bg-danger/20', add: 'rounded-sm bg-success/20' } as const;

/** A line's text with the words that changed marked. */
function Words({ line }: { line: TextLine }) {
  if (!line.spans?.length) return line.text || ' ';
  let at = 0;
  const parts = line.spans.flatMap(([from, to], k) => {
    const before = line.text.slice(at, from);
    at = to;
    return [
      before,
      <mark key={k} className={`text-inherit ${WORD[line.kind]}`}>
        {line.text.slice(from, to)}
      </mark>,
    ];
  });
  return [...parts, line.text.slice(at)];
}

/** Diff lines drawn: removed in red with a minus, added in green with a plus, unchanged plain; in an edited line the changed words
 *  stand out. */
export function DiffLines({ lines }: { lines: TextLine[] }) {
  return lines.map((l, k) => (
    <span key={k} className={`flex whitespace-pre-wrap ${TONE[l.kind]}`}>
      <span aria-hidden className="w-7 shrink-0 text-center select-none">
        {MARK[l.kind]}
      </span>
      <span className="min-w-0 flex-1 pr-3">
        <Words line={l} />
      </span>
    </span>
  ));
}

const labelOf = (v: Version, nameOf: (key: string) => string) => `${ago(v.at)} · ${nameOf(v.by)}`;

/** A change as text to read: added lines tinted with a bar, removed ones struck through. */
function ProseDiff({ lines }: { lines: TextLine[] }) {
  return (
    <div className="flex flex-col gap-1 leading-6">
      {lines.map((l, k) => (
        <p
          key={k}
          className={`border-l-2 pl-3 whitespace-pre-wrap ${
            l.kind === 'add'
              ? 'border-success bg-success/10'
              : l.kind === 'del'
                ? 'border-transparent text-muted line-through'
                : 'border-transparent'
          }`}
        >
          {l.text || ' '}
        </p>
      ))}
    </div>
  );
}

function History({ versions }: { versions: Version[] }) {
  const nameOf = useNameOf();
  // Each version but the first, newest first; picked, its change from the one before. One change opens straight away.
  const [pick, setPick] = useState(versions.length - 1);
  const changes = versions
    .map((_, k) => k)
    .slice(1)
    .reverse();
  return (
    <div className="flex max-h-96 flex-col gap-4 overflow-y-auto pr-1 pb-4 text-sm">
      {changes.length > 1 && (
        <div className="flex flex-col border-b border-border pb-2">
          {changes.map((k) => (
            <button
              key={k}
              type="button"
              onClick={() => setPick(k)}
              aria-pressed={k === pick}
              className={`rounded-md px-2 py-1 text-left ${k === pick ? 'bg-hover font-medium text-fg' : 'text-muted hover:text-fg'}`}
            >
              {labelOf(versions[k], nameOf)}
            </button>
          ))}
        </div>
      )}
      {changes.length === 1 && <span className="text-xs text-muted">{labelOf(versions[pick], nameOf)}</span>}
      <ProseDiff lines={textDiff(versions[pick - 1].text, versions[pick].text)} />
    </div>
  );
}

/** The history of an edited text in a window of its own: each change, newest first, drawn as text with what was added and removed. */
export function showHistory(title: string, versions: Version[]) {
  void openModal((close) => (
    <ModalFrame title={title} onClose={() => close()}>
      <History versions={versions} />
    </ModalFrame>
  ));
}
