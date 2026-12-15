// A run of steps folded to one muted line that says what it did ("Ran 3 commands, edited 2 files +7 −3"); a click opens them as a bordered list.
import { DiffCount } from '#src/ui/DiffCount.tsx';
import type { TranscriptItem } from '@handline/client';
import { askedOf } from '@handline/app-core/chat';
import { ChevronRight } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { Grow, GrowList } from '#src/ui/Grow.tsx';
import { Disclosure } from '#src/ui/Disclosure.tsx';
import { count } from '#src/format/count.ts';
import { Spinner } from '#src/ui/Loading.tsx';

/** What folds: a tool call, thinking, and the agent's own text, which is no message: it shows only as a faint row of an open group. */
export const folds = (i: TranscriptItem) => i.kind === 'thinking' || i.kind === 'reply' || i.kind === 'tool';

// @sort-keys
const VERB: Record<string, string> = {
  Agent: 'delegated',
  Bash: 'ran',
  Edit: 'edited',
  Glob: 'searched',
  Grep: 'searched',
  KillShell: 'stopped',
  MultiEdit: 'edited',
  Read: 'read',
  Task: 'delegated',
  TaskStop: 'stopped',
  WebFetch: 'opened',
  WebSearch: 'looked up',
  Write: 'wrote',
};
// @sort-keys
const PAST: Record<string, string> = {
  'looked up': 'Searched the web',
  delegated: 'Asked a helper agent',
  edited: 'Edited',
  opened: 'Opened a web page',
  ran: 'Ran',
  read: 'Read',
  searched: 'Searched',
  stopped: 'Stopped a background job',
  wrote: 'Wrote',
};
const file = (t: string) => t.split('/').at(-1) ?? t;
/** A step as a reader says it, when its call gave no description: the file's own name, not its path; a search's words in quotes; a
 *  tool with no verb by its name in words ("Tool search"). */
export function stepLine(i: TranscriptItem): string {
  const t = i.text ?? '';
  switch (i.tool) {
    case 'Read':
      return `Read ${file(t)}`;
    case 'Edit':
    case 'MultiEdit':
      return `Edited ${file(t)}`;
    case 'Write':
      return `Wrote ${file(t)}`;
    case 'Grep':
      return `Searched for “${t}”`;
    case 'Glob':
      return `Looked for files named ${t}`;
    case 'Skill':
      return `Used the ${t} skill`;
    case 'Bash': {
      const a = askedOf(i);
      return a ? `${a.ran ? 'Ran' : 'Not run'} ${t} · ${a.word}` : `Ran ${t}`;
    }
    case 'Agent':
    case 'Task':
      return t ? `Asked a helper agent: ${t}` : 'Asked a helper agent';
    case 'WebFetch':
      return t ? `Opened ${t}` : 'Opened a web page';
    case 'WebSearch':
      return t ? `Web search “${t}”` : 'Searched the web';
  }
  const base = PAST[VERB[i.tool ?? ''] ?? ''];
  if (base) return base;
  const words = (i.tool ?? 'a tool')
    .replace(/^mcp__\w+?__/, '')
    .replace(/[_-]+/g, ' ')
    .replace(/([a-z])([A-Z])/g, '$1 $2')
    .toLowerCase();
  return `Used ${words}`;
}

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
    if (i.kind !== 'tool' || askedOf(i)?.ran === false) continue;
    const k = VERB[i.tool ?? ''] ?? i.tool ?? 'tool';
    n.set(k, (n.get(k) ?? 0) + 1);
  }
  const notRun = items.filter((i) => askedOf(i)?.ran === false).length;
  const said = [...n].map(([k, c]) => SAY[k]?.(c) ?? `used ${k}${c > 1 ? ` ${c} times` : ''}`);
  const s = [...said, ...(notRun ? [`${notRun} not run`] : [])].join(', ') || 'thought';
  return s.charAt(0).toUpperCase() + s.slice(1);
}

/** "Ran …" said of a turn still running: "Running …". */
export const running = (s: string) => s.replace(/^Ran\b/, 'Running');

/** A running turn's own mark: a spinner, what it is doing, and its minutes. */
export function LiveLine({ words, minutes }: { words: string; minutes: string }) {
  return (
    <span className="flex min-w-0 items-center gap-2 py-1 text-muted">
      <Spinner />
      <span className="min-w-0 truncate">{words}</span>
      <span className="shrink-0 tabular-nums">· {minutes}</span>
    </span>
  );
}

export function StepGroup({
  items,
  rows,
  live,
  arrived,
}: {
  items: TranscriptItem[];
  rows: ReactNode;
  live?: string;
  /** Its steps came while the chat was on screen. */
  arrived: boolean;
}) {
  const add = items.reduce((s, i) => s + (i.added ?? 0), 0);
  const del = items.reduce((s, i) => s + (i.removed ?? 0), 0);
  // A group that comes while its turn runs grows in; one there when the chat opens, or an older page landing above, just shows.
  const [appear] = useState(!!live && arrived);
  return (
    <Grow appear={appear}>
      <Disclosure
        stick
        className="flex min-w-0 items-center gap-2 py-1 text-left text-muted hover:text-fg"
        summary={(open) => (
          <>
            {live && <Spinner />}
            <span className="min-w-0 truncate">{live ? running(summary(items)) : summary(items)}</span>
            <DiffCount added={add} deleted={del} />
            {live && <span className="shrink-0 tabular-nums">· {live}</span>}
            <ChevronRight size={14} className={`shrink-0 transition-transform ${open ? 'rotate-90' : ''}`} />
          </>
        )}
      >
        <div className="mt-1 flex min-w-0 flex-col divide-y divide-border rounded-lg border border-border">
          <GrowList rowClassName="px-3 py-1.5">{rows}</GrowList>
        </div>
      </Disclosure>
    </Grow>
  );
}
