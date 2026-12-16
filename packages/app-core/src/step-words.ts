// A turn's steps in a reader's words: one step ("Read plan.md"), a run of them folded to one line ("Ran 3 commands, edited 2 files"), and
// a whole turn's record.
import type { TranscriptItem } from '@handline/client';
import { askedOf } from '#src/askStep.ts';
import { count } from '#src/count.ts';
import { toolVerb } from '#src/tool-words.ts';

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
export function stepsLine(items: TranscriptItem[]): string {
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
export const runningWords = (s: string) => s.replace(/^Ran\b/, 'Running');

/** One step as the folded line says it: the tool and what it touched, a permission ask as what it asked. */
function oneLine(i: TranscriptItem): string {
  if (i.kind === 'prompt') return `Asked to ${toolVerb(i.prompt?.tool)}${i.prompt?.command ? `: ${i.prompt.command}` : ''}`;
  if (askedOf(i)) return stepLine(i);
  if (i.kind === 'thinking') return 'Thought';
  return [i.tool, i.text].filter(Boolean).join(' ');
}

/** A turn's record as its one folded line: its only step as it reads, else how many steps, or how many notes. */
export function recordLine(items: TranscriptItem[]): string {
  const notes = items.filter((i) => i.kind === 'reply').length;
  const steps = items.length - notes; // a permission ask is a step as a tool call is
  const only = steps === 1 ? items.find((i) => i.kind !== 'reply') : undefined;
  return only ? oneLine(only) : steps ? `Ran ${count(steps, 'step')}` : count(notes, 'note');
}
