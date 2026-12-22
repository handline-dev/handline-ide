import { describe, expect, it } from 'vitest';
import { clusterUpdateStep } from '#src/settings/data/clusterUpdate.ts';
import type { DeviceRow } from '#src/settings/data/devices.ts';

const row = (id: string, version = '1.0.0') =>
  ({ id, name: id, here: false, node: { id: `n-${id}`, version, update_to: '1.0.0' } }) as DeviceRow;
const rows = [row('a'), row('b'), row('c', '0.9.0')];

describe('clusterUpdateStep', () => {
  it('is none while no machine updates', () => {
    expect(clusterUpdateStep(rows, new Map(), { seen: ['a'] })).toBeUndefined();
  });
  it('counts the machines updating now and those done since it began, the fill their shares added up', () => {
    const step = clusterUpdateStep(rows, new Map([['b', 0.5]]), { seen: ['a', 'b'] });
    expect(step).toMatchObject({ done: 1, total: 2, fraction: 0.75 });
    expect(step?.machines.map((m) => [m.id, m.done])).toEqual([
      ['a', true],
      ['b', false],
    ]);
  });
  it('leaves out a machine that stopped updating still behind', () => {
    expect(clusterUpdateStep(rows, new Map([['b', 0.5]]), { seen: ['b', 'c'] })).toMatchObject({ done: 0, total: 1 });
  });
  it("counts a machine that followed the main: waiting for it, then done on the main's version", () => {
    const main = { ...row('m', '2.0.0'), master: true } as DeviceRow;
    const waiting = { ...row('f', '1.0.0'), node: { id: 'n-f', version: '1.0.0', update_to: null } } as DeviceRow;
    const up = new Map([['m', 0.5]]);
    expect(clusterUpdateStep([main, waiting], up, { seen: ['m'], followed: ['f'] })?.machines.map((m) => [m.id, m.wait ?? null])).toEqual([
      ['m', null],
      ['f', 'main'],
    ]);
    const done = { ...waiting, node: { id: 'n-f', version: '2.0.0', update_to: null } } as DeviceRow;
    expect(clusterUpdateStep([main, done], up, { seen: ['m'], followed: ['f'] })).toMatchObject({ done: 1, total: 2 });
  });
});
