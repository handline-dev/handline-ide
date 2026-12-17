// Line comments after they were sent: whether the code under each still reads as it was quoted, told from the diff alone and never
// from what the agent said, and the sent text read back into its comments for the chat to show short. Pure.
import { lineNumbersHold, placedRow, rowRef, type DiffFile, type DiffRow, type LineComment } from '@handline/app-core/tasks';

type Anchor = NonNullable<LineComment['at']>;

/** sent: the lines read as quoted and the agent may still be at it; changed: they read otherwise now; unchanged: the agent's turn
 *  that took them ended and they read as quoted. */
export type SentOutcome = 'sent' | 'changed' | 'unchanged';

export interface SentPlace {
  outcome: SentOutcome;
  /** The row it is drawn under; -1 when none fits, and it is listed above the file's rows. */
  row: number;
  /** Set when the quote reads unchanged at another number: where it is now, to keep. */
  moved?: Pick<LineComment, 'at' | 'lines'>;
}

const SIGN: Partial<Record<DiffRow['kind'], string>> = { add: '+', del: '-', ctx: ' ' };

/** The rows where `quote` reads whole, one after another among the numbered rows, as the index of its last row. */
export function quoteRows(rows: readonly DiffRow[], quote: readonly string[]): number[] {
  if (!quote.length) return [];
  const nums = rows.flatMap((r, i) => (SIGN[r.kind] ? [{ i, line: SIGN[r.kind]! + r.text }] : []));
  const ends: number[] = [];
  for (let s = 0; s + quote.length <= nums.length; s++)
    if (quote.every((q, k) => nums[s + k].line === q)) ends.push(nums[s + quote.length - 1].i);
  return ends;
}

const shifted = (c: LineComment, row: DiffRow): SentPlace['moved'] => {
  const ref = rowRef(row)!;
  const at: Anchor = { ...ref, line: SIGN[row.kind]! + row.text };
  const by = ref.no - (c.at?.no ?? ref.no);
  return { at, ...(c.lines ? { lines: { ...c.lines, from: c.lines.from + by, to: c.lines.to + by } } : {}) };
};

/** Where a sent comment is drawn in `file` (undefined: the file left the diff) and what became of its lines. `ended`: the agent's turn
 *  that took it is over (on a task: a newer commit is on it). A comment on a whole file quotes nothing, so nothing can be told of it. */
export function sentPlace(c: LineComment, file: DiffFile | undefined, { ended }: { ended: boolean }): SentPlace {
  const still = ended ? 'unchanged' : 'sent';
  if (!c.quote.length || !c.at) return { outcome: 'sent', row: -1 };
  if (!file) return { outcome: 'changed', row: -1 };
  if (!lineNumbersHold(file)) return { outcome: 'sent', row: -1 };
  const ends = quoteRows(file.rows, c.quote);
  const here = placedRow(file.rows, c.at);
  if (here >= 0 && ends.includes(here)) return { outcome: still, row: here };
  if (ends.length) return { outcome: still, row: ends[0], moved: shifted(c, file.rows[ends[0]]) };
  const same = file.rows.findIndex((r) => {
    const ref = rowRef(r);
    return ref?.side === c.at!.side && ref.no === c.at!.no;
  });
  return { outcome: 'changed', row: same };
}

/** One comment as the chat shows a sent text: where it is (`path`, the line said as in the text) and its words. */
export interface SentItem {
  path: string;
  line?: number;
  label: string;
  words: string;
}

const WHERE = /^`(?<path>[^`\n]+?)(?::(?<from>\d+)(?:-(?<to>\d+))?)?`(?<rest>.*)$/;
const FENCE = /^(?<ticks>`{3,})diff$/;
const SUMMARY = /^\d+ (?:line|file) comments?\b/;

const spanOf = (from?: string, to?: string) => {
  if (!from) return '';
  return to ? `${from}-${to}` : from;
};

/** The comments of a text lineCommentsText made, with the words the person put before them; null for any other text. */
export function readSentComments(text: string): { lead: string; items: SentItem[] } | null {
  const lines = text.split('\n');
  if (!SUMMARY.test(lines[0] ?? '')) return null;
  const blocks: { item: Omit<SentItem, 'words'>; words: string[] }[] = [];
  const lead: string[] = [];
  for (let i = 1; i < lines.length; i++) {
    const where = WHERE.exec(lines[i])?.groups;
    const ticks = FENCE.exec(lines[i + 1] ?? '')?.groups?.ticks;
    if (where && (ticks || where.rest.includes('(the whole file)'))) {
      if (ticks) {
        i += 2;
        while (i < lines.length && lines[i] !== ticks) i++;
      }
      const path = where.path.replaceAll('​', '');
      const span = spanOf(where.from, where.to);
      const label = span ? `${path.split('/').pop()}:${span}` : path;
      blocks.push({ item: { path, ...(where.from ? { line: Number(where.from) } : {}), label }, words: [] });
      continue;
    }
    (blocks.at(-1)?.words ?? lead).push(lines[i]);
  }
  if (!blocks.length) return null;
  return { lead: lead.join('\n').trim(), items: blocks.map((b) => ({ ...b.item, words: b.words.join('\n').trim() })) };
}
