import { describe, expect, it } from 'vitest';
import { isLoopbackUrl } from '@handline/client';
import { machineOf, type Machine } from '#src/tools/webMachine.ts';
import { failWords } from '#src/tools/webAddress.ts';

const nodes = [
  { id: 'n-mini', name: 'mini.local', self: true },
  { id: 'n-air', name: 'air.local' },
];

describe('the machine of a web tab’s agent', () => {
  it('is the one its session is held on, else the master’s own', () => {
    const held = { node: 'n-air', machine: 'air.local', silent_since: 5, restart_here: true };
    expect(machineOf('a', [{ key: 'a', held_on: held }], nodes)).toEqual({ node: 'n-air', name: 'air', master: 'mini', offline: true });
    expect(machineOf('a', [{ key: 'a', held_on: null }], nodes)).toEqual({ node: 'n-mini', name: 'mini', master: 'mini', offline: false });
    expect(machineOf('a', [], [])).toBeNull();
    expect(machineOf('a', undefined, nodes), 'the agents are not read yet').toBeNull();
  });

  it('takes a machine’s session only for a loopback address', () => {
    const own = [
      'localhost:3000',
      'localhost.',
      'app.localhost',
      'a.localhost.',
      '127.0.0.1',
      '127.1',
      '127.9.8.7',
      '[::1]:8',
      '0.0.0.0',
      '0',
    ];
    const mapped = ['[::]', '[::ffff:127.0.0.1]', '[::ffff:127.255.2.3]', '[::ffff:0.0.0.0]'];
    for (const h of [...own, ...mapped]) expect(isLoopbackUrl(`http://${h}/`), h).toBe(true);
    const others = ['example.com', '192.168.0.2', 'notlocalhost', 'localhost.example.com', '128.0.0.1', '[::2]', '[::ffff:192.168.0.2]'];
    for (const h of others) expect(isLoopbackUrl(`http://${h}/`), h).toBe(false);
    expect(isLoopbackUrl('nonsense')).toBe(false);
  });
});

describe('a failed load from another machine', () => {
  const m: Machine = { cluster: 'c', node: 'n', name: 'mini', clusterName: '', master: 'mini', unreachable: false, offline: false };
  const f = (code: number, x: Partial<Machine> = {}) => failWords({ url: 'http://localhost:5173/', code, text: 'ERR' }, { ...m, ...x }).why;
  it('words the proxy errors from the app’s state', () => {
    expect(f(-120, { unreachable: true })).toBe("Can't reach the main computer, mini");
    expect(f(-130, { offline: true })).toBe('mini is offline');
    expect(f(-120)).toBe('Nothing answers on mini · server down?');
  });
  it('leaves other errors and this Mac’s pages as they were', () => {
    expect(failWords({ url: 'http://localhost:5173/', code: -120, text: 'ERR' }).why).toBe('Did not load');
    expect(f(-105)).toBe('No such site · typo?');
  });
});
