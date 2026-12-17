import { test } from 'vitest';
import assert from 'node:assert/strict';
import { anchorOf, diffFiles, lineCommentsText, type LineComment } from '@handline/app-core/tasks';
import { readSentComments, sentPlace } from '#src/changes/sentComments.ts';

const fileOf = (hunk: string, body: string[]) =>
  diffFiles(['diff --git a/a.ts b/a.ts', '--- a/a.ts', '+++ b/a.ts', hunk, ...body, ''].join('\n'))[0];

const before = fileOf('@@ -1,2 +1,3 @@', [' one', '+two', ' three']);
const comment = (): LineComment => ({ id: 'c', path: 'a.ts', view: 'base', ...anchorOf(before.rows, 2, 2)!, text: 'fix', sent: 1 });

test('a sent comment whose lines read as quoted is Sent, and Not changed once the turn that took it ended', () => {
  assert.deepEqual(sentPlace(comment(), before, { ended: false }), { outcome: 'sent', row: 2 });
  assert.deepEqual(sentPlace(comment(), before, { ended: true }), { outcome: 'unchanged', row: 2 });
});

test('its lines read otherwise: Changed, drawn under the line of its number', () => {
  const after = fileOf('@@ -1,2 +1,3 @@', [' one', '+TWO', ' three']);
  assert.deepEqual(sentPlace(comment(), after, { ended: true }), { outcome: 'changed', row: 2 });
});

test('its lines read as quoted at another number: moved there, not Changed', () => {
  const after = fileOf('@@ -1,2 +1,4 @@', [' one', '+zero', '+two', ' three']);
  const p = sentPlace(comment(), after, { ended: false });
  assert.equal(p.outcome, 'sent');
  assert.equal(p.row, 3);
  assert.deepEqual(p.moved, { at: { side: 'new', no: 3, line: '+two' }, lines: { side: 'new', from: 3, to: 3 } });
});

test('a file that left the diff changed; a whole-file comment cannot be told', () => {
  assert.equal(sentPlace(comment(), undefined, { ended: false }).outcome, 'changed');
  const whole: LineComment = { id: 'f', path: 'a.ts', view: 'base', quote: [], text: 'x', sent: 1 };
  assert.deepEqual(sentPlace(whole, before, { ended: true }), { outcome: 'sent', row: -1 });
});

test('a sent text reads back into its comments: where, short, and the words; any other text is not one', () => {
  const file: LineComment = { id: 'f', path: 'src/b.ts', view: 'base', quote: [], text: 'whole\nfile' };
  const text = lineCommentsText([comment(), file], { lead: 'please' });
  assert.deepEqual(readSentComments(text), {
    lead: 'please',
    items: [
      { path: 'a.ts', line: 2, label: 'a.ts:2', words: 'fix' },
      { path: 'src/b.ts', label: 'src/b.ts', words: 'whole\nfile' },
    ],
  });
  assert.equal(readSentComments('hello'), null);
});
