// A run of steps folded to one muted line that says what it did ("Ran 3 commands, read 2 files"); a click opens its rows.
import type { TranscriptItem } from '@handline/client';
import { ChevronRight } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { count } from '#src/format/count.ts';

/** What folds: a tool call that is not an edit (its change stays in view), thinking, and the agent's own text, which is no message. */
export const folds = (i: TranscriptItem) => i.kind === 'thinking' || i.kind === 'reply' || (i.kind === 'tool' && !i.diff);

const DID: Record<string, (n: number) => string> = {
  Bash: (n) => `ran ${count(n, 'command')}`,
  Read: (n) => `read ${count(n, 'file')}`,
  Grep: (n) => `searched ${n === 1 ? 'once' : `${n} times`}`,
  Glob: (n) => `searched ${n === 1 ? 'once' : `${n} times`}`,
};

/** "Ran 3 commands, read 2 files": each tool once, in the order it first came. Thinking and the agent's text are not counted. */
export function summary(items: TranscriptItem[]): string {
  const n = new Map<string, number>();
  for (const i of items) if (i.kind === 'tool') n.set(i.tool ?? 'tool', (n.get(i.tool ?? 'tool') ?? 0) + 1);
  const s = [...n].map(([k, c]) => DID[k]?.(c) ?? `used ${k}${c > 1 ? ` ${c} times` : ''}`).join(', ') || 'thought';
  return s.charAt(0).toUpperCase() + s.slice(1);
}

export function StepGroup({ items, rows }: { items: TranscriptItem[]; rows: ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="flex min-w-0 flex-col">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex min-w-0 items-center gap-2 py-0.5 text-left text-muted hover:text-fg"
      >
        <span className="min-w-0 truncate">{summary(items)}</span>
        <ChevronRight size={14} className={`shrink-0 transition-transform ${open ? 'rotate-90' : ''}`} />
      </button>
      {open && <div className="mt-1 mb-1.5 ml-1.5 flex min-w-0 flex-col gap-0.5 border-l border-border pl-3">{rows}</div>}
    </div>
  );
}
