import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { AgentView } from '@handline/client';
import { agentBarOf, type BarContext } from '#src/agent-bar.ts';
import { standbyOf, type StandbyHold } from '#src/wait-cause.ts';

const names: Record<string, string> = { air: 'MacBook Air', mini: 'Mac mini', studio: 'Studio' };
const device = (id: string) => names[id] ?? id;
const hold = (over: Partial<StandbyHold> = {}): StandbyHold => ({ device: 'mini', others: 'none', other: null, task: 9, ...over });
const agent = { key: 'a1', name: 'lead', state: 'idle', status: { reason: 'devices_standby', standby: hold() } } as unknown as AgentView;
const bar = (over: Partial<StandbyHold>, here: string | null) => {
  const context = { standby: standbyOf(hold(over), { here, device }), loginExpired: false } as BarContext;
  const b = agentBarOf(agent, context);
  return [b?.subject, b?.reason, b?.actions, b?.task];
};

test('the Mac on Standby in front of the person offers its mode, and Start now while another could take the work', () => {
  assert.deepEqual(bar({}, 'mini'), ['This Mac is on Standby', 'no other device to work', ['change_mode'], 9]);
  assert.deepEqual(bar({ others: 'busy', other: 'air' }, 'mini'), [
    'This Mac is on Standby',
    'MacBook Air is busy',
    ['start_on', 'change_mode'],
    9,
  ]);
  assert.equal(bar({ others: 'offline' }, 'mini')[1], 'every other device is offline');
});

test('another Mac on Standby has Start now only: its mode is changed there', () => {
  assert.deepEqual(bar({ others: 'busy' }, 'air'), ['Mac mini is on Standby', 'every other device is busy', ['start_on'], 9]);
  assert.deepEqual(bar({}, null)[2], ['start_on']);
});
