// A run of steps folded to one muted line that says what it did ("Ran 3 commands, edited 2 files +7 −3"); a click opens them as a bordered list.
import type { TranscriptItem } from '@handline/client';
import { ChevronRight } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { count } from '#src/format/count.ts';

/** What folds: a tool call, thinking, and the agent's own text, which is no message: it shows only as a faint row of an open group. */
export const folds = (i: TranscriptItem) => i.kind === 'thinking' || i.kind === 'reply' || i.kind === 'tool';

const VERB: Record<string, string> = {
  Bash: 'ran',
  Read: 'read',
  Edit: 'edited',
  MultiEdit: 'edited',
  Write: 'wrote',
  Grep: 'searched',
  Glob: 'searched',
  TaskStop: 'stopped',
  KillShell: 'stopped',
  Agent: 'delegated',
  Task: 'delegated',
  WebFetch: 'opened',
  WebSearch: 'looked up',
};
const PAST: Record<string, string> = {
  ran: 'Ran',
  read: 'Read',
  edited: 'Edited',
  wrote: 'Wrote',
  searched: 'Searched',
  stopped: 'Stopped a background job',
  delegated: 'Asked a helper agent',
  opened: 'Opened a web page',
  'looked up': 'Searched the web',
};
/** A step's row verb, the tool's name kept out of sight: Ran, Read, Edited; a tool with no verb says Used and its name. */
export const verb = (tool?: string) => PAST[VERB[tool ?? ''] ?? ''] ?? `Used ${tool ?? 'tool'}`;

const SAY: Record<string, (n: number) => string> = {
  ran: (n) => `ran ${count(n, 'command')}`,
  read: (n) => `read ${count(n, 'file')}`,
  edited: (n) => `edited ${count(n, 'file')}`,
  wrote: (n) => `wrote ${count(n, 'file')}`,
  searched: (n) => `searched ${n === 1 ? 'once' : `${n} times`}`,
  stopped: (n) => `stopped ${count(n, 'background job')}`,
  delegated: (n) => `asked ${n === 1 ? 'a helper agent' : `${n} helper agents`}`,
  opened: (n) => `opened ${count(n, 'web page')}`,
  'looked up': (n) => `searched the web${n > 1 ? ` ${n} times` : ''}`,
};

/** "Ran 3 commands, read 2 files": each verb once, in the order it first came. Thinking and the agent's text are not counted. */
export function summary(items: TranscriptItem[]): string {
  const n = new Map<string, number>();
  for (const i of items) {
    if (i.kind !== 'tool') continue;
    const k = VERB[i.tool ?? ''] ?? i.tool ?? 'tool';
    n.set(k, (n.get(k) ?? 0) + 1);
  }
  const s = [...n].map(([k, c]) => SAY[k]?.(c) ?? `used ${k}${c > 1 ? ` ${c} times` : ''}`).join(', ') || 'thought';
  return s.charAt(0).toUpperCase() + s.slice(1);
}

export function StepGroup({ items, rows }: { items: TranscriptItem[]; rows: ReactNode }) {
  const [open, setOpen] = useState(false);
  const add = items.reduce((s, i) => s + (i.added ?? 0), 0);
  const del = items.reduce((s, i) => s + (i.removed ?? 0), 0);
  return (
    <div className="flex min-w-0 flex-col">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex min-w-0 items-center gap-2 py-1 text-left text-muted hover:text-fg"
      >
        <span className="min-w-0 truncate">{summary(items)}</span>
        {add > 0 && <span className="shrink-0 text-success tabular-nums">+{add}</span>}
        {del > 0 && <span className="shrink-0 text-danger tabular-nums">−{del}</span>}
        <ChevronRight size={14} className={`shrink-0 transition-transform ${open ? 'rotate-90' : ''}`} />
      </button>
      {open && (
        <div className="mt-1 flex min-w-0 flex-col divide-y divide-border rounded-lg border border-border [&>*]:px-3 [&>*]:py-1.5">
          {rows}
        </div>
      )}
    </div>
  );
}
