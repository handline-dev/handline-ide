import assert from 'node:assert/strict';
import { test } from 'vitest';
import { keptStore } from '@handline/app-react';

test('holds the newest values only', () => {
  const kept = keptStore(2);
  kept.set('a/x', 1);
  kept.set('b/x', 2);
  kept.get('a/x');
  kept.set('c/x', 3);
  assert.equal(kept.has('b/x'), false);
  assert.equal(kept.get('a/x'), 1);
  assert.equal(kept.count(), 2);
});

test('a sweep drops a secret whose view no tab shows, and keeps the rest', () => {
  const kept = keptStore();
  kept.set('|agent:a/value', 's1', { secret: true });
  kept.set('c|agent:b/value', 's2', { secret: true });
  kept.set('c|agent:c/value', 's4', { secret: true });
  kept.set('tab9/value', 's3', { secret: true });
  kept.set('|agent:z/name', 'plain');
  kept.sweep(new Set(['c|agent:b', '|agent:c', 'tab9']));
  assert.equal(kept.has('|agent:a/value'), false);
  assert.equal(kept.has('c|agent:c/value'), false);
  assert.equal(kept.get('c|agent:b/value'), 's2');
  assert.equal(kept.get('tab9/value'), 's3');
  assert.equal(kept.get('|agent:z/name'), 'plain');
});
