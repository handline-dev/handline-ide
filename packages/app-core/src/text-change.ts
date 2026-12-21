// What a new version of a text changes, for a person to read as text: each edited line once with the words that went and came in their
// places, a new or a removed line whole, and the lines that stayed as runs to fold. Pure.
import { matchSeq } from '#src/line-match.ts';
import { textDiff } from '#src/text-diff.ts';
import { TOKEN } from '#src/word-marks.ts';

type Part = { text: string; mark?: 'add' | 'del' };
type Block = { same: string[] } | { line: Part[] };

/** How many changed lines a change shows before Show all. */
const FIRST = 12;
/** The most words × words of a pair of lines compared one by one; past it, what lies between their like ends is one change. */
const MAX_CELLS = 1_000_000;
/** How many added lines after the last pair a removed line looks through for the one that edits it. */
const LOOKAHEAD = 4;
/** A line that kept this share of the longer version's characters reads well with the marks in place. */
const MIN_KEPT = 0.5;

const solid = (s: string) => s.replace(/\s+/g, '').length;
const blank = (s: string) => !s.trim();

/** `blocks`: the whole change. `first`: only up to its twelfth changed line, null when there are no more. */
export function textChange(before: string, after: string): { blocks: Block[]; first: Block[] | null } {
  const blocks: Block[] = [];
  const same = (text: string) => {
    const last = blocks.at(-1);
    if (last && 'same' in last) last.same.push(text);
    else blocks.push({ same: [text] });
  };
  let gone: string[] = [];
  let come: string[] = [];
  const flush = () => {
    for (const line of editedLines(gone, come)) blocks.push({ line });
    gone = [];
    come = [];
  };
  for (const l of textDiff(before, after)) {
    // An empty line that came or went says nothing to a reader.
    if (l.kind === 'del') gone.push(...(blank(l.text) ? [] : [l.text]));
    else if (l.kind === 'add') come.push(...(blank(l.text) ? [] : [l.text]));
    else {
      flush();
      same(l.text);
    }
  }
  flush();
  // Nor does a fold that holds only empty lines, as between two paragraphs.
  const shown = blocks.filter((b) => 'line' in b || !b.same.every(blank));
  const lines = shown.flatMap((b, i) => ('line' in b ? [i] : []));
  return { blocks: shown, first: lines.length > FIRST ? shown.slice(0, (lines[FIRST - 1] ?? 0) + 1) : null };
}

/** Removed lines and the added ones in their place, in reading order: a removed line and the first like it among the next added ones are one
 *  line edited. */
function editedLines(gone: string[], come: string[]): Part[][] {
  const out: Part[][] = [];
  const added = (text: string) => out.push([{ text, mark: 'add' }]);
  let next = 0;
  for (const text of gone) {
    const near = come.slice(next, next + LOOKAHEAD).map((c) => editedLine(text, c));
    const at = near.findIndex((x) => x !== null);
    const line = near[at];
    if (!line) {
      out.push([{ text, mark: 'del' }]);
      continue;
    }
    come.slice(next, next + at).forEach(added);
    out.push(line);
    next += at + 1;
  }
  come.slice(next).forEach(added);
  return out;
}

type Piece = { same: string } | { del: string; add: string };

/** One line edited, its words marked in place; null when too little of it stayed to read it so. */
function editedLine(a: string, b: string): Part[] | null {
  const pieces = joined(piecesOf(a, b));
  const kept = pieces.reduce((n, p) => n + ('same' in p ? solid(p.same) : 0), 0);
  const edits = pieces.filter((p) => 'del' in p).length;
  const [short, long] = [solid(a), solid(b)].sort((x, y) => x - y) as [number, number];
  // A sentence or two joined to a line that stayed whole reads well however long they are.
  const grown = kept >= 20 && kept >= 0.9 * short && edits <= 2;
  if (kept < MIN_KEPT * long && !grown) return null;
  return pieces.flatMap((p): Part[] => {
    if ('same' in p) return [{ text: p.same }];
    const apart = p.del && p.add && !/\s$/.test(p.del) && !/^\s/.test(p.add);
    return [
      ...(p.del ? [{ text: p.del, mark: 'del' as const }] : []),
      ...(apart ? [{ text: ' ' }] : []),
      ...(p.add ? [{ text: p.add, mark: 'add' as const }] : []),
    ];
  });
}

/** The two lines as the words both keep and, between them, what went and what came. */
function piecesOf(a: string, b: string): Piece[] {
  const x = a.match(TOKEN) ?? [];
  const y = b.match(TOKEN) ?? [];
  const out: Piece[] = [];
  let i = 0;
  let j = 0;
  for (const [mi, mj] of [...matchSeq(x, y, MAX_CELLS), [x.length, y.length] as const]) {
    if (mi > i || mj > j) out.push({ del: x.slice(i, mi).join(''), add: y.slice(j, mj).join('') });
    const last = out.at(-1);
    const word = x[mi];
    if (word !== undefined && last && 'same' in last) last.same += word;
    else if (word !== undefined) out.push({ same: word });
    i = mi + 1;
    j = mj + 1;
  }
  return out;
}

/** Two edits with at most one word between them are one: marks a word apart are hard to read. */
function joined(pieces: Piece[]): Piece[] {
  const out: Piece[] = [];
  pieces.forEach((p, k) => {
    const last = out.at(-1);
    const next = pieces[k + 1];
    if ('same' in p) {
      const between = next && 'del' in next && (p.same.match(/[\p{L}\p{N}_]+/gu)?.length ?? 0) <= 1;
      if (last && 'del' in last && between) {
        last.del += p.same;
        last.add += p.same;
      } else out.push({ ...p });
    } else if (last && 'del' in last) {
      last.del += p.del;
      last.add += p.add;
    } else out.push({ ...p });
  });
  return out;
}
