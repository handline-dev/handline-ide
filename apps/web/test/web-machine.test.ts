import { describe, expect, it } from 'vitest';
import { isLoopback, machineOf, type Machine } from '#src/tools/webMachine.ts';
import { failWords } from '#src/tools/webAddress.ts';

const nodes = [
  { id: 'n-mini', name: 'mini.local', self: true },
  { id: 'n-air', name: 'air.local' },
];

describe('the machine of a web tab’s agent', () => {
  it('is the one its session is held on, else the master’s own', () => {
    const held = { node: 'n-air', machine: 'air.local', silent_since: 5, restart_here: true };
    expect(machineOf({ held_on: held }, nodes)).toEqual({ node: 'n-air', name: 'air', master: 'mini', offline: true });
    expect(machineOf({ held_on: null }, nodes)).toEqual({ node: 'n-mini', name: 'mini', master: 'mini', offline: false });
    expect(machineOf(undefined, [])).toBeNull();
  });

  it('takes a machine’s session only for a loopback address', () => {
    for (const u of ['http://localhost:3000', 'http://127.0.0.1/', 'http://[::1]:8/', 'http://app.localhost/'])
      expect(isLoopback(u)).toBe(true);
    for (const u of ['https://example.com', 'http://192.168.0.2', 'nonsense']) expect(isLoopback(u)).toBe(false);
  });
});

describe('a failed load from another machine', () => {
  const m: Machine = { cluster: 'c', node: 'n', name: 'mini', clusterName: '', master: 'mini', unreachable: false, offline: false };
  const f = (code: number, x: Partial<Machine> = {}) => failWords({ url: 'http://localhost:5173/', code, text: 'ERR' }, { ...m, ...x }).why;
  it('words the proxy errors from the app’s state', () => {
    expect(f(-120, { unreachable: true })).toBe("Can't reach the master, mini");
    expect(f(-130, { offline: true })).toBe('mini is offline');
    expect(f(-120)).toBe('Nothing answers at localhost:5173 on mini. Is its server running?');
  });
  it('leaves other errors and this Mac’s pages as they were', () => {
    expect(failWords({ url: 'http://localhost:5173/', code: -120, text: 'ERR' }).why).toBe('The page did not load.');
    expect(f(-105)).toBe('No site has this address. Check it for a typo.');
  });
});
