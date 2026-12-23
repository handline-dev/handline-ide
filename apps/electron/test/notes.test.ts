import { test } from 'node:test';
import assert from 'node:assert/strict';
import { noteWindowOf, removedNote, ShellNotes } from '#src/notes.ts';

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

test('a removal names who and when only when the cluster said both', () => {
  const r = { cluster: 'Blue Harbor', kept: ['/w/a'] };
  assert.deepEqual(removedNote({ ...r, by: 'Mina', at: 5 }, ''), { removed: 'Blue Harbor', by: 'Mina', at: 5, kept: 1, own: false });
  assert.deepEqual(removedNote({ cluster: '', kept: [] }, 'Studio', { own: true }), { removed: 'Studio', kept: 0, own: true });
});

test('a window that is not the one told takes no notes and leaves them for it', () => {
  const n = new ShellNotes(() => {});
  n.keep('Left Blue Harbor');
  assert.deepEqual(n.take(false), []);
  assert.deepEqual(n.take(true), ['Left Blue Harbor']);
});

test('the notes go to the main window, else the focused one, else any', () => {
  const win = (o: { focused?: boolean; destroyed?: boolean } = {}) => ({ isFocused: () => !!o.focused, isDestroyed: () => !!o.destroyed });
  const main = win();
  const [a, b] = [win(), win({ focused: true })];
  assert.equal(noteWindowOf(main, [a, b]), main);
  assert.equal(noteWindowOf(win({ destroyed: true }), [a, b]), b);
  assert.equal(noteWindowOf(null, [a, win({ destroyed: true })]), a);
  assert.equal(noteWindowOf(null, []), null);
});
