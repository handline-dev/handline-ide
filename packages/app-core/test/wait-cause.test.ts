import assert from 'node:assert/strict';
import { test } from 'node:test';
import { waitCause } from '#src/wait-cause.ts';

const busy = 'Waiting: Mac mini is at its CPU limit. It starts by itself when it calms down.';

test('is the cause alone, without the words the Waiting on line already says', () => {
  assert.equal(waitCause(`could not be woken - ${busy}`), 'Mac mini is at its CPU limit');
  // Where the apps differed: the iPhone kept how long it has waited and the closing period.
  assert.equal(waitCause(`waiting: could not be woken - ${busy} (for 5m)`), 'Mac mini is at its CPU limit');
  assert.equal(waitCause('waiting: bob is busy; starts when it finishes'), 'bob is busy; starts when it finishes');
});

test('leaves other words alone', () => assert.equal(waitCause('disk low (2 GB)'), 'disk low (2 GB)'));
