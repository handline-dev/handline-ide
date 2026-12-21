import { describe, expect, it } from 'vitest';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { ownerOffer, ownerRunStep } from '#src/settings/data/ownerUpdate.ts';

type Over = Partial<Omit<DeviceRow, 'node'>> & { version?: string; to?: string | null; working?: number; whose?: string };
const row = (id: string, { version = '1.0.0', to = null, working = 0, whose = 'p1', ...o }: Over = {}) =>
  ({
    id,
    name: id,
    here: false,
    master: false,
    runner: true,
    kind: 'mac',
    online: true,
    stale: false,
    mayUpdate: true,
    ...o,
    node: { id: `n-${id}`, version, update_to: to, person: whose, agents: { working, total: 1, keys: [] }, updating: null },
  }) as unknown as DeviceRow;
const main = (o: Over = {}) => row('main', { master: true, to: '1.1.0', ...o });
const me = { me: 'p1', owner: true };

describe('ownerOffer', () => {
  it("lists the main computer, this Mac, then the owner's others with the offline last, and never another person's or a server", () => {
    const rows = [
      main(),
      row('off', { online: false }),
      row('air'),
      row('pro', { here: true }),
      row('mina', { whose: 'p2' }),
      row('linux', { kind: 'server' }),
    ];
    const offer = ownerOffer(rows, me);
    expect(offer?.version).toBe('1.1.0');
    expect(offer?.machines.map((r) => r.id)).toEqual(['main', 'pro', 'air', 'off']);
  });
  it('is none for a member, on the main computer itself, or while the main computer has nothing to take', () => {
    expect(ownerOffer([main()], { me: 'p1', owner: false })).toBeNull();
    expect(ownerOffer([main({ here: true })], me)).toBeNull();
    expect(ownerOffer([main({ to: null }), row('air', { to: '1.0.0', version: '0.9.0' })], me)).toBeNull();
  });
});

describe('ownerRunStep', () => {
  const run = { main: 'main', from: '1.0.0', ids: ['main', 'pro', 'air', 'off'], counted: ['main', 'pro', 'air'], reached: {} };
  const off = row('off', { online: false });
  const behind = { to: '1.1.0' };
  const waits = (rows: DeviceRow[], updating: Map<string, number | undefined>) =>
    ownerRunStep(run, rows, updating).machines.map((m) => m.wait ?? (m.done ? 'done' : 'now'));

  it('has the others wait for the main computer, the offline one not counted', () => {
    const rows = [main(), row('pro'), row('air'), off];
    const updating = new Map([['main', 0.42]]);
    expect(waits(rows, updating)).toEqual(['now', 'main', 'main', 'offline']);
    const step = ownerRunStep(run, rows, updating);
    expect(step).toMatchObject({ done: 0, total: 3, run: { moved: false, over: false } });
    expect(step.fraction).toBeCloseTo(0.14);
  });
  it('goes on to the others once the main computer moved, one with an agent at work waiting for it', () => {
    const rows = [main({ version: '1.1.0', to: null }), row('pro', behind), row('air', { ...behind, working: 1 }), off];
    const updating = new Map([['pro', 0.6]]);
    expect(waits(rows, updating)).toEqual(['done', 'now', 'idle', 'offline']);
    expect(ownerRunStep(run, rows, updating).run).toEqual({ moved: true, moving: true, over: false });
    // Not started yet: the run stands until its quiet time passes.
    expect(ownerRunStep(run, rows, new Map()).run.over).toBe(false);
  });
  it('keeps the furthest share while a machine checks and restarts, which say none', () => {
    const rows = [main(), row('pro'), row('air'), off];
    const step = ownerRunStep({ ...run, reached: { main: 0.9 } }, rows, new Map([['main', undefined]]));
    expect(step.fraction).toBeCloseTo(0.3);
  });
  it('is over once what is left waits for its agents or is offline', () => {
    const there = { version: '1.1.0' };
    const rows = [main({ ...there, to: null }), row('pro', there), row('air', { ...behind, working: 1 }), off];
    expect(ownerRunStep(run, rows, new Map())).toMatchObject({ done: 2, total: 3, run: { over: true } });
  });
});
