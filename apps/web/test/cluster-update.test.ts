import { describe, expect, it } from 'vitest';
import { clusterUpdateStep } from '#src/settings/data/clusterUpdate.ts';
import type { DeviceRow } from '#src/settings/data/devices.ts';

const row = (id: string, version = '1.0.0') =>
  ({ id, name: id, here: false, node: { id: `n-${id}`, version, update_to: '1.0.0' } }) as DeviceRow;
const rows = [row('a'), row('b'), row('c', '0.9.0')];

const half = { phase: 'downloading' as const, share: 0.5 };

describe('clusterUpdateStep', () => {
  it('is none while no machine updates', () => {
    expect(clusterUpdateStep(rows, new Map(), ['a'])).toBeUndefined();
  });
  it('counts the machines updating now and those done since it began, the fill their shares added up', () => {
    const step = clusterUpdateStep(rows, new Map([['b', half]]), ['a', 'b']);
    expect(step).toMatchObject({ done: 1, total: 2, fraction: 0.75 });
    expect(step?.machines.map((m) => [m.id, m.done])).toEqual([
      ['a', true],
      ['b', false],
    ]);
  });
  it('leaves out a machine that stopped updating still behind', () => {
    expect(clusterUpdateStep(rows, new Map([['b', half]]), ['b', 'c'])).toMatchObject({ done: 0, total: 1 });
  });
});
