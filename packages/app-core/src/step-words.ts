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
/** An `hl` call as what it did. `say human` is the message itself, so it is `quiet`: no row and no count. `fold` is how the folded line
 *  counts it: the same phrase when it differs per call, a shared noun when calls add up ("handed 2 tasks"). */
export interface HlWords {
  line: string;
  quiet: boolean;
  fold: { kind: string; noun?: string; line: string };
}

const task = (c: string) => /\bT(?<n>\d+)\b/.exec(c)?.groups?.n;
const after = (c: string, flag: string) => new RegExp(`${flag}[= ]+(?<v>\\S+)`).exec(c)?.groups?.v;

/** The words for a Bash step that runs `hl`, else null. */
export function hlWords(command: string | undefined): HlWords | null {
  const c = (command ?? '').trim();
  const m = /^hl\s+(?<sub>[a-z-]+)(?:\s+(?<sub2>[a-z-]+))?/.exec(c);
  if (!m?.groups) return null;
  const { sub, sub2 } = m.groups;
  const n = task(c);
  const plain = (line: string, kind = line) => ({ line, quiet: false, fold: { kind, line: line.charAt(0).toLowerCase() + line.slice(1) } });
  const counted = (line: string, kind: string, verb: string) => ({
    line,
    quiet: false,
    fold: { kind, noun: 'task', line: verb },
  });
  if (sub === 'say') {
    const to = /^hl\s+say\s+(?:--\S+\s+)*(?<to>[^\s-]\S*)/.exec(c)?.groups?.to ?? '';
    if (to === 'human') return { ...plain('Told you'), quiet: true };
    return plain(`Told ${to}`.trim());
  }
  if (sub === 'inbox') return plain('Checked the inbox');
  if (sub === 'progress') {
    const [done, of] = [after(c, '--done'), after(c, '--of')];
    return plain(done && of ? `Noted progress ${done} of ${of}` : 'Noted progress');
  }
  if (sub === 'propose') {
    const what = sub2 === 'run' ? 'Asked you to run a command' : sub2 === 'context' ? 'Proposed a rules change' : 'Proposed a setting';
    return plain(what);
  }
  if (sub === 'task' && sub2) {
    if (sub2 === 'new') return counted(`Opened a task for ${after(c, '--assign') ?? 'someone'}`, 'new', 'opened');
    if (sub2 === 'request') {
      const owner = after(c, '--owner');
      return counted(owner ? `Opened a task for ${owner}` : 'Opened a task from a message', 'new', 'opened');
    }
    if (sub2 === 'comment' && n) return plain(`Commented on T${n}`);
    if (sub2 === 'show' && n) return plain(`Read T${n}`);
    if (sub2 === 'done' && n) return counted(`Finished T${n}`, 'done', 'finished');
    if (sub2 === 'handoff' && n) {
      const to = /\bT\d+\s+(?<to>[^\s-]\S*)/.exec(c)?.groups?.to;
      return counted(`Handed T${n}${to ? ` to ${to}` : ''}`, 'handoff', 'handed');
    }
  }
  return plain(`Ran hl ${sub}${sub2 && !sub2.startsWith('-') ? ` ${sub2}` : ''}`.trim());
}

/** A Bash step that runs `hl`. */
export const isHlStep = (i: TranscriptItem) => i.kind === 'tool' && i.tool === 'Bash' && !!hlWords(i.text);

/** A step to draw no row for: the agent's own `hl say human`. */
export const quietSay = (i: TranscriptItem) => i.kind === 'tool' && i.tool === 'Bash' && !!hlWords(i.text)?.quiet;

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
      const hl = i.failed ? null : hlWords(t);
      if (hl) return hl.line;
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
  const hl = new Map<string, { n: number; w: HlWords }>();
  for (const i of items) {
    if (i.kind !== 'tool' || askedOf(i)?.ran === false || quietSay(i)) continue;
    const w = i.tool === 'Bash' && !i.failed ? hlWords(i.text) : null;
    if (w) {
      const key = w.fold.noun ? w.fold.kind : w.line;
      hl.set(key, { n: (hl.get(key)?.n ?? 0) + 1, w });
      continue;
    }
    const k = VERB[i.tool ?? ''] ?? i.tool ?? 'tool';
    n.set(k, (n.get(k) ?? 0) + 1);
  }
  const notRun = items.filter((i) => askedOf(i)?.ran === false).length;
  const said = [...n].map(([k, c]) => SAY[k]?.(c) ?? `used ${k}${c > 1 ? ` ${c} times` : ''}`);
  const hlSaid = [...hl.values()].map(({ n: c, w }) => (w.fold.noun ? `${w.fold.line} ${count(c, w.fold.noun)}` : w.fold.line));
  const s = [...hlSaid, ...said, ...(notRun ? [`${notRun} not run`] : [])].join(', ') || 'thought';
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
