// Today against the mean of the seven days before it, as the words under each of the daily numbers.
export type Trend = { arrow: '▲' | '▼' | '–'; words: string; tone: 'good' | 'bad' | 'flat' };

export function trendVs7d(series: (number | null)[], options: { lowerIsBetter: boolean }): Trend | null {
  const today = series.at(-1);
  const before = series.slice(-8, -1).filter((v): v is number => v !== null);
  if (today == null || before.length === 0) return null;
  const mean = before.reduce((a, b) => a + b, 0) / before.length;
  if (mean === 0) return today === 0 ? { arrow: '–', words: 'same vs 7d', tone: 'flat' } : null;
  const pct = Math.round(((today - mean) / mean) * 100);
  if (pct === 0) return { arrow: '–', words: 'same vs 7d', tone: 'flat' };
  const up = pct > 0;
  return { arrow: up ? '▲' : '▼', words: `${Math.abs(pct)}% vs 7d`, tone: up === options.lowerIsBetter ? 'bad' : 'good' };
}
