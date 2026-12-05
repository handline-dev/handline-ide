import { expect, test } from 'vitest';
import { failureLine } from '#src/connection/failure.ts';

test('a failed start reads as one plain line', () => {
  expect(
    failureLine('schema: db.sqlite is at schema version 133, newer than the 131 this code knows: update handline before using it'),
  ).toBe('A newer version of Handline used this data. Install the latest version.');
  expect(failureLine('the daemon is running but has not answered for 2 minutes')).toBe('It is running but does not answer.');
  expect(failureLine('the daemon exited (code 1)')).toBe('It stopped while starting.');
});
