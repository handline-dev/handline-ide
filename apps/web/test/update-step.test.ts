import { describe, expect, it } from 'vitest';
import { further, nodeStage, shellStage } from '#src/settings/data/updateStep.ts';

const shell = (step: string, fraction: number) => shellStage({ phase: 'preparing', step, fraction } as Parameters<typeof shellStage>[0]);

describe('update steps', () => {
  it('reads this Mac and another machine alike, a whole download still downloading', () => {
    expect([shell('Downloading', 1), shell('Checking', 1), shell('Restarting', 1)].map((s) => s?.phase)).toEqual([
      'downloading',
      'updating',
      'restarting',
    ]);
    expect(['preparing', 'downloading', 'installing', 'restarting'].map((phase) => nodeStage({ phase, fraction: 1 })?.phase)).toEqual([
      'downloading',
      'downloading',
      'updating',
      'restarting',
    ]);
  });
  it('never goes back a step or a share', () => {
    const restarting = { phase: 'restarting' as const, share: 1 };
    expect(further(restarting, { phase: 'updating', share: 1 })).toBe(restarting);
    const half = { phase: 'downloading' as const, share: 0.5 };
    expect(further(half, { phase: 'downloading', share: undefined })).toBe(half);
    expect(further(half, restarting)).toBe(restarting);
  });
});
