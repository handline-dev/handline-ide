import { test } from 'node:test';
import assert from 'node:assert/strict';
import { PAGE_SETTINGS } from '#src/shell.ts';

test('the shell forwards what the status bar resource area writes', () => {
  for (const key of ['keep_awake']) assert.ok((PAGE_SETTINGS as readonly string[]).includes(key), key);
});
