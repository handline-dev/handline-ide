import { expect, test } from 'vitest';
import { failureOf, updateStep } from '#src/connection/failure.ts';

test('a failed start reads as one plain line', () => {
  const newer = failureOf(
    'schema: db.sqlite is at schema version 133, newer than the 131 this code knows: update handline before using it',
  );
  expect(newer).toEqual({ newer: true, title: 'Handline needs an update', line: 'Your data was saved by a newer version.' });
  expect(failureOf('the daemon is running but has not answered for 2 minutes').line).toBe('Handline is running but not responding.');
  expect(failureOf('the daemon exited (code 1)')).toEqual({
    newer: false,
    title: 'Handline could not start',
    line: 'Handline quit while starting.',
  });
});

test('Update installs an offered update, waits on one installing, retries a failed one, else looks', () => {
  expect(updateStep({ phase: 'ready' })).toBe('install');
  expect(updateStep({ phase: 'later' })).toBe('install');
  expect(updateStep({ phase: 'preparing' })).toBe('wait');
  expect(updateStep({ phase: 'failed' })).toBe('retry');
  expect(updateStep({ phase: 'idle' })).toBe('look');
  expect(updateStep(null)).toBe('look');
});
