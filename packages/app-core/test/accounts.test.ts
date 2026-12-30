import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Window } from '@handline/client';
import { loginRunning, outlookTone, weekTone, shownLeft, shownLeftOfUsed, windowRead, endsOn, shownUsed } from '#src/accounts.ts';

test('a window reads as its percent, aged when old, ended once its reset passed, and not open when the account was read without it', () => {
  const now = Date.parse('2026-11-11T10:00:00Z');
  const w = { used_pct: 42.4, resets_at: '2026-11-11T12:00:00Z' } as Window;
  assert.deepEqual(windowRead(w, 60, now), { kind: 'pct', pct: 42, ago: null });
  assert.deepEqual(windowRead(w, 12 * 60, now), { kind: 'pct', pct: 42, ago: '12m' });
  assert.deepEqual(windowRead({ ...w, resets_at: '2026-11-11T09:00:00Z' }, 60, now), { kind: 'ended' });
  assert.deepEqual(windowRead(null, 60, now), { kind: 'not-open' });
  assert.deepEqual(windowRead(null, null, now), { kind: 'none' });
});

test('a login runs while it waits or has sent its code', () => {
  assert.equal(loginRunning({ login: { state: 'waiting' } } as never), true);
  assert.equal(loginRunning({ login: { state: 'code_sent' } } as never), true);
  assert.equal(loginRunning({} as never), false);
});

test('a left percent rounds once, from used or left alike, within 0 and 100', () => {
  assert.equal(shownLeft(41.5), 42);
  assert.equal(shownLeftOfUsed(58.5), 42);
  assert.equal(shownLeftOfUsed(120), 0);
  assert.equal(shownLeft(100.4), 100);
});

test('a window is red when out, amber when short, and a week stays calm unless its tool runs short too', () => {
  const w = (outlook: string) => ({ outlook }) as Window;
  const alone = false;
  const together = true;
  assert.equal(outlookTone(w('out')), 'bad');
  assert.equal(outlookTone(w('short')), 'warn');
  assert.equal(outlookTone(null), 'ok');
  assert.equal(weekTone(w('short'), alone), 'ok');
  assert.equal(weekTone(w('short'), together), 'warn');
  assert.equal(weekTone(w('out'), alone), 'bad');
});

test('a window that ended or was never read shows no percent, one not open shows 0', () => {
  const now = Date.parse('2026-12-20T10:00:00Z');
  const w = { used_pct: 40.4, resets_at: '2026-12-20T11:00:00Z' } as Parameters<typeof shownUsed>[0];
  assert.equal(shownUsed(w, 0, now), 40);
  // Where the apps differed: the iPhone went on showing the old percent.
  assert.equal(shownUsed(w, 0, now + 2 * 3_600_000), null);
  assert.equal(shownUsed(null, 0, now), 0);
  assert.equal(shownUsed(null, null, now), null);
});

test('the day a subscription ends, and none while it does not end', () => {
  assert.equal(endsOn({ cycle: { on: true, end: '2026-11-30' } } as Parameters<typeof endsOn>[0]), 'Nov 30');
  assert.equal(endsOn({ cycle: { on: false, end: '2026-11-30' } } as Parameters<typeof endsOn>[0]), null);
});
