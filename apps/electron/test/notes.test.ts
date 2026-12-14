import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ShellNotes } from '#src/notes.ts';

test('a note is kept until a page takes it, once, and only tell reaches the page shown now', () => {
  let told = 0;
  const n = new ShellNotes(() => told++);
  n.keep('Left Blue Harbor');
  assert.equal(told, 0);
  assert.deepEqual(n.take(), ['Left Blue Harbor']);
  assert.deepEqual(n.take(), []);
  n.tell();
  assert.equal(told, 1);
});
