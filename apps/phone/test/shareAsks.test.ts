import { expect, it } from 'vitest';
import type { Device } from '@handline/client';
import { sharesDecided } from '#src/requests/shareAsks.ts';

const NOW = Date.parse('2026-06-10T12:00:00Z');
const device = (id: string, share_approval: Device['share_approval']) => ({ id, name: id, person: 'p2', share_approval }) as Device;

it('lists the asks answered in the last day, newest first', () => {
  const devices = [
    device('never', undefined),
    device('off', null),
    device('waits', { state: 'waiting', by: 'p2', at: '2026-06-10T11:00:00Z' }),
    device('old', { state: 'approved', by: 'p1', at: '2026-06-09T11:00:00Z' }),
    device('yes', { state: 'approved', by: 'p1', at: '2026-06-10T10:00:00Z' }),
    device('own', { state: 'approved', by: 'p2', at: '2026-06-10T11:00:00Z' }),
    device('no', { state: 'refused', by: 'p1', at: '2026-06-10T11:30:00Z' }),
  ];
  expect(sharesDecided(devices, NOW).map((e) => [e.device, e.approved])).toEqual([
    ['no', false],
    ['yes', true],
  ]);
});
