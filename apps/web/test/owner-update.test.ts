import { describe, expect, it } from 'vitest';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { heldBack, ownerOffer, ownerRunStep } from '#src/settings/data/ownerUpdate.ts';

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
const me = 'p1';

describe('ownerOffer', () => {
  it("lists the main computer, this Mac, then the person's others with the offline last, and never another person's", () => {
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
    expect(offer?.machines.map((r) => r.id)).toEqual(['main', 'pro', 'air', 'linux', 'off']);
  });
  it("is pressed on the person's own device while the main computer is another's", () => {
    const rows = [main({ whose: 'p2', to: null, version: '1.1.0' }), row('air', { to: '1.1.0' }), row('pro', { here: true, to: '1.1.0' })];
    expect(ownerOffer(rows, me)?.machines.map((r) => r.id)).toEqual(['pro', 'air']);
  });
  it('leaves out a device already on the version', () => {
    expect(ownerOffer([main(), row('air'), row('pro', { version: '1.1.0' })], me)?.machines.map((r) => r.id)).toEqual(['main', 'air']);
  });
  it("is left to this Mac's own app when it is the main computer and the only device, and none with nothing to take", () => {
    expect(ownerOffer([main({ here: true })], me)).toBeNull();
    expect(ownerOffer([main({ to: null }), row('air', { to: '1.0.0' })], me)).toBeNull();
    expect(ownerOffer([main({ whose: 'p2' })], me)).toBeNull();
  });
});

describe('heldBack', () => {
  it("names the other person's main computer a newer version waits for, only to someone with a device it would come to", () => {
    const theirs = main({ whose: 'p2' });
    expect(heldBack([theirs, row('pro')], me)).toEqual({ version: '1.1.0', name: 'main' });
    expect(heldBack([theirs], me)).toBeNull();
    expect(heldBack([main(), row('pro')], me)).toBeNull();
  });
});

describe('ownerRunStep', () => {
  const down = (share: number) => ({ phase: 'downloading' as const, share });
  const run = { first: 'main', from: '1.0.0', ids: ['main', 'pro', 'air', 'off'], counted: ['main', 'pro', 'air'] };
  const off = row('off', { online: false });
  const behind = { to: '1.1.0' };
  const waits = (rows: DeviceRow[], updating: Parameters<typeof ownerRunStep>[2]['updating']) =>
    ownerRunStep(run, rows, { updating }).machines.map((m) => m.wait ?? (m.done ? 'done' : 'now'));

  it('has the others wait for the first one, the offline one not counted', () => {
    const rows = [main(), row('pro'), row('air'), off];
    const updating = new Map([['main', down(0.42)]]);
    expect(waits(rows, updating)).toEqual(['now', 'next', 'next', 'offline']);
    const step = ownerRunStep(run, rows, { updating });
    expect(step).toMatchObject({ done: 0, total: 3, run: { moved: false, over: false } });
    expect(step.fraction).toBeCloseTo(0.14);
  });
  it('goes on to the others once the first one moved, an agent at work not holding one back', () => {
    const rows = [main({ version: '1.1.0', to: null }), row('pro', behind), row('air', { ...behind, working: 1 }), off];
    const updating = new Map([['pro', down(0.6)]]);
    expect(waits(rows, updating)).toEqual(['done', 'now', 'next', 'offline']);
    expect(ownerRunStep(run, rows, { updating }).run).toEqual({ moved: true, moving: true, over: false });
    // Not started yet: the run stands until its quiet time passes.
    expect(ownerRunStep(run, rows, { updating: new Map() }).run.over).toBe(false);
  });
  it('keeps the step shown of a machine unheard for a moment', () => {
    const rows = [main(), row('pro'), row('air'), off];
    const step = ownerRunStep(run, rows, { updating: new Map(), kept: { main: down(0.9) } });
    expect(step.fraction).toBeCloseTo(0.3);
    const later = ownerRunStep(run, rows, { updating: new Map(), kept: { pro: down(0.5) } }).machines[1];
    expect([later?.wait, later?.share]).toEqual([undefined, 0.5]);
  });
  it('is over once every counted machine is there, the offline one left', () => {
    const there = { version: '1.1.0' };
    const rows = [main({ ...there, to: null }), row('pro', there), row('air', there), off];
    expect(ownerRunStep(run, rows, { updating: new Map() })).toMatchObject({ done: 3, total: 3, run: { over: true } });
  });
});
