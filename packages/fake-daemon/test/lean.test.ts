import { test } from 'node:test';
import assert from 'node:assert/strict';
import { lean, whole } from '#src/lean.ts';

test('a page carries a step’s first line and its counts; chat.step gives it whole', () => {
  const at = '2026-01-01T00:00:00Z';
  const call = { id: 1, at, kind: 'tool' as const, tool: 'Bash', text: '\n  \nmake\nmake test', output: 'a\nb', running: true };
  assert.deepEqual(lean(call), { id: 1, at, kind: 'tool', tool: 'Bash', text: 'make', lines: 2, running: true });
  assert.deepEqual(whole(call), { id: 1, at, kind: 'tool', tool: 'Bash', text: '\n  \nmake\nmake test', output: 'a\nb', lines: 2 });
  assert.deepEqual(lean({ id: 2, at, kind: 'thinking', text: 'one\n' }), { id: 2, at, kind: 'thinking', lines: 1 });
  assert.equal(lean({ id: 3, at, kind: 'tool', tool: 'Bash', text: 'x'.repeat(250) }).text, 'x'.repeat(200));
});
