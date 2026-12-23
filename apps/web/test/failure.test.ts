import { expect, test } from 'vitest';
import { failureOf, updateStep } from '#src/connection/failure.ts';

test('a failed start reads as one plain line', () => {
  const newer = failureOf(
    'schema: db.sqlite is at schema version 133, newer than the 131 this code knows: update handline before using it',
  );
  expect(newer).toEqual({ newer: true, title: 'Handline needs an update', line: 'Data from a newer version' });
  expect(failureOf('Handline service silent for 2 minutes').line).toBe('Running, not responding');
  expect(
    failureOf(
      'network listener address "100.1.2.3:7444": without -cert and -key the listener serves plain HTTP, which only a VPN interface address (100.64.0.0/10) or loopback may',
    ).line,
  ).toBe('Tailscale is off');
  expect(failureOf('the daemon exited (code 1)')).toEqual({
    newer: false,
    title: 'Handline could not start',
    line: 'Quit while starting',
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
