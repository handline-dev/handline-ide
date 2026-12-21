import { test } from 'node:test';
import assert from 'node:assert/strict';
import { textChange } from '#src/text-change.ts';

/** A change as one line of text: [-gone-], {+come+}, and a run of lines that stayed by its count. */
const said = (before: string, after: string) =>
  textChange(before, after).blocks.map((b) =>
    'same' in b
      ? b.same.length
      : b.line.map((p) => (p.mark === 'del' ? `[-${p.text}-]` : p.mark === 'add' ? `{+${p.text}+}` : p.text)).join(''),
  );

test('an edited line is said once, its words marked in place', () => {
  assert.deepEqual(
    said('a\n- Reports go to the lead, in one message.\nb', 'a\n- Reports go to whoever opened the task, in one message.\nb'),
    [1, '- Reports go to [-the lead-] {+whoever opened the task+}, in one message.', 1],
  );
});

test('sentences joined to a line are marked alone, however long they are', () => {
  const line = '- Screen work is split: one decides and one builds.';
  const more = ` ${'Agreed means it was seen first. '.repeat(60)}`.trimEnd();
  assert.deepEqual(said(line, line + more), [`${line}{+${more}+}`]);
});

test('a line that kept too little is said whole, the removed one first', () => {
  assert.deepEqual(said('- Write a weekly summary.', '- Ask before mail goes out.'), [
    '[-- Write a weekly summary.-]',
    '{+- Ask before mail goes out.+}',
  ]);
});

test('edits at most a word apart are one', () => {
  const a = 'The office keeps red, green chairs beside the long table';
  const b = 'The office keeps blue, white chairs beside the long table';
  assert.deepEqual(said(a, b), ['The office keeps [-red, green-] {+blue, white+} chairs beside the long table']);
});

test('empty lines are neither a change nor a fold; no text before is all new', () => {
  assert.deepEqual(said('one', 'one\n\ntwo\n\nthree'), [1, '{+two+}', '{+three+}']);
  assert.deepEqual(said('a\n\nb', 'x\n\ny'), ['[-a-]', '{+x+}', '[-b-]', '{+y+}']);
  assert.deepEqual(said('', 'one'), ['{+one+}']);
  assert.deepEqual(said('one', ''), ['[-one-]']);
});

test('a long change is cut after its twelfth changed line', () => {
  const lines = (n: number) => Array.from({ length: n }, (_, i) => `line ${i}`).join('\n');
  assert.equal(textChange('', lines(12)).first, null);
  assert.equal(textChange('', lines(13)).first?.length, 12);
});
