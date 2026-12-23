import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { test } from 'node:test';
import { ago, agoOrDate, clockTime, dateTime, dayClock, shortSpan, span, turnMinutes, until } from '#src/time.ts';

test('a span uses its two biggest units, and says so under half a minute', () => {
  assert.deepEqual([20_000, 45 * 60_000, 130 * 60_000, 3 * 86_400_000 + 4 * 3_600_000].map(span), [
    'under a minute',
    '45 m',
    '2 h 10 m',
    '3 d 4 h',
  ]);
  assert.equal(span(3 * 3_600_000), '3 h');
});

test('a short span is one unit, and an age is a short span', () => {
  assert.deepEqual([0, 45, 720, 7200, 90_000, -5].map(shortSpan), ['0s', '45s', '12m', '2h', '1d', '0s']);
  const now = Date.parse('2026-10-15T12:00:00Z');
  assert.equal(ago('2026-10-15T11:55:00Z', now), '5m');
  assert.equal(ago(null, now), '');
});

test('a time that is not a date is empty, not "Invalid Date"', () => {
  assert.equal(clockTime('nope'), '');
  assert.equal(dateTime('nope'), '');
  assert.match(clockTime('2026-10-15T21:42:00Z'), /\d/);
  assert.match(dateTime('2026-10-15T12:42:00Z'), /^Oct 1[56], \d\d:42$/);
});

test('a date reads in English on a Mac set to Korean', () => {
  const code = "import('#src/time.ts').then((t) => console.log(t.dateTime('2026-12-03T12:00:00Z')))";
  const env = { ...process.env, LANG: 'ko_KR.UTF-8', LC_ALL: 'ko_KR.UTF-8' };
  const out = execFileSync(process.execPath, ['--input-type=module', '-e', code], { env, encoding: 'utf8' });
  assert.match(out, /^Dec [34], \d\d:00\n$/);
});

test('an age on a tight row steps from now to minutes, hours, days, then a date', () => {
  const now = Date.parse('2026-11-04T12:00:00Z');
  const before = (s: number) => new Date(now - s * 1000).toISOString();
  assert.deepEqual(
    [30, 5 * 60, 3 * 3600, 2 * 86400].map((s) => agoOrDate(before(s), now)),
    ['now', '5m', '3h', '2d'],
  );
  const d = new Date(now - 10 * 86400 * 1000);
  assert.equal(agoOrDate(d.toISOString(), now), `${d.getMonth() + 1}/${d.getDate()}`);
  assert.match(agoOrDate('2025-03-01T12:00:00Z', now), /^2025\/3\/\d$/);
  assert.equal(agoOrDate(before(-120), now), 'now');
  assert.equal(agoOrDate('nope', now), '');
});

test('until is a short span to a time to come, and empty for none', () => {
  const now = Date.parse('2026-01-01T00:00:00Z');
  assert.equal(until('2026-01-06T00:00:00Z', now), '5d');
  assert.equal(until('2026-01-01T00:45:00Z', now), '45m');
  assert.equal(until(null, now), '');
});

test('a weekday clock reads Fri 09:00 and is empty for a non-date', () => {
  assert.match(dayClock('2026-01-02T09:00:00'), /^Fri 09:00$/);
  assert.equal(dayClock('nope'), '');
});

test('turn minutes round down and say under a minute', () => {
  const now = Date.parse('2026-01-01T00:12:30Z');
  assert.equal(turnMinutes('2026-01-01T00:00:00Z', now), '12m');
  assert.equal(turnMinutes('2026-01-01T00:12:00Z', now), '<1m');
  assert.equal(turnMinutes(null, now), '<1m');
});
