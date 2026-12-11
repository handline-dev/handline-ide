import { expect, it } from 'vitest';
import { waitReason } from '#src/tools/waitReason.ts';

const busy = 'Waiting: Mac mini is at its CPU limit. It starts by itself when it calms down.';

it('is the cause alone, without the words the Waiting on line already says', () => {
  expect(waitReason(`could not be woken - ${busy}`)).toBe('Mac mini is at its CPU limit');
  expect(waitReason(`waiting: could not be woken - ${busy} (for 5m)`)).toBe('Mac mini is at its CPU limit');
  expect(waitReason('waiting: bob is busy; starts when it finishes')).toBe('bob is busy; starts when it finishes');
});
it('leaves other words alone', () => expect(waitReason('disk low (2 GB)')).toBe('disk low (2 GB)'));
