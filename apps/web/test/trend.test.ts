import { describe, expect, it } from 'vitest';
import { trendVs7d } from '#src/report/trend.ts';

describe('trendVs7d', () => {
  it('reads fewer decisions as good', () => {
    expect(trendVs7d([10, 10, 10, 10, 10, 10, 10, 5], { lowerIsBetter: true })).toEqual({ arrow: '▼', words: '50% vs 7d', tone: 'good' });
  });
  it('reads a higher cost as bad and skips empty days', () => {
    expect(trendVs7d([null, 2, 2, 2.2], { lowerIsBetter: true })).toEqual({ arrow: '▲', words: '10% vs 7d', tone: 'bad' });
  });
  it('says same, and nothing without a past or a today', () => {
    expect(trendVs7d([1, 1], { lowerIsBetter: false })?.words).toBe('same vs 7d');
    expect(trendVs7d([3], { lowerIsBetter: false })).toBeNull();
    expect(trendVs7d([3, null], { lowerIsBetter: false })).toBeNull();
  });
});
