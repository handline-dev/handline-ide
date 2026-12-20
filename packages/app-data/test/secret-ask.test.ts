import { describe, expect, it } from 'vitest';
import { secretValuesToSave } from '#src/secret-ask.ts';

describe('secretValuesToSave', () => {
  const names = [
    { name: 'NEW', op: 'add' },
    { name: 'KEPT', op: 'add', kept_at: '2026-01-01T00:00:00Z' },
    { name: 'REPLACED', op: 'add', kept_at: '2026-01-01T00:00:00Z' },
    { name: 'FILE', op: 'add' },
    { name: 'EMPTY', op: 'add' },
    { name: 'MOVED', op: 'mode' },
    { name: 'DELETED', op: 'remove' },
  ];
  const values = { NEW: 'a', KEPT: 'stale', REPLACED: 'b', FILE: 'c', EMPTY: '', GONE: 'd', MOVED: 'e', DELETED: 'f' };
  const replacing = new Set(['REPLACED']);

  it('sends only open, typed values of names the ask holds', () => {
    expect(secretValuesToSave(names, values, replacing)).toEqual({ NEW: 'a', REPLACED: 'b', FILE: 'c' });
  });
});
