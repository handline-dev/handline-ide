import { textDiff, type TextLine } from '@handline/app-core';
import { useNameOf } from '@handline/app-data';
import { ArrowRight } from 'lucide-react';
import { useState } from 'react';
import { Select } from '#src/ui/Field.tsx';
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

function History({ versions }: { versions: Version[] }) {
  const nameOf = useNameOf();
  // Oldest first; From and To start at the one before the latest and the latest.
  const [from, setFrom] = useState(Math.max(0, versions.length - 2));
  const [to, setTo] = useState(versions.length - 1);
  const pick = (v: number, set: (n: number) => void, name: string) => (
    <Select aria-label={name} value={v} onChange={(e) => set(Number(e.target.value))} className="min-w-0 flex-1">
      {versions.map((x, i) => (
        <option key={i} value={i}>
          {labelOf(x, nameOf)}
        </option>
      ))}
    </Select>
  );
  return (
    <div className="flex max-h-96 flex-col gap-5 overflow-y-auto pr-1 pb-4 text-sm">
      <div className="flex items-center gap-2">
        <span className="text-xs font-medium text-muted">From</span>
        {pick(from, setFrom, 'From')}
        <ArrowRight size={14} className="shrink-0 text-muted" />
        <span className="text-xs font-medium text-muted">To</span>
        {pick(to, setTo, 'To')}
      </div>
      <div className="flex flex-col overflow-hidden rounded-md border border-border font-mono text-xs leading-6">
        {from === to ? (
          <span className="px-3 py-2 font-sans text-sm text-muted">Pick two different versions.</span>
        ) : (
          <DiffLines lines={textDiff(versions[from].text, versions[to].text)} />
        )}
      </div>
    </div>
  );
}

/** The history of an edited text in a window of its own: every version in full, and the difference between any two picked (default: the
 * one before the latest and the latest) as lines, removed in red with a minus, added in green with a plus, unchanged plain. */
export function showHistory(title: string, versions: Version[]) {
  void openModal((close) => (
    <ModalFrame title={title} onClose={() => close()}>
      <History versions={versions} />
    </ModalFrame>
  ));
}
