import assert from 'node:assert/strict';
import { test } from 'node:test';
import { noteRetries } from '#src/retry-note.ts';

test('each new reason is logged once', () => {
  let retry = (_: string) => {};
  const logged: string[] = [];
  noteRetries({ onRetry: (f: typeof retry) => void (retry = f) } as never, (r) => logged.push(r));
  for (const r of ['closed', 'closed', 'refused', 'refused', 'closed']) retry(r);
  assert.deepEqual(logged, ['closed', 'refused', 'closed']);
});
