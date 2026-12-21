// What changed inside a line that replaces another: the words of each that the other lacks, as character spans, so a reader sees the
// edit itself and not only that the line changed; and those spans laid over a line's HTML as marks. Pure.
import { matchSeq } from '#src/line-match.ts';

/** Characters `from` to `to` (exclusive) of a line, in UTF-16 units as JavaScript indexes a string. */
export type Span = readonly [from: number, to: number];

/** A word, a run of spaces, or one other character. */
export const TOKEN = /[\p{L}\p{N}_]+|\s+|[^\p{L}\p{N}_\s]/gu;
/** The longest lines (in characters) whose words are compared; a longer pair, minified code say, is drawn without marks. */
const MAX_LINE = 1000;
/** Below this share of a pair's characters (spaces left out) kept, the two are different lines rather than one edited, and marking
 *  nearly all of both would say nothing. */
const MIN_KEPT = 0.4;
/** How many added lines after the last pair a removed line looks through for the one that edits it. */
const LOOKAHEAD = 4;

const solid = (s: string) => s.replace(/\s+/g, '').length;

/** The spans of a and of b that the other lacks; null when the two share too little to be one line edited. */
export function changedSpans(a: string, b: string): { a: Span[]; b: Span[] } | null {
  if (a === b || a.length > MAX_LINE || b.length > MAX_LINE) return null;
  const x = [...a.matchAll(TOKEN)];
  const y = [...b.matchAll(TOKEN)];
  const pairs = matchSeq(
    x.map((t) => t[0]),
    y.map((t) => t[0]),
  );
  const kept = pairs.reduce((n, [i]) => n + solid(x[i][0]), 0);
  if (kept < MIN_KEPT * Math.max(solid(a), solid(b))) return null;
  return { a: unkept(x, new Set(pairs.map(([i]) => i))), b: unkept(y, new Set(pairs.map(([, j]) => j))) };
}

/** The tokens not kept, as spans; changed tokens with only spaces between them are one span. The tokens cover the whole line. */
function unkept(tokens: RegExpExecArray[], kept: Set<number>): Span[] {
  const out: [number, number][] = [];
  let prev = -1;
  tokens.forEach((t, k) => {
    if (kept.has(k)) return;
    const last = out.at(-1);
    if (last && tokens.slice(prev + 1, k).every((b) => /^\s+$/.test(b[0]))) last[1] = t.index + t[0].length;
    else out.push([t.index, t.index + t[0].length]);
    prev = k;
  });
  return out;
}

/** Each row's spans, where a removed row and an added one are one line edited: in every run of removed rows followed by added rows, a
 *  removed row pairs with the first like one among the next added rows; a row in no pair has none. A note among the lines (`\ No
 *  newline at end of file`) does not end a run. */
export function wordSpans(rows: readonly { kind: string; text: string }[]): (Span[] | undefined)[] {
  const out: (Span[] | undefined)[] = rows.map(() => undefined);
  const at = rows.flatMap((r, k) => (r.kind === 'meta' ? [] : [k]));
  const kind = (k: number) => rows[at[k]]?.kind;
  for (let i = 0; i < at.length;) {
    if (kind(i) !== 'del') {
      i++;
      continue;
    }
    let d = i;
    while (kind(d) === 'del') d++;
    let e = d;
    while (kind(e) === 'add') e++;
    let next = d;
    for (let r = i; r < d && next < e; r++) {
      for (let s = next; s < Math.min(e, next + LOOKAHEAD); s++) {
        const spans = changedSpans(rows[at[r]].text, rows[at[s]].text);
        if (!spans) continue;
        out[at[r]] = spans.a;
        out[at[s]] = spans.b;
        next = s + 1;
        break;
      }
    }
    i = e;
  }
  return out;
}

const ESC: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#x27;' };

/** Text as HTML that shows it as it is. */
export const escapeHtml = (s: string) => s.replace(/[&<>"']/g, (c) => ESC[c]);

const ENTITY = /^&(?:#\d+|#x[0-9a-f]+|[a-z]+);/i;

/** `html`, a line's text with tags and entities as a highlighter writes it, with the characters of `spans` of its text inside
 *  `<mark class="cls">`: a mark is closed before a tag and opened again after it, so the tags still nest. */
export function markHtml(html: string, spans: readonly Span[], cls: string): string {
  let out = '';
  let at = 0;
  let s = 0;
  let open = false;
  for (let i = 0; i < html.length;) {
    if (html[i] === '<') {
      const end = html.indexOf('>', i) + 1 || html.length;
      if (open) out += '</mark>';
      open = false;
      out += html.slice(i, end);
      i = end;
      continue;
    }
    const ch = (html[i] === '&' && ENTITY.exec(html.slice(i, i + 12))?.[0]) || html[i];
    while (s < spans.length && spans[s][1] <= at) s++;
    const want = s < spans.length && spans[s][0] <= at;
    if (want !== open) out += want ? `<mark class="${cls}">` : '</mark>';
    open = want;
    out += ch;
    i += ch.length;
    at++;
  }
  return open ? out + '</mark>' : out;
}
