import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { moveTarget, stopWords, untilShort, windowElapsed } from '#src/stop-line.ts';

describe('moveTarget', () => {
  const usage = [
    { name: 'review', vendor: 'claude', not_picked: null },
    { name: 'full', vendor: 'claude', not_picked: { kind: 'out' } },
    { name: 'alpha', vendor: 'claude', not_picked: { kind: 'unfit' } },
    { name: 'other', vendor: 'codex', not_picked: null },
  ];
  it('picks another account of the same tool that has room', () => {
    assert.equal(moveTarget(usage, { name: 'review', vendor: 'claude' }), 'alpha');
  });
  it('is none when no other account of the tool fits', () => {
    assert.equal(moveTarget(usage, { name: 'other', vendor: 'codex' }), undefined);
  });
});

describe('stopWords', () => {
  it('spells out the move or the stop', () => {
    assert.equal(stopWords({ to: 'alpha', at: '14:05' }), 'Moves to alpha at 14:05');
    assert.equal(stopWords({ at: '14:05' }), 'Stops at 14:05');
  });
});

describe('untilShort and windowElapsed', () => {
  const now = Date.parse('2026-01-01T00:00:00Z');
  it('words the time left', () => {
    assert.equal(untilShort('2026-01-01T02:12:00Z', now), '2h 12m');
    assert.equal(untilShort('2026-01-03T22:00:00Z', now), '2d 22h');
    assert.equal(untilShort(null, now), null);
  });
  it('gives the share of the window gone by', () => {
    assert.ok(Math.abs(windowElapsed({ resets_at: '2026-01-01T02:30:00Z' }, 5 * 3_600_000, now)! - 0.5) < 1e-9);
    assert.equal(windowElapsed({ resets_at: null }, 5 * 3_600_000, now), null);
  });
  it('runs a week reset early from when it reset', () => {
    const week = { resets_at: '2026-01-04T00:00:00Z', started_at: '2025-12-31T00:00:00Z' };
    assert.equal(windowElapsed(week, 7 * 86_400_000, now), 0.25);
    assert.equal(windowElapsed({ ...week, started_at: week.resets_at }, 7 * 86_400_000, now), null);
  });
});
