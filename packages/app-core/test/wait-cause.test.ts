import assert from 'node:assert/strict';
import { test } from 'node:test';
import { heldBy, waitCause } from '#src/wait-cause.ts';

const busy = 'Waiting: Mac mini is at its CPU limit. It starts by itself when it calms down.';

test('is the cause alone, without the words the Waiting on line already says', () => {
  assert.equal(waitCause(`could not be woken - ${busy}`), 'Mac mini is at its CPU limit');
  // Where the apps differed: the iPhone kept how long it has waited and the closing period.
  assert.equal(waitCause(`waiting: could not be woken - ${busy} (for 5m)`), 'Mac mini is at its CPU limit');
  assert.equal(waitCause('waiting: bob is busy; starts when it finishes'), 'bob is busy; starts when it finishes');
});

test('leaves out that its agent is busy, before why no helper takes it', () => {
  assert.equal(waitCause('<@a7> is busy · accounts over pace'), 'Accounts over pace');
  assert.equal(waitCause('lead is busy · no room for a helper'), 'No room for a helper');
});

test('a cause a person can get past names the device or the account at fault', () => {
  const names = { device: (n: string) => `device ${n}`, account: (n: string) => `account ${n}` };
  const said = (cause: Parameters<typeof heldBy>[0]) => {
    const by = heldBy(cause, names);
    return by && [by.kind, by.says];
  };
  assert.deepEqual(said({ kind: 'cpu_limit', device: 'mini' }), ['busy', 'device mini is busy']);
  assert.deepEqual(said({ kind: 'devices_busy' }), ['busy', 'Every device is busy']);
  assert.deepEqual(said({ kind: 'device_offline', device: 'air' }), ['offline', 'device air is offline']);
  assert.deepEqual(said({ kind: 'usage_wall', account: 'alpha' }), ['limit', 'account alpha is at its limit']);
  assert.equal(said({ kind: 'behind_task', task: 7 }), null);
  assert.equal(said({ kind: 'accounts_over_pace' }), null);
  assert.equal(said(undefined), null);
});

test('leaves other words alone', () => assert.equal(waitCause('disk low (2 GB)'), 'disk low (2 GB)'));
