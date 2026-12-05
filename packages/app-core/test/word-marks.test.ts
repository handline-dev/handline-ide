import { test } from 'node:test';
import assert from 'node:assert/strict';
import { matchSeq } from '#src/line-match.ts';
import { textDiff } from '#src/text-diff.ts';
import { changedSpans, escapeHtml, markHtml, wordSpans, type Span } from '#src/word-marks.ts';

/** The text of each span. */
const cut = (s: string, spans: readonly Span[]) => spans.map(([a, b]) => s.slice(a, b));

test('matchSeq keeps the common items in order, the ends included', () => {
  assert.deepEqual(matchSeq(['a', 'b', 'c', 'd'], ['a', 'x', 'c', 'd']), [
    [0, 0],
    [2, 2],
    [3, 3],
  ]);
  assert.deepEqual(matchSeq([], ['a']), []);
});

test('matchSeq over its cap keeps only the alike ends', () => {
  assert.deepEqual(matchSeq(['a', 'b', 'c', 'z'], ['a', 'c', 'b', 'z'], 3), [
    [0, 0],
    [3, 3],
  ]);
});

test('a changed word is the only part marked, on each side', () => {
  const a = '  return lines();';
  const b = '  return bytes();';
  const got = changedSpans(a, b)!;
  assert.deepEqual(cut(a, got.a), ['lines']);
  assert.deepEqual(cut(b, got.b), ['bytes']);
});

test('changed words with only spaces between them are one span', () => {
  const got = changedSpans('take the old road home', 'take a new path home')!;
  assert.deepEqual(cut('take a new path home', got.b), ['a new path']);
});

test('a line that kept almost nothing of the other is no edit: nothing is marked', () => {
  assert.equal(changedSpans("import { useChats } from '@x';", 'const unread = chats.length;'), null);
  assert.equal(changedSpans('same', 'same'), null);
});

test('words of any script are compared whole', () => {
  const got = changedSpans('변경 내용을 보여준다', '변경 사항을 보여준다')!;
  assert.deepEqual(cut('변경 사항을 보여준다', got.b), ['사항을']);
});

test('a removed line pairs with the added line that edits it, past an added line that is new', () => {
  const rows = [
    { kind: 'ctx', text: 'x' },
    { kind: 'del', text: 'const source = lines();' },
    { kind: 'add', text: "import { bytes } from './bytes';" },
    { kind: 'add', text: 'const source = bytes();' },
  ];
  const got = wordSpans(rows);
  assert.equal(got[0], undefined);
  assert.equal(got[2], undefined);
  assert.deepEqual(cut(rows[1].text, got[1]!), ['lines']);
  assert.deepEqual(cut(rows[3].text, got[3]!), ['bytes']);
});

test('a last line with no line break at its end still pairs past the note that says so', () => {
  const rows = [
    { kind: 'del', text: 'end = 1' },
    { kind: 'meta', text: '\\ No newline at end of file' },
    { kind: 'add', text: 'end = 2' },
    { kind: 'meta', text: '\\ No newline at end of file' },
  ];
  const got = wordSpans(rows);
  assert.deepEqual(cut(rows[2].text, got[2]!), ['2']);
  assert.equal(got[1], undefined);
});

test('a line too long to compare word by word gets no marks', () => {
  assert.equal(changedSpans('x'.repeat(2000) + 'a', 'x'.repeat(2000) + 'b'), null);
});

test('markHtml marks text across tags and counts an entity as one character', () => {
  const html = '<span class="k">if</span> a &lt; b';
  // text: "if a < b"; mark "a < b" = 3..8
  assert.equal(markHtml(html, [[3, 8]], 'm'), '<span class="k">if</span> <mark class="m">a &lt; b</mark>');
  // a span across a tag closes before it and opens after it
  assert.equal(markHtml(html, [[1, 4]], 'm'), '<span class="k">i<mark class="m">f</mark></span><mark class="m"> a</mark> &lt; b');
  assert.equal(markHtml(escapeHtml('a"b'), [[1, 2]], 'm'), 'a<mark class="m">&quot;</mark>b');
});

test('textDiff lists kept, removed and added lines, and marks the words of an edited one', () => {
  const got = textDiff('one\ntwo\nthree', 'one\nTWO 2\nthree\nfour');
  assert.deepEqual(
    got.map((l) => `${l.kind} ${l.text}`),
    ['same one', 'del two', 'add TWO 2', 'same three', 'add four'],
  );
  assert.equal(
    textDiff('a\nb', 'a\nb').every((l) => l.kind === 'same'),
    true,
  );
  const edited = textDiff('the quick brown fox', 'the quick red fox');
  assert.deepEqual(cut(edited[1].text, edited[1].spans!), ['red']);
});
