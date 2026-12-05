// Two versions of a text compared line by line, for a reader: kept, removed and added lines, and inside an edited line the words that
// changed. Pure.
import { matchSeq } from '#src/line-match.ts';
import { wordSpans, type Span } from '#src/word-marks.ts';

/** A line of a text compared with another: kept, removed or added, and the characters of it that its counterpart lacks. */
export type TextLine = { text: string; kind: 'same' | 'del' | 'add'; spans?: Span[] };

/** Line by line, as a plain-text diff: what stayed, what went, what came, in the order of the new text; a removed line and the added
 *  line that edits it carry the words that changed. */
export function textDiff(a: string, b: string): TextLine[] {
  const x = a.split('\n');
  const y = b.split('\n');
  const out: TextLine[] = [];
  let i = 0;
  let j = 0;
  for (const [mi, mj] of [...matchSeq(x, y), [x.length, y.length] as const]) {
    while (i < mi) out.push({ kind: 'del', text: x[i++] });
    while (j < mj) out.push({ kind: 'add', text: y[j++] });
    if (mi < x.length) out.push({ kind: 'same', text: x[i++] });
    j = mj + 1;
  }
  const spans = wordSpans(out);
  return out.map((l, k) => (spans[k] ? { ...l, spans: spans[k] } : l));
}
